// Package automation knows the files that make the repository of a project
// build and test itself (docs/automation.md, decision 61): the tests, the
// development container and the first files of each component. It writes
// nothing: it tells what the files hold and which are missing.
package automation

import (
	"embed"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/repository"
)

// Pieces is this repository, where the common pieces live.
const Pieces = "aleogr/aleogr"

// Commit is the exact point of the history of this repository a project
// points to. A commit cannot name itself, so a change to a piece reaches
// the projects in two moves: the piece is merged, then this line is moved
// to that point, in a pull request of its own.
const Commit = "cce406c109381bebe39ac0b11fa49104f85b364e"

// Where the two files the console keeps are.
const (
	TestsPath     = ".github/workflows/tests.yml"
	ContainerPath = ".devcontainer/devcontainer.json"
)

// The states of a piece.
const (
	Missing = "missing"
	Present = "present" // there; written once and the project's since
	Current = "current" // there and as the console writes it today
	Behind  = "behind"  // there with something else than is written today
)

//go:embed templates
var templates embed.FS

// File is one file as the console writes it.
type File struct {
	Path    string
	Content []byte
}

// Piece is one part of the automation of a project and how it is in the
// repository.
type Piece struct {
	// Key is "tests", "container" or "component".
	Key string `json:"key"`
	// Component, Kind and Stack are of a component; empty for the others.
	Component string `json:"component,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Stack     string `json:"stack,omitempty"`
	// Path is the file, or the folder of a component.
	Path  string `json:"path"`
	State string `json:"state"`
	// Pinned is the point of the common pieces the tests in the repository
	// point to; empty when it cannot be told.
	Pinned string `json:"pinned,omitempty"`
}

// Laid is the automation of one project against its repository.
type Laid struct {
	Pieces []Piece
	// Write is what a proposal brings: the files that are missing or
	// behind, in the order of their paths.
	Write []File
}

// described is what the automation reads from a project file.
type described struct {
	DisplayName string `json:"displayName"`
	Repo        struct {
		Owner string `json:"owner"`
		Name  string `json:"name"`
	} `json:"repo"`
	Components []component `json:"components"`
}

type component struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Stack   string `json:"stack"`
	Version string `json:"version"`
}

var (
	goVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	folder    = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	pin       = regexp.MustCompile(`project-(?:go|static)\.yml@([0-9a-f]{40})`)
)

// PinOf tells which point of the common pieces a tests file points to.
func PinOf(tests []byte) string {
	if m := pin.FindSubmatch(tests); m != nil {
		return string(m[1])
	}
	return ""
}

// read takes what is needed from a valid project file.
func read(projectFile []byte) (described, error) {
	var d described
	if err := json.Unmarshal(projectFile, &d); err != nil {
		return d, errors.New("the project file cannot be read")
	}
	for i := range d.Components {
		c := &d.Components[i]
		if c.Path == "" {
			c.Path = c.Name
		}
		switch {
		case c.Path != "." && (!folder.MatchString(c.Path) || strings.Contains("/"+c.Path+"/", "/../")):
			return d, errors.New("component " + c.Name + ": " + strconv.Quote(c.Path) + " is not a folder the automation can write to")
		case c.Kind == "static":
		case c.Kind != "service" && c.Kind != "job":
			return d, errors.New("component " + c.Name + ": there is no piece for the kind " + strconv.Quote(c.Kind) + " yet")
		case c.Stack != "go":
			return d, errors.New("component " + c.Name + ": there is no piece for the language " + strconv.Quote(c.Stack) + " yet")
		case !goVersion.MatchString(c.Version):
			return d, errors.New("component " + c.Name + ": " + strconv.Quote(c.Version) + " is not a version of Go, such as 1.24")
		}
	}
	return d, nil
}

// in joins the folder of a component and a file of it.
func in(path, file string) string {
	if path == "." {
		return file
	}
	return path + "/" + file
}

// Tests is the tests file of a project: one job per component, each
// calling a common piece at the exact point, and a last job that says
// whether all passed.
func tests(d described, commit string) []byte {
	last := "tests"
	for _, c := range d.Components {
		if c.Name == last {
			last = "all"
		}
	}
	var b strings.Builder
	b.WriteString("# Written by the console. Do not edit: the console writes this file again,\n" +
		"# by a pull request, when the components or the common pieces change.\n" +
		"name: Tests\n\non:\n  pull_request:\n\npermissions:\n  contents: read\n\n" +
		"concurrency:\n  group: tests-${{ github.ref }}\n  cancel-in-progress: true\n\njobs:\n")
	names := make([]string, 0, len(d.Components))
	for _, c := range d.Components {
		piece := "project-go.yml"
		if c.Kind == "static" {
			piece = "project-static.yml"
		}
		b.WriteString("  " + c.Name + ":\n    uses: " + Pieces + "/.github/workflows/" + piece + "@" + commit +
			"\n    with:\n      path: " + strconv.Quote(c.Path) + "\n")
		if c.Kind == "job" {
			b.WriteString("      kind: job\n")
		}
		b.WriteString("\n")
		names = append(names, c.Name)
	}
	b.WriteString("  " + last + ":\n    name: tests\n    if: always()\n    needs: [" + strings.Join(names, ", ") + "]\n" +
		"    runs-on: ubuntu-latest\n    timeout-minutes: 5\n    steps:\n      - name: All passed\n        env:\n" +
		"          RESULTS: ${{ join(needs.*.result, ' ') }}\n        run: |\n" +
		"          for result in $RESULTS; do\n            if [ \"$result\" != success ]; then\n" +
		"              echo \"Not every component passed: $RESULTS\"\n              exit 1\n            fi\n          done\n")
	return []byte(b.String())
}

// container is the development container of a project: the official base
// image and, with a component in Go, the official Go feature at the newest
// version the components ask for.
func container(d described) []byte {
	newest := ""
	for _, c := range d.Components {
		if c.Stack == "go" && c.Kind != "static" && (newest == "" || older(newest, c.Version)) {
			newest = c.Version
		}
	}
	about := map[string]any{"name": d.DisplayName, "image": "mcr.microsoft.com/devcontainers/base:ubuntu"}
	if newest != "" {
		about["features"] = map[string]any{"ghcr.io/devcontainers/features/go:1": map[string]string{"version": newest}}
	}
	out, _ := json.MarshalIndent(about, "", "  ")
	return append(out, '\n')
}

// older tells whether version a comes before version b.
func older(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m < n
		}
	}
	return false
}

// first is the files a component starts with.
func first(d described, c component) []File {
	fill := strings.NewReplacer("{{name}}", c.Name, "{{project}}", d.DisplayName, "{{go}}", c.Version)
	from := func(dir string, names ...string) []File {
		var out []File
		for _, name := range names {
			text, err := templates.ReadFile("templates/" + dir + "/" + name + ".txt")
			if err != nil {
				panic(err) // the templates are part of the program
			}
			out = append(out, File{Path: in(c.Path, name), Content: []byte(fill.Replace(string(text)))})
		}
		return out
	}
	if c.Kind == "static" {
		return from("static", "Dockerfile", "public/index.html")
	}
	module := "github.com/" + d.Repo.Owner + "/" + d.Repo.Name
	if c.Path != "." {
		module += "/" + c.Path
	}
	mod := File{Path: in(c.Path, "go.mod"), Content: []byte("module " + module + "\n\ngo " + c.Version + "\n")}
	return append(from(c.Kind, "Dockerfile", "main.go", "main_test.go"), mod)
}

// Lay tells, for a valid project file and the files of the main line of
// its repository (each path with its git identifier), how each piece is
// and what a proposal would write.
//
// The tests are the console's: they are written again whenever they differ
// from what is written today. The development container and the first
// files of a component are a start: written once, when they are not there,
// and never over a file of the project. A component has its first files
// when its folder has a Dockerfile.
func Lay(projectFile []byte, tree map[string]string, testsNow []byte) (Laid, error) {
	d, err := read(projectFile)
	if err != nil {
		return Laid{}, err
	}
	var laid Laid
	write := func(f File) {
		laid.Write = append(laid.Write, f)
	}

	wanted := File{Path: TestsPath, Content: tests(d, Commit)}
	piece := Piece{Key: "tests", Path: TestsPath, State: Current}
	switch id, has := tree[TestsPath]; {
	case !has:
		piece.State = Missing
		write(wanted)
	case id != repository.BlobID(wanted.Content):
		piece.State, piece.Pinned = Behind, PinOf(testsNow)
		write(wanted)
	default:
		piece.Pinned = Commit
	}
	laid.Pieces = append(laid.Pieces, piece)

	piece = Piece{Key: "container", Path: ContainerPath, State: Present}
	if _, has := tree[ContainerPath]; !has {
		piece.State = Missing
		write(File{Path: ContainerPath, Content: container(d)})
	}
	laid.Pieces = append(laid.Pieces, piece)

	for _, c := range d.Components {
		piece := Piece{Key: "component", Component: c.Name, Kind: c.Kind, Stack: c.Stack, Path: c.Path, State: Present}
		if c.Kind == "static" {
			piece.Stack = ""
		}
		if _, has := tree[in(c.Path, "Dockerfile")]; !has {
			piece.State = Missing
			for _, f := range first(d, c) {
				if _, has := tree[f.Path]; !has {
					write(f)
				}
			}
		}
		laid.Pieces = append(laid.Pieces, piece)
	}
	sortFiles(laid.Write)
	return laid, nil
}

func sortFiles(files []File) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && files[j].Path < files[j-1].Path; j-- {
			files[j], files[j-1] = files[j-1], files[j]
		}
	}
}

// Paths names the files of a proposal.
func (l Laid) Paths() []string {
	out := make([]string, len(l.Write))
	for i, f := range l.Write {
		out[i] = f.Path
	}
	return out
}
