package github_test

import (
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func TestAChangeIsProposedFromABranchAndNeverOnTheMainLine(t *testing.T) {
	v, token := writer(t)
	v.Permissions = map[string]any{"contents": "write", "pull_requests": "write"}
	v.Written["operator/old"] = map[string]string{"README.md": "# Old\n", "api/main.go": "package main\n"}
	g := client(v)

	main, err := g.Tree(ctx, token, "operator", "old", "")
	if err != nil || main == nil || !main.Whole || main.Files["api/main.go"] != repository.BlobID([]byte("package main\n")) || len(main.Files) != 2 {
		t.Fatalf("main line: %+v, %v", main, err)
	}
	if none, err := g.Tree(ctx, token, "operator", "old", "aleogr/x"); none != nil || err != nil {
		t.Fatalf("a branch that is not there: %+v, %v", none, err)
	}

	for range 2 { // safe to repeat
		if err := g.Branch(ctx, token, "operator", "old", "aleogr/x"); err != nil {
			t.Fatal(err)
		}
	}
	files := []repository.File{
		{Path: ".github/workflows/tests.yml", Content: []byte("name: Tests\n")},
		{Path: "api/main.go", Content: []byte("package main\n")}, // already there as asked
	}
	done, err := g.Commit(ctx, token, "operator", "old", "aleogr/x", "Add the automation", files)
	if err != nil || strings.Join(done.Paths, " ") != ".github/workflows/tests.yml" || done.Commit == main.Commit {
		t.Fatalf("written %+v, %v", done, err)
	}
	again, err := g.Commit(ctx, token, "operator", "old", "aleogr/x", "Add the automation", files)
	if err != nil || len(again.Paths) != 0 || again.Commit != done.Commit {
		t.Fatalf("written twice: %+v, %v", again, err)
	}
	if _, has := v.Written["operator/old"][".github/workflows/tests.yml"]; has {
		t.Error("the main line was written")
	}
	branch, err := g.Tree(ctx, token, "operator", "old", "aleogr/x")
	if err != nil || branch.Files[".github/workflows/tests.yml"] != repository.BlobID([]byte("name: Tests\n")) || len(branch.Files) != 3 {
		t.Fatalf("branch: %+v, %v", branch, err)
	}
	content, err := g.File(ctx, token, "operator", "old", ".github/workflows/tests.yml", "aleogr/x")
	if err != nil || string(content) != "name: Tests\n" {
		t.Fatalf("read %q, %v", content, err)
	}
	if none, err := g.File(ctx, token, "operator", "old", "nothing", "aleogr/x"); none != nil || err != nil {
		t.Fatalf("a file that is not there: %q, %v", none, err)
	}
	names, err := g.Branches(ctx, token, "operator", "old", "aleogr/")
	if err != nil || strings.Join(names, " ") != "aleogr/x" {
		t.Fatalf("branches %v, %v", names, err)
	}

	ask := repository.Proposal{Branch: "aleogr/x", Title: "Add the automation", Text: "What it brings."}
	first, err := g.Propose(ctx, token, "operator", "old", ask)
	if err != nil || first.Number == 0 || !strings.HasSuffix(first.Link, "/operator/old/pull/12") {
		t.Fatalf("proposed %+v, %v", first, err)
	}
	second, err := g.Propose(ctx, token, "operator", "old", ask)
	if err != nil || second != first || len(v.Pulls["operator/old"]) != 1 {
		t.Fatalf("proposed twice: %+v, %v", second, err)
	}
	if p := v.Pulls["operator/old"][0]; p.Base != "main" || p.Body != "What it brings." {
		t.Errorf("pull request %+v", p)
	}
}

func TestWritingToABranchThatIsNotThereIsRefused(t *testing.T) {
	v, token := writer(t)
	v.Written["operator/old"] = map[string]string{"README.md": "# Old\n"}
	_, err := client(v).Commit(ctx, token, "operator", "old", "aleogr/none", "x", []repository.File{{Path: "a", Content: []byte("a")}})
	if family.KindOf(err) != family.NotFound {
		t.Fatalf("got %v", err)
	}
	if err := client(v).Branch(ctx, token, "operator", "empty", "aleogr/x"); err == nil {
		t.Fatal("branched a repository that is not seen")
	}
}

// A file that leaves goes in the same point of history as the ones that
// change; one that is not there is not asked for.
func TestFilesAreTakenOutInTheSameCommit(t *testing.T) {
	v, token := writer(t)
	v.Permissions = map[string]any{"contents": "write", "pull_requests": "write"}
	v.Written["operator/old"] = map[string]string{"README.md": "# Old\n", "old.yml": "name: Old\n"}
	g := client(v)
	if err := g.Branch(ctx, token, "operator", "old", "aleogr/x"); err != nil {
		t.Fatal(err)
	}
	files := []repository.File{{Path: "README.md", Content: []byte("# New\n")}, {Path: "old.yml", Gone: true}, {Path: "nothing.yml", Gone: true}}
	done, err := g.Commit(ctx, token, "operator", "old", "aleogr/x", "Take it out", files)
	if err != nil || strings.Join(done.Paths, " ") != "README.md old.yml" {
		t.Fatalf("%+v, %v", done, err)
	}
	branch, err := g.Tree(ctx, token, "operator", "old", "aleogr/x")
	if err != nil || len(branch.Files) != 1 || branch.Files["README.md"] != repository.BlobID([]byte("# New\n")) {
		t.Fatalf("branch: %+v, %v", branch, err)
	}
	if v.Written["operator/old"]["old.yml"] == "" {
		t.Error("the main line was written")
	}
	if again, err := g.Commit(ctx, token, "operator", "old", "aleogr/x", "Take it out", files); err != nil || len(again.Paths) != 0 {
		t.Errorf("again: %+v, %v", again, err)
	}
}
