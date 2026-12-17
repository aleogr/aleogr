package github_test

import (
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/repository/github/githubtest"
)

func writer(t *testing.T) (*githubtest.Vendor, string) {
	v := githubtest.New(t)
	v.Writes = true
	v.Installs = []githubtest.Install{{ID: 2, Account: "operator", Selection: "all", Repos: []string{"operator/old"}}}
	return v, v.Lend()
}

var asked = repository.New{Owner: "operator", Name: "loja", Description: "A shop", Private: true, Merge: "squash",
	DeleteBranchOnMerge: true, Issues: true}

var first = []repository.File{
	{Path: repository.ProjectFilePath, Content: []byte(`{"version": 1}`), Message: "Add the project file"},
	{Path: "README.md", Content: []byte("# Loja\n"), Message: "Add the README"},
}

func TestARepositoryIsCreatedEmptyWithWhatWasAsked(t *testing.T) {
	v, token := writer(t)
	g := client(v)
	made, err := g.Create(ctx, token, asked)
	if err != nil || made.Owner != "operator" || made.Name != "loja" || made.Visibility != "private" || made.ID == "" {
		t.Fatalf("made %+v, %v", made, err)
	}
	with := v.Created["operator/loja"]
	for key, want := range map[string]any{"description": "A shop", "private": true, "auto_init": false, "has_issues": true,
		"has_wiki": false, "has_projects": false, "allow_squash_merge": true, "allow_merge_commit": false,
		"allow_rebase_merge": false, "delete_branch_on_merge": true} {
		if with[key] != want {
			t.Errorf("%s = %v, want %v", key, with[key], want)
		}
	}
	if !v.Empty["operator/loja"] {
		t.Error("the repository was not created empty")
	}
	read, err := g.Repository(ctx, token, "operator", "loja")
	if err != nil || read == nil || read.ID != made.ID {
		t.Fatalf("read back %+v, %v", read, err)
	}
	if _, err := g.Create(ctx, token, asked); family.KindOf(err) != family.Refused || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("created twice: %v", err)
	}
}

func TestARepositoryIsCreatedOnlyInTheAccountOfTheAccess(t *testing.T) {
	v, token := writer(t)
	other := asked
	other.Owner = "acme"
	if _, err := client(v).Create(ctx, token, other); family.KindOf(err) != family.Refused {
		t.Fatalf("got %v", err)
	}
	if len(v.Created) != 0 {
		t.Fatal("it was created")
	}
}

func TestARepositoryThatIsNotThereReadsAsNone(t *testing.T) {
	v, token := writer(t)
	if r, err := client(v).Repository(ctx, token, "operator", "nothing"); r != nil || err != nil {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestTheFirstFilesAreWrittenInOrderAndNotTwice(t *testing.T) {
	v, token := writer(t)
	g := client(v)
	if _, err := g.Create(ctx, token, asked); err != nil {
		t.Fatal(err)
	}
	done, err := g.WriteFirst(ctx, token, "operator", "loja", first)
	if err != nil || strings.Join(done.Paths, " ") != ".aleogr/project.json README.md" || done.Commit != "c0ffee" {
		t.Fatalf("wrote %+v, %v", done, err)
	}
	if got := strings.Join(v.Commits["operator/loja"], " | "); got != "Add the project file | Add the README" {
		t.Fatalf("history: %s", got)
	}
	if v.Written["operator/loja"]["README.md"] != "# Loja\n" || v.Files["operator/loja"] != `{"version": 1}` {
		t.Fatalf("written: %v", v.Written)
	}
	again, err := g.WriteFirst(ctx, token, "operator", "loja", first)
	if err != nil || len(again.Paths) != 0 || len(v.Commits["operator/loja"]) != 2 {
		t.Fatalf("asked twice: %+v, %v", again, err)
	}
}

func TestWritingGoesOnFromAFileThatWasLeftBehind(t *testing.T) {
	v, token := writer(t)
	g := client(v)
	if _, err := g.Create(ctx, token, asked); err != nil {
		t.Fatal(err)
	}
	if _, err := g.WriteFirst(ctx, token, "operator", "loja", first[:1]); err != nil {
		t.Fatal(err)
	}
	done, err := g.WriteFirst(ctx, token, "operator", "loja", first)
	if err != nil || strings.Join(done.Paths, " ") != "README.md" {
		t.Fatalf("wrote %+v, %v", done, err)
	}
}

func TestTheFirstFilesAreNotWrittenOverWhatWasMadeOutside(t *testing.T) {
	v, token := writer(t)
	g := client(v)
	// A repository with history and no project file.
	if _, err := g.WriteFirst(ctx, token, "operator", "old", first); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("got %v", err)
	}
	// One whose project file is another.
	if _, err := g.Create(ctx, token, asked); err != nil {
		t.Fatal(err)
	}
	other := []repository.File{{Path: repository.ProjectFilePath, Content: []byte(`{"version": 2}`), Message: "x"}}
	if _, err := g.WriteFirst(ctx, token, "operator", "loja", other); err != nil {
		t.Fatal(err)
	}
	if _, err := g.WriteFirst(ctx, token, "operator", "loja", first); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("got %v", err)
	}
	if len(v.Commits["operator/old"]) != 0 || len(v.Commits["operator/loja"]) != 1 {
		t.Fatalf("something was written: %v", v.Commits)
	}
}
