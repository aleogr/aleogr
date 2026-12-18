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

// The files a component starts with are the ones this repository tests at
// every pull request (.github/testdata), byte by byte.
func TestTheFirstFilesAreTheTestedOnes(t *testing.T) {
	laid, err := Lay([]byte(loja), map[string]string{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tested := map[string]string{"api": "service", "fechamento": "job", "web": "static"}
	seen := 0
	for _, f := range laid.Write {
		dir, rest, _ := strings.Cut(f.Path, "/")
		fixture, is := tested[dir]
		if !is {
			continue
		}
		seen++
		want, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "testdata", fixture, rest))
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(f.Content) {
			t.Errorf("%s is not .github/testdata/%s/%s:\n%s", f.Path, fixture, rest, f.Content)
		}
	}
	if seen != 10 {
		t.Errorf("%d first files, want 10: %v", seen, laid.Paths())
	}
}

func TestTheTestsCallEachPieceAtTheExactPoint(t *testing.T) {
	laid, _ := Lay([]byte(loja), map[string]string{}, nil)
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
	whole, _ := Lay([]byte(loja), map[string]string{}, nil)
	tree := map[string]string{}
	for _, f := range whole.Write {
		tree[f.Path] = repository.BlobID(f.Content)
	}
	laid, _ := Lay([]byte(loja), tree, nil)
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
	laid, _ = Lay([]byte(loja), tree, old)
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
	 {"name":"job","kind":"job","stack":"go","version":"1.25.1"}]}`), map[string]string{}, nil)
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
		if _, err := Lay([]byte(file), nil, nil); err == nil {
			t.Errorf("accepted %s", file)
		}
	}
}
