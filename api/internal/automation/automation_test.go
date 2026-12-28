package automation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/repository"
)

const loja = `{"displayName":"Loja","repo":{"owner":"example-org","name":"loja"},"components":[
 {"name":"api","kind":"service","path":"api","stack":"go","version":"1.24"},
 {"name":"fechamento","kind":"job","path":"fechamento","stack":"go","version":"1.24"},
 {"name":"web","kind":"static","path":"web"}]}`

// The same project with the service and the job using the database of
// their environment.
var lojaWithDatabase = strings.NewReplacer(`"version":"1.24"}`, `"version":"1.24","database":"project"}`).Replace(loja)

// The files a component starts with are the ones this repository tests at
// every pull request (.github/testdata), byte by byte.
func TestTheFirstFilesAreTheTestedOnes(t *testing.T) {
	theFirstFiles(t, loja, map[string]string{"api": "service", "fechamento": "job", "web": "static"}, 10)
}

// So are the ones of a component that uses the database.
func TestTheFirstFilesThatEnterTheDatabaseAreTheTestedOnes(t *testing.T) {
	theFirstFiles(t, lojaWithDatabase, map[string]string{"api": "service-database", "fechamento": "job-database"}, 14)
}

// A component on a Go older than the library builds with starts with the
// plain files.
func TestOnAnOlderGoTheFirstFilesAreThePlainOnes(t *testing.T) {
	laid, err := Lay([]byte(strings.ReplaceAll(lojaWithDatabase, "1.24", "1.22")), map[string]string{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range laid.Paths() {
		if strings.Contains(path, "database") || strings.HasSuffix(path, "go.sum") {
			t.Errorf("%s was written for a Go the library does not build with", path)
		}
	}
}

func theFirstFiles(t *testing.T, project string, tested map[string]string, count int) {
	t.Helper()
	laid, err := Lay([]byte(project), map[string]string{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range laid.Write {
		dir, rest, _ := strings.Cut(f.Path, "/")
		fixture, is := tested[dir]
		if !is {
			continue
		}
		seen++
		at := filepath.Join("..", "..", "..", ".github", "testdata", fixture, rest)
		if os.Getenv("WRITE_TESTDATA") != "" {
			os.MkdirAll(filepath.Dir(at), 0o755)
			os.WriteFile(at, f.Content, 0o644)
		}
		want, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(f.Content) {
			t.Errorf("%s is not .github/testdata/%s/%s:\n%s", f.Path, fixture, rest, f.Content)
		}
	}
	if seen != count {
		t.Errorf("%d first files, want %d: %v", seen, count, laid.Paths())
	}
}

func TestTheTestsCallEachPieceAtTheExactPoint(t *testing.T) {
	laid, _ := Lay([]byte(loja), map[string]string{}, nil, "", nil)
	var tests string
	for _, f := range laid.Write {
		if f.Path == TestsPath {
			tests = string(f.Content)
		}
	}
	for _, want := range []string{
		"  api:\n    uses: aleogr/aleogr/.github/workflows/project-go.yml@" + Commit + "\n    with:\n      path: \"api\"\n\n",
		"  fechamento:\n    uses: aleogr/aleogr/.github/workflows/project-go.yml@" + Commit + "\n    with:\n      path: \"fechamento\"\n      kind: job\n",
		"  web:\n    uses: aleogr/aleogr/.github/workflows/project-static.yml@" + Commit + "\n",
		"  tests:\n    name: tests\n    if: always()\n    needs: [api, fechamento, web]\n",
		"on:\n  pull_request:\n",
		"permissions:\n  contents: read\n",
	} {
		if !strings.Contains(tests, want) {
			t.Errorf("the tests lack:\n%s\nin:\n%s", want, tests)
		}
	}
	for _, never := range []string{"secrets", "pull_request_target", "workflow_run", "\t"} {
		if strings.Contains(tests, never) {
			t.Errorf("the tests hold %q", never)
		}
	}
	if len(Commit) != 40 || PinOf([]byte(tests)) != Commit {
		t.Errorf("pinned to %q", PinOf([]byte(tests)))
	}
}

func TestWhatIsThereIsNeverWrittenOver(t *testing.T) {
	whole, _ := Lay([]byte(loja), map[string]string{}, nil, "", nil)
	tree := map[string]string{}
	for _, f := range whole.Write {
		tree[f.Path] = repository.BlobID(f.Content)
	}
	laid, _ := Lay([]byte(loja), tree, nil, "", nil)
	if len(laid.Write) != 0 {
		t.Errorf("everything is there and yet: %v", laid.Paths())
	}
	for _, p := range laid.Pieces {
		if p.State != Current && p.State != Present {
			t.Errorf("%s %s is %s", p.Key, p.Component, p.State)
		}
	}

	// Older tests, a container of the project's own, a component with a
	// file of its own and no Dockerfile.
	old := []byte("uses: aleogr/aleogr/.github/workflows/project-go.yml@" + strings.Repeat("a", 40))
	tree[TestsPath] = repository.BlobID(old)
	tree[ContainerPath] = "anything"
	delete(tree, "api/Dockerfile")
	tree["api/main.go"] = "the project's own"
	laid, _ = Lay([]byte(loja), tree, old, "", nil)
	if got := strings.Join(laid.Paths(), " "); got != ".github/workflows/tests.yml api/Dockerfile" {
		t.Errorf("proposed %q", got)
	}
	if p := laid.Pieces[0]; p.State != Behind || p.Pinned != strings.Repeat("a", 40) {
		t.Errorf("tests: %+v", p)
	}
	if laid.Pieces[1].State != Present || laid.Pieces[2].State != Missing {
		t.Errorf("pieces: %+v", laid.Pieces)
	}
}

func TestTheContainerAndTheRoot(t *testing.T) {
	laid, err := Lay([]byte(`{"displayName":"Acme","repo":{"owner":"example-org","name":"acme"},"components":[
	 {"name":"tests","kind":"service","path":".","stack":"go","version":"1.24"},
	 {"name":"job","kind":"job","stack":"go","version":"1.25.1"}]}`), map[string]string{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range laid.Write {
		files[f.Path] = string(f.Content)
	}
	if !strings.Contains(files[ContainerPath], `"version": "1.25.1"`) || !strings.Contains(files[ContainerPath], `"name": "Acme"`) {
		t.Errorf("container:\n%s", files[ContainerPath])
	}
	if files["go.mod"] != "module github.com/example-org/acme\n\ngo 1.24\n" || files["job/go.mod"] != "module github.com/example-org/acme/job\n\ngo 1.25.1\n" {
		t.Errorf("modules: %q %q", files["go.mod"], files["job/go.mod"])
	}
	// A component called "tests" does not take the place of the last job.
	if !strings.Contains(files[TestsPath], "  all:\n    name: tests\n") {
		t.Errorf("tests:\n%s", files[TestsPath])
	}
}

func TestWhatHasNoPieceIsSaid(t *testing.T) {
	for _, file := range []string{
		`{"components":[{"name":"api","kind":"service","stack":"rust","version":"1"}]}`,
		`{"components":[{"name":"api","kind":"service","stack":"go","version":"latest"}]}`,
		`{"components":[{"name":"api","kind":"static","path":"../x"}]}`,
		`{"components":[{"name":"api","kind":"app"}]}`,
	} {
		if _, err := Lay([]byte(file), nil, nil, "", nil); err == nil {
			t.Errorf("accepted %s", file)
		}
	}
}

const padaria = `{"name":"padaria","displayName":"Padaria","repo":{"owner":"example-org","name":"padaria"},"components":[
 {"name":"api","kind":"service","path":"api","stack":"go","version":"1.24"},
 {"name":"web","kind":"service","path":"web","stack":"go","version":"1.24"},
 {"name":"fechamento","kind":"job","path":"fechamento","stack":"go","version":"1.24"},
 {"name":"ajuda","kind":"static","path":"ajuda"}],
 "environments":[{"name":"dev","region":"us-central1","versions":{"source":"latest"}},
  {"name":"uat","region":"us-central1","versions":{"source":"promoted","from":"dev","confirm":false}}]}`

func TestAnEnvironmentThatTakesTheNewestAndIsInTheCloudGetsTheFileThatPublishes(t *testing.T) {
	places := []Place{{Environment: "dev", Box: "aleogr-dev-padaria-a4d2", Number: "700001"}, {Environment: "uat", Box: "aleogr-uat-padaria-b5e3", Number: "700002"}}
	laid, err := Lay([]byte(padaria), map[string]string{}, nil, "main", places)
	if err != nil {
		t.Fatal(err)
	}
	var file string
	for _, f := range laid.Write {
		if strings.HasPrefix(f.Path, ".github/workflows/publish-") {
			if f.Path != PublishPath("dev") || file != "" {
				t.Fatalf("published: %s", f.Path)
			}
			file = string(f.Content)
		}
	}
	// One entry per service, per job and per static site; the promoted environment has no file.
	want := `# Written by the console. Do not edit: the console writes this file again,
# by a pull request, when the services or the common pieces change.
name: Publish dev

on:
  push:
    branches: ["main"]

permissions:
  contents: read
  id-token: write

jobs:
  api:
    uses: aleogr/aleogr/.github/workflows/project-publish.yml@` + Commit + `
    with:
      path: "api"
      service: padaria-api
      box: aleogr-dev-padaria-a4d2
      region: us-central1
      registry: padaria
      provider: projects/700001/locations/global/workloadIdentityPools/github/providers/repository
      account: aleogr-publisher@aleogr-dev-padaria-a4d2.iam.gserviceaccount.com

  web:
    uses: aleogr/aleogr/.github/workflows/project-publish.yml@` + Commit + `
    with:
      path: "web"
      service: padaria-web
      box: aleogr-dev-padaria-a4d2
      region: us-central1
      registry: padaria
      provider: projects/700001/locations/global/workloadIdentityPools/github/providers/repository
      account: aleogr-publisher@aleogr-dev-padaria-a4d2.iam.gserviceaccount.com

  fechamento:
    uses: aleogr/aleogr/.github/workflows/project-publish.yml@` + Commit + `
    with:
      path: "fechamento"
      job: padaria-fechamento
      box: aleogr-dev-padaria-a4d2
      region: us-central1
      registry: padaria
      provider: projects/700001/locations/global/workloadIdentityPools/github/providers/repository
      account: aleogr-publisher@aleogr-dev-padaria-a4d2.iam.gserviceaccount.com

  ajuda:
    uses: aleogr/aleogr/.github/workflows/project-publish.yml@` + Commit + `
    with:
      path: "ajuda"
      kind: static
      service: padaria-ajuda
      box: aleogr-dev-padaria-a4d2
      region: us-central1
      registry: padaria
      provider: projects/700001/locations/global/workloadIdentityPools/github/providers/repository
      account: aleogr-publisher@aleogr-dev-padaria-a4d2.iam.gserviceaccount.com
`
	if file != want {
		t.Fatalf("the file that publishes:\n%s", file)
	}
	// The piece this repository holds is the one the file calls.
	if _, err := os.Stat(filepath.Join("..", "..", "..", ".github", "workflows", "project-publish.yml")); err != nil {
		t.Fatal(err)
	}

	// In the repository as written: up to date. Changed: behind, written again.
	tree := map[string]string{PublishPath("dev"): repository.BlobID([]byte(want))}
	state := func(tree map[string]string, places []Place, main string) string {
		laid, _ := Lay([]byte(padaria), tree, nil, main, places)
		for _, p := range laid.Pieces {
			if p.Key == "publish" {
				return p.Environment + " " + p.State
			}
		}
		return ""
	}
	if got := state(tree, places, "main"); got != "dev current" {
		t.Errorf("as written: %q", got)
	}
	if got := state(map[string]string{PublishPath("dev"): "0000"}, places, "main"); got != "dev behind" {
		t.Errorf("changed: %q", got)
	}
	// Not in the cloud, or the cloud not read: no piece at all.
	if got := state(tree, nil, "main"); got != "" {
		t.Errorf("not in the cloud: %q", got)
	}
	// Names that could not be written safely in the file leave it out.
	if got := state(tree, []Place{{Environment: "dev", Box: "x\n  y: z", Number: "1"}}, "main"); got != "" {
		t.Errorf("a box with a strange name: %q", got)
	}
	if got := state(tree, places, "ma\"in"); got != "" {
		t.Errorf("a line with a strange name: %q", got)
	}
}
