// Package deps reads a working copy's npm manifests for inlinr's dependency
// tracking, and the versions its lockfile installed.
//
// The server reads public GitHub repositories itself. Everything else, a
// private repository or one hosted anywhere but GitHub, can only be read
// here, from files already on the machine: inlinr never asks GitHub for the
// `repo` scope. What leaves the machine is the dependency fields of each
// package.json, the packages and catalogs of the pnpm workspace file when
// there is one, and one version per direct dependency, with no secret written
// in an address. Not the source, not the file tree, not the
// transitive tree, and only for a project its owner chose to follow in the
// dashboard (the server says so before anything is read; see sync-deps).
package deps

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RootCandidates is where a repository's manifest is looked for, in order.
// Same list as the server's GitHub read (src/lib/deps/manifest.ts), so both
// pick the same root.
var RootCandidates = []string{
	"package.json",
	"apps/web/package.json",
	"packages/app/package.json",
	"frontend/package.json",
	"client/package.json",
	"server/package.json",
}

// MaxWorkspaceManifests matches the server's ceiling.
const MaxWorkspaceManifests = 60

// MaxManifests is the server's ceiling on manifests in one upload, the root
// included (MAX_UPLOADED_MANIFESTS in inlinr-web's src/lib/deps/upload.ts).
const MaxManifests = 61

// maxFileBytes skips anything too large to be a hand-written manifest.
const maxFileBytes = 256 * 1024

// keptFields are the only package.json keys sent. Scripts, repository URLs,
// author fields and the rest stay on the machine.
var keptFields = []string{
	"name",
	"version",
	"dependencies",
	"devDependencies",
	"peerDependencies",
	"optionalDependencies",
	"workspaces",
	"catalog",
	"catalogs",
}

// File is one manifest, by its path relative to the repository root.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Upload is the body of POST /api/v1/deps/manifests.
type Upload struct {
	ProjectGitRemote string                       `json:"project_git_remote"`
	RootPath         string                       `json:"root_path"`
	Manifests        []File                       `json:"manifests"`
	PnpmWorkspace    *string                      `json:"pnpm_workspace,omitempty"`
	Installed        map[string]map[string]string `json:"installed,omitempty"`
}

type manifest struct {
	path string
	deps map[string]string // name → range, every dependency block
	raw  map[string]json.RawMessage
}

// Collect reads the manifests under repoRoot. It returns ok=false when no
// manifest is found, which is ordinary: not every repository is a Node one.
func Collect(repoRoot string) (Upload, bool) {
	var root *manifest
	for _, candidate := range RootCandidates {
		if m := readManifest(repoRoot, candidate); m != nil {
			root = m
			break
		}
	}
	// No package.json where one is usually kept: the projects may each sit
	// in a folder of their own. The first becomes the root and is read like
	// any root, workspace included; the others are separate projects, as
	// the next sync finds them.
	var fallback []*manifest
	if root == nil {
		fallback = separateManifests(repoRoot, "")
		if len(fallback) == 0 {
			return Upload{}, false
		}
		root = fallback[0]
	}
	base := dirOf(root.path)

	var pnpmText *string
	var patterns []string
	if data, err := readSmall(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(joinPath(base, "pnpm-workspace.yaml")))); err == nil {
		text := string(data)
		clean := cleanWorkspace(text)
		pnpmText = &clean
		patterns = append(patterns, pnpmPackages(text)...)
	}
	patterns = append(patterns, workspacePatterns(root.raw["workspaces"])...)

	manifests := []*manifest{root}
	inWorkspace := map[string]bool{}
	dirs := expandWorkspaces(repoRoot, base, patterns)
	// A root found in a subfolder was chosen by the side-by-side read, which
	// only trusts what git tracks: its workspace is held to the same rule.
	var held map[string]bool
	if fallback != nil && len(dirs) > 0 {
		specs := make([]string, len(dirs))
		for i, d := range dirs {
			specs[i] = ":(literal)" + joinPath(d, "package.json")
		}
		held, _ = trackedFiles(repoRoot, specs...)
	}
	for _, dir := range dirs {
		if fallback != nil && (!held[joinPath(dir, "package.json")] || inOtherClone(repoRoot, dir)) {
			continue
		}
		if m := readManifest(repoRoot, joinPath(dir, "package.json")); m != nil {
			manifests = append(manifests, m)
			inWorkspace[m.path] = true
		}
	}

	// Projects side by side whenever no workspace is declared, or the root
	// sits in a subfolder: reading the working copy costs nothing, as the
	// server's GitHub read does on the owner's own token.
	var candidates []*manifest
	switch {
	case fallback != nil:
		candidates = fallback[1:]
	case base != "" || len(patterns) == 0:
		candidates = separateManifests(repoRoot, root.path)
	}
	var separate []*manifest
	for _, m := range candidates {
		if inWorkspace[m.path] || (base != "" && strings.HasPrefix(m.path, base+"/")) {
			continue
		}
		separate = append(separate, m)
	}
	// The server refuses a body past its ceiling whole: the side-by-side
	// projects give way first, the workspace next.
	if room := MaxManifests - len(manifests); len(separate) > room {
		separate = separate[:max(room, 0)]
	}
	manifests = append(manifests, separate...)
	if len(manifests) > MaxManifests {
		manifests = manifests[:MaxManifests]
	}
	return upload(repoRoot, root, manifests[1:], pnpmText, separate), true
}

// upload builds the body: the root first, then the others, with the
// versions each lockfile installed. A separate project's come from the
// lockfile beside its own package.json, the rest from the root's.
func upload(repoRoot string, root *manifest, others []*manifest, pnpmText *string, separate []*manifest) Upload {
	base := dirOf(root.path)
	isSeparate := map[*manifest]bool{}
	for _, m := range separate {
		isSeparate[m] = true
	}
	all := append([]*manifest{root}, others...)
	var own []*manifest
	for _, m := range all {
		if !isSeparate[m] {
			own = append(own, m)
		}
	}

	up := Upload{RootPath: root.path, PnpmWorkspace: pnpmText}
	for _, m := range all {
		content, err := json.Marshal(m.raw)
		if err != nil {
			continue
		}
		up.Manifests = append(up.Manifests, File{Path: m.path, Content: string(content)})
	}
	installed := installedVersions(repoRoot, base, own)
	for _, m := range separate {
		for path, versions := range installedVersions(repoRoot, dirOf(m.path), []*manifest{m}) {
			if installed == nil {
				installed = map[string]map[string]string{}
			}
			installed[path] = versions
		}
	}
	up.Installed = installed
	return up
}

// notAProject are top-level folders that hold a project's own code or
// tooling, never a separate project. Same list as the server's GitHub read
// (src/lib/deps/github-manifest.ts).
var notAProject = map[string]bool{
	"node_modules": true, "src": true, "lib": true, "public": true,
	"static": true, "assets": true, "scripts": true, "bin": true,
	"config": true, "types": true, "test": true, "tests": true,
	"__tests__": true, "fixtures": true, "__fixtures__": true,
	"examples": true, "example": true, "dist": true, "build": true,
	"out": true, "coverage": true, "vendor": true, "prisma": true,
	"migrations": true,
}

// projectContainers are folders whose children are usually projects.
var projectContainers = map[string]bool{
	"apps": true, "packages": true, "services": true, "projects": true,
	"sites": true, "libs": true,
}

// MaxSeparateDirs matches the server's ceiling on folders tried.
const MaxSeparateDirs = 20

// maxListedDirs matches the server's ceiling on container folders listed.
const maxListedDirs = 10

// trackedFiles is the set of files git tracks among those the pathspecs
// name, and false when git cannot say (not a repository, no git, a folder
// git refuses as unsafe). A caller that cannot know what the repository
// holds reads nothing more: an untracked or ignored package.json, and the
// folder name in its path, never leave the machine.
func trackedFiles(repoRoot string, pathspecs ...string) (map[string]bool, bool) {
	args := append([]string{"-C", repoRoot, "ls-files", "-z", "--"}, pathspecs...)
	// A git that hangs (a network drive) would leave this detached process
	// behind: past a few seconds, the repository is as unknown as without git.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		return nil, false
	}
	set := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			set[p] = true
		}
	}
	return set, true
}

// inOtherClone reports whether a folder of the working copy is a clone or
// a submodule of its own, which the repository does not hold.
func inOtherClone(repoRoot, dir string) bool {
	_, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(dir), ".git"))
	return err == nil
}

// separateManifests reads the package.json of each top-level folder, and of
// each folder inside the usual containers, leaving rootPath out.
func separateManifests(repoRoot, rootPath string) []*manifest {
	keep := func(name string) bool {
		return !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_") &&
			!notAProject[strings.ToLower(name)]
	}
	var dirs []string
	listed := 0
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() || !keep(e.Name()) {
			continue
		}
		if !projectContainers[strings.ToLower(e.Name())] {
			dirs = append(dirs, e.Name())
			continue
		}
		if listed++; listed > maxListedDirs {
			continue
		}
		children, err := os.ReadDir(filepath.Join(repoRoot, e.Name()))
		if err != nil {
			continue
		}
		for _, c := range children {
			if c.IsDir() && keep(c.Name()) {
				dirs = append(dirs, e.Name()+"/"+c.Name())
			}
		}
	}
	sort.Strings(dirs)
	rootDir := dirOf(rootPath)
	tracked, known := trackedFiles(repoRoot,
		":(glob)*/package.json", ":(glob)*/*/package.json")
	if !known {
		return nil
	}
	var out []*manifest
	tried := 0
	for _, d := range dirs {
		if rootPath != "" && d == rootDir {
			continue
		}
		// Only what the repository holds, as the server reads it on GitHub:
		// never another clone, a submodule or an ignored folder that happens
		// to sit in the working copy.
		if inOtherClone(repoRoot, d) || !tracked[joinPath(d, "package.json")] {
			continue
		}
		if tried++; tried > MaxSeparateDirs {
			break
		}
		if m := readManifest(repoRoot, joinPath(d, "package.json")); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func readSmall(repoRoot, path string) ([]byte, error) {
	return readSized(repoRoot, path, maxFileBytes)
}

// readSized reads a file of the repository. A link is followed only while
// it stays inside the repository: a package.json, or a folder on its path,
// linked to elsewhere on the machine is never read.
func readSized(repoRoot, path string, max int64) ([]byte, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	base, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		return nil, err
	}
	if rel, err := filepath.Rel(base, real); err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, os.ErrPermission
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || info.Size() > max {
		return nil, os.ErrInvalid
	}
	return os.ReadFile(real)
}

// readManifest parses one package.json and keeps only the fields sent.
func readManifest(repoRoot, rel string) *manifest {
	data, err := readSmall(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return nil
	}
	kept := map[string]json.RawMessage{}
	for _, k := range keptFields {
		if v, ok := all[k]; ok {
			kept[k] = v
		}
	}
	deps := map[string]string{}
	for _, block := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
		var m map[string]any
		if json.Unmarshal(kept[block], &m) != nil {
			continue
		}
		for name, v := range m {
			if s, ok := v.(string); ok {
				if _, seen := deps[name]; !seen {
					deps[name] = strings.TrimSpace(s)
				}
			}
		}
	}
	// deps keeps the ranges as written: the lockfile is searched with them.
	for k, v := range kept {
		kept[k] = CleanBlock(v)
	}
	return &manifest{path: rel, deps: deps, raw: kept}
}

// workspacePatterns reads `workspaces` as an array or as { packages: [...] }.
func workspacePatterns(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var obj struct {
		Packages []string `json:"packages"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Packages
	}
	return nil
}

// pnpmPackages reads the `packages:` list of pnpm-workspace.yaml. Only the
// block form pnpm documents (`  - 'apps/*'`); anything else is ignored.
func pnpmPackages(text string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "-") {
			in = strings.HasPrefix(trimmed, "packages:")
			continue
		}
		if !in {
			continue
		}
		item, ok := strings.CutPrefix(trimmed, "-")
		if !ok {
			continue
		}
		item = strings.TrimSpace(item)
		if i := strings.Index(item, " #"); i >= 0 {
			item = strings.TrimSpace(item[:i])
		}
		item = strings.Trim(item, `'"`)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

// expandWorkspaces turns workspace patterns into folders, relative to the
// repository root, sorted and capped like the server's read.
func expandWorkspaces(repoRoot, base string, patterns []string) []string {
	found := map[string]bool{}
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "!") {
			continue
		}
		p = strings.TrimPrefix(strings.TrimSuffix(p, "/"), "./")
		if strings.Contains(p, "..") {
			continue
		}
		rel := joinPath(base, p)
		if prefix, _, ok := strings.Cut(rel, "**"); ok {
			walkPackages(repoRoot, strings.TrimSuffix(prefix, "/"), 3, found)
			continue
		}
		matches, err := filepath.Glob(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		for _, m := range matches {
			r, err := filepath.Rel(repoRoot, m)
			if err != nil {
				continue
			}
			found[filepath.ToSlash(r)] = true
		}
	}
	delete(found, base)
	delete(found, ".")
	var dirs []string
	for d := range found {
		if skipDir(d) {
			continue
		}
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(d), "package.json")); err != nil {
			continue
		}
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	if len(dirs) > MaxWorkspaceManifests {
		dirs = dirs[:MaxWorkspaceManifests]
	}
	return dirs
}

func walkPackages(repoRoot, rel string, depth int, found map[string]bool) {
	if depth < 0 {
		return
	}
	entries, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		child := joinPath(rel, e.Name())
		if skipDir(child) {
			continue
		}
		found[child] = true
		walkPackages(repoRoot, child, depth-1, found)
	}
}

func skipDir(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if part == "node_modules" || strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func dirOf(path string) string {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return ""
	}
	return path[:i]
}

func joinPath(dir, rest string) string {
	if dir == "" {
		return rest
	}
	return dir + "/" + rest
}
