# Règles propres à inlinr-cli

Les règles communes à toutes les apps de Thibault viennent avec le kit commun,
un plugin de son compte Claude chargé dans chaque fil : le socle qu'il
rappelle au début du fil, la skill `socle:rules` pour un sujet (git, PR,
relecture, qualité, textes, CI, Linear, fils, remise en question d'un choix),
`socle:traps` pour les pièges des outils, et les relecteurs communs
(`socle:review-code`, `socle:review-ops`). Là où un fil n'a pas le kit, les
mêmes règles sont dans 7IBO/socle (`kit/floor.md`, `code/`). Ce fichier ne
garde que ce qui est propre à inlinr-cli, et gagne là où il en dit plus ; le
CLAUDE.md gagne sur lui. Mémo écrit le 9/12/2026, à la place de la copie des
règles du socle (commit c05cb7c). Chat en français ; commits, PR, code,
commentaires, README et notes de release en anglais.

## Ce qui attend Thibault

- La production est ce que les machines installent : une release (un merge
  qui change `VERSION`) est une publication, elle attend son mot. Sans son
  mot, un tag ou une release publiés ne se suppriment ni ne se réécrivent, et
  la clé de signature ne change pas.

## Git

- Identité de commit : `Thibault <71017357+7IBO@users.noreply.github.com>`. Un
  conteneur cloud signe « Claude » par défaut : le hook `SessionStart` de
  `.claude/settings.json` règle l'identité et copie `.githooks/` dans
  `.git/hooks/`, dans le cloud seulement. Sur un PC, une fois par clone : les
  deux `git config`, puis `cp .githooks/* .git/hooks/`. Les squash faits par
  GitHub prennent l'adresse du compte : tant que « Keep my email addresses
  private » n'est pas coché dans les réglages GitHub de Thibault (son geste),
  ils portent son adresse Gmail. Relevé du 24/11 : c'est le cas de tous les
  derniers commits de `main` de ce dépôt public ; ceux des PR portent bien la
  noreply.
- `.githooks/commit-msg` refuse une ligne d'attribution dans un message ;
  l'étape « No attribution » de la CI relit les commits de la PR et refuse une
  branche `claude/`, mais ne lit ni le titre ni le corps de la PR (écart
  au 24/11 : emblem.run et Koleko les lisent quand la PR passe prête).
  `.githooks/pre-push` refuse un push direct sur `main` (garde local, pas une
  protection de GitHub).
- Une branche par ticket : le `gitBranchName` de Linear, sans le changer (on
  renomme le ticket avant), partie du dernier `origin/main`. Jamais de push
  forcé sur `main`, jamais de réécriture d'une branche partagée.
- Une branche fusionnée est supprimée : « Automatically delete head
  branches » coché dans les réglages du dépôt, un geste de Thibault. Relevé
  du 24/11 : 46 branches fusionnées restaient dans les cinq dépôts d'Inlinr.
- Commits en Conventional Commits, en anglais : `type(scope): summary`
  (impératif, minuscules, sans point, 72 caractères au plus), le pourquoi en
  dessous, puis `Refs: THI-NN`. Types : feat, fix, perf, refactor, docs, test,
  build, ci, chore, revert, style ; `!` pour un changement cassant.
- L'id d'un ticket vit dans Linear, la branche, la PR et le message de commit ;
  jamais dans le code, un commentaire, un nom, un test, la doc ou un chemin :
  le pourquoi s'écrit en mots. Aucun contrôle ne le tient ici, il se vérifie
  en relecture.

## Pull requests

1. Ticket Linear prêt : problème, pour qui, proposition, « fait quand »
   vérifiable, mesure après sortie, ce qu'il faudra publier.
2. Branche, PR **en brouillon** dès le premier push : le travail et les
   relectures s'y font. Elle passe prête **une seule fois**, à la fin.
3. Les contrôles de `ci.yml` passent dans la session avant chaque push :
   `gofmt -l .` (aucune sortie), `go vet ./...`, `go build ./...`,
   `go test ./...`, `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...`.
4. Deux relectures indépendantes (plus bas), chaque remarque corrigée ou
   répondue dans le corps. Une seule suffit pour une PR de moins de 200 lignes
   changées qui ne touche ni à la sécurité ni à ce qui quitte la machine, et
   pour une PR de docs seules.
5. Merge en squash quand la CI est verte, sans conflit ni remarque ouverte,
   sous une seule forme : en titre, celui de la PR suivi de son numéro
   (`type(scope): summary (THI-NN) (#N)`) ; en message, son Summary en
   quelques lignes, puis `Refs: THI-NN` (une PR sans ticket garde le titre et
   le numéro, sans cette ligne). Jamais le message par défaut de GitHub ni de
   trailer. Une PR dont la base a bougé depuis sa dernière CI est mise à
   jour avant. Ticket en Done ; ce qui reste à publier est écrit.
6. Un fil qui s'arrête laisse une note de passation en commentaire du ticket
   (fait, reste, prochaine action, qui la porte).

Titre : `type(scope): summary (THI-NN)`, en anglais, 100 caractères au plus
hors le numéro de PR que le squash ajoute ; il devient le commit sur `main`.
Corps : [.github/pull_request_template.md](../.github/pull_request_template.md).
Verification dit ce qui a tourné, ce que ça a donné et ce que les relectures
ont changé. Deployment dit « none », ou la release : le numéro de `VERSION` et
l'ordre avec les autres dépôts. Le corps s'écrit avec `update_diff` du connecteur Linear : `gh api` remet le pied d'attribution (`socle:traps`).

`main` est protégée là où un merge livre : PR obligatoire, squash seul,
contrôle de CI requis (modèle : `.github/rulesets/main.json` de Koleko).
Au 24/11, ce dépôt ne l'a pas,
alors qu'un merge qui change la version publie.
Les réglages du dépôt prennent le titre et le message de squash de la PR,
suppriment la branche au merge et coupent le commit de fusion et le rebase.
Ce sont des réglages de Thibault : une session ne les change pas elle-même.

## Relecture

Les relecteurs sont les agents de `.claude/agents/` : ils n'ont pas écrit le
changement et reçoivent le numéro de PR, le ticket et le diff, **jamais le
récit de l'auteur**. Quand un seul suffit, c'est le premier de la ligne.

| La PR touche | Relecteurs |
|---|---|
| Commandes, file d'attente, client HTTP, MCP, lecture de git ou des manifestes | code, deux fois : justesse et cas limites, puis charge (appels à inlinr.com, verrous SQLite, durée de `heartbeat`) |
| Workflows, signature et mise à jour automatique, jeton, ce qui quitte la machine | code + ops |
| Docs ou outillage seuls | code, une fois (étape 4 du cycle) : les faits et commandes, et l'effet sur les autres règles |

- **Code** : justesse (vide, null, cas limites, plusieurs `inlinr` lancés en
  même temps sur la même file, un verrou tenu pendant un appel réseau) ; rien
  de lu ni d'envoyé sans borne ; sécurité (entrée vers un shell ou un chemin
  d'URL, jeton ou chemin personnel dans les logs ou un signalement) ; coût
  (appels à inlinr.com, durée de `heartbeat`) ; le contrat avec le serveur.
- **Ops** : l'ordre de sortie entre les dépôts, la signature, le retour
  arrière, les secrets et les actions épinglées de `release.yml`, ce qu'une
  release fait sur chaque machine.

Les remarques vont dans la section Reviews du corps (rôle, commit lu, la plus
grave d'abord, chacune avec sa réponse : corrigée, avec le commit, ou pourquoi
pas), jamais en commentaire GitHub : l'outil y ajoute une ligne d'attribution
qu'on ne peut pas retirer. Après les corrections, un relecteur vérifie les
corrections seules.

**Refusent une PR** : un secret, un id de ticket dans le code, une attribution
à une IA ; un drapeau ou un champ du contrat changé sans le changement
correspondant dans les autres dépôts ni ordre de sortie écrit ; une donnée
nouvelle qui quitte la machine sans que le README le dise, ou un service
nouveau qui reçoit des données personnelles sans être nommé dans la politique
de confidentialité d'inlinr.com ; un contrôle contourné (règle désactivée,
test sauté).

## Qualité du code

- `gofmt` formate et `go vet` vérifie, tous deux en CI : on ne se bat pas
  contre eux. Une règle qui revient en relecture devient un contrôle, pas une
  phrase de plus dans le CLAUDE.md.
- Un paquet par sujet dans `internal/`, un fichier par commande dans
  `cmd/inlinr/`.
- Dépendances à leur dernière version stable, vérifiées une fois par mois et
  tout de suite pour une faille (`govulncheck` en CI). Pas de bot de mise à jour.
  La passe se fait depuis inlinr-web, avec sa skill `deps`
  (`.claude/skills/deps`, section « The plugins ») : ce dépôt n'en a pas de
  copie (tranché le 02/12, Thibault peut le rouvrir).
- Une règle ou un contrat qui change met à jour, dans la même PR, le CLAUDE.md
  et le README (commandes, clés de configuration), puis la section du contrat
  des autres dépôts, par une PR dans chacun.

## Textes

Les règles d'écriture communes (`socle:rules`, textes) valent pour le README,
les messages de la CLI, les notes de release, les commits, les PR et les
tickets. Une promesse se dit une fois et se vérifie dans le code : ce que le
README dit envoyer ou ne jamais envoyer est ce que le binaire fait. Aucun
contrôle ne tient ces règles ici : elles se vérifient en relecture.

## CI et releases

- Le dépôt est public : ses minutes GitHub Actions ne sont pas comptées dans
  le budget de l'organisation (3 000 par mois, pour inlinr-web).
- La CI (`ci.yml`) tourne sur les PR seulement, en un seul job, jamais sur un
  push vers `main` : `main` n'est vérifié que par la PR. Elle tourne à chaque
  push sur une PR, brouillon compris (ni filtre sur les brouillons ni
  `timeout-minutes`). Aucune tâche planifiée dans GitHub Actions.
- Chaque job a un `timeout-minutes`, pour qu'un test bloqué ne brûle pas
  les 6 heures par défaut : écart au 24/11 : absent de `ci.yml` comme de
  `release.yml`.
- Un job qui tient un jeton de publication fige ses outils : les actions
  par leur commit, la version de bun ou de Go, les outils de publication par
  le lockfile. Tenu au 24/11 : `release.yml`,
  qui tient la clé de signature, fige ses actions par commit ; sa version
  de Go suit la ligne 1.25, pas un correctif exact.
- Une release part quand un merge sur `main` change `VERSION` (X.Y.Z) :
  `release.yml` pose le tag, compile pour cinq cibles, signe `SHA256SUMS.txt`
  et publie. Une PR qui ne veut pas publier ne touche pas à `VERSION`.
- Une release ne se rappelle pas : l'extension VS Code lance `inlinr upgrade`
  60 s après son démarrage puis toutes les 4 h. Le retour arrière est une
  version de plus (un revert mergé, avec un numéro au-dessus). Jamais une
  release pour « voir » un changement (`make build` donne le binaire) ; deux
  par jour au plus, la seconde pour un correctif.
- L'ordre entre les dépôts : inlinr-web d'abord pour un champ ou un point
  d'entrée nouveau, puis la CLI, puis l'extension qui s'en sert (`heartbeat`
  sort en 2 sur un drapeau inconnu).
- Après une release : ses notes disent ce qui change, et
  `inlinr upgrade --check` voit la version.

## Appels à inlinr.com et erreurs

La CLI n'appelle que inlinr.com (ingest, flux d'appareil, `/api/v1/*`) et
GitHub (la dernière release, pour `upgrade`).

- **Un délai à chaque appel**, par le client HTTP ou un `context.WithTimeout` :
  30 s pour tout `heartbeat`, 2 s pour un signalement d'erreur. Écart au
  24/11 : le flux d'appareil (`internal/device/flow.go`) appelle sans délai
  propre.
- **On ne relance que ce qui peut passer**, jamais dans la même exécution : un
  lot que le serveur n'a pas pris (réseau, 5xx) reste dans la file SQLite et
  repart au lancement suivant. Un 400 est jeté, un 401 arrête l'envoi et
  demande `inlinr activate`. Écart au 24/11 : un autre 4xx laisse aussi le lot
  dans la file, et `Retry-After` n'est pas lu.
- **Le serveur n'est pas chargé plus que prévu** : hors enregistrements, un
  beat par fichier toutes les 2 min (`heartbeat_rate_limit_seconds`) ; des
  lots de 25 ; `sync-deps` une fois par jour et par dépôt.
- **Sans réseau ou sans jeton, rien ne casse** : `heartbeat` garde le beat
  dans la file ou s'arrête sans signalement, `mcp` démarre quand même.
- **Ce qui est stocké survit au code qui l'a écrit** : les fichiers de
  `~/.inlinr/` sont écrits par une version et lus par la suivante, et
  `config.toml` est partagé avec le plugin Claude Code. Un format reste
  lisible par l'ancienne version ; une clé de configuration nouvelle s'écrit
  aussi dans le README.
- **Une erreur arrive à un endroit que quelqu'un lit** : `internal/report`
  l'envoie à Admin → Errors d'inlinr.com, sans jeton, le dossier personnel
  remplacé par `~`, la même erreur une fois par jour et par machine au plus.
  Un log ne cite jamais le jeton.

## Clés et fuites

- `RELEASE_SIGNING_KEY` (secret GitHub Actions du dépôt, clé privée Ed25519,
  Thibault en garde la copie) signe chaque release ; la clé publique est
  `internal/release/release-key.pub.pem`. La changer se fait en deux temps :
  une CLI et une extension qui portent la nouvelle clé publique sortent
  d'abord.
- Le jeton d'un appareil (`in_d_…`) vit dans `~/.inlinr/config.toml` ; les
  tests passent par `INLINR_HOME` vers un dossier temporaire. Un fichier de
  secrets n'est jamais lu par une IA, quel que soit l'outil (Read, `cat`,
  `grep`) : un `.env`, une clé privée, le `config.toml` d'une vraie machine.
- Une clé par usage, avec le droit le plus petit qui suffit. Rotation tout de
  suite quand elle a pu fuiter (affichée dans un journal, une capture, un fil,
  un commit même effacé), partout où elle vit ; l'ancienne est révoquée après.
  Puis lire les journaux du service et écrire ce qui s'est passé dans le ticket.
