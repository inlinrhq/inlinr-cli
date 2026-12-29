package deps

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const fakeToken = "faketoken1"

func TestCollectKeepsNoSecret(t *testing.T) {
	root := t.TempDir()
	url := "git+https://" + fakeToken + "@git.acme.dev/a/b.git#v1"
	write(t, root, "package.json", `{"name":"acme","dependencies":{"zod":"^4","lib":"`+url+`"},
		"workspaces":{"packages":["apps/*"],"catalog":{"shared":"`+url+`"}}}`)
	write(t, root, "pnpm-workspace.yaml", "# "+fakeToken+"\nregistries:\n  default: https://"+fakeToken+
		"@npm.acme.dev/\npackages:\n  - 'apps/*'\ncatalog:\n  \"@acme/x\": '"+url+"' # "+fakeToken+
		"\n  react: ^19.1.0\ncatalogs:\n  old:\n    lib: "+url+"\n  flow: { lib: "+url+" }\noverrides:\n  lib: "+url+"\n")
	write(t, root, "yarn.lock", "\"lib@"+url+"\":\n  version \"1.4.0\"\n")
	up, _ := Collect(root)
	sent, _ := json.Marshal(up)
	if strings.Contains(string(sent), fakeToken) {
		t.Fatalf("a token was sent: %s", sent)
	}
	const clean = "git+https://git.acme.dev/a/b.git#v1"
	if want := `"dependencies":{"zod":"^4","lib":"` + clean + `"}`; !strings.Contains(up.Manifests[0].Content, want) {
		t.Errorf("got %s", up.Manifests[0].Content)
	}
	want := "packages:\n  - 'apps/*'\ncatalog:\n  \"@acme/x\": \"" + clean +
		"\"\n  react: ^19.1.0\ncatalogs:\n  old:\n    lib: \"" + clean + "\"\n"
	if *up.PnpmWorkspace != want {
		t.Errorf("got %s", *up.PnpmWorkspace)
	}
	// The lockfile is searched with the range as written.
	if !reflect.DeepEqual(up.Installed["package.json"], map[string]string{"lib": "1.4.0"}) {
		t.Errorf("got %v", up.Installed)
	}
}
