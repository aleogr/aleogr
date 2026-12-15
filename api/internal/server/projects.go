package server

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

// ProjectsPath reads every project the repository connection sees: each
// repository with a project file, and the file with what is wrong in it.
const ProjectsPath = "/api/projects"

// How many project files are read at the same time.
const filesTogether = 4

// found is one project: its repository and its file.
type found struct {
	Repository repository.Repository `json:"repository"`
	File       projectFile           `json:"file"`
}

// fileNotRead is a repository that has a project file the console could
// not read: shown as such, beside the others.
type fileNotRead struct {
	Repository repository.Repository `json:"repository"`
	Kind       string                `json:"kind"` // the error in common words
	Why        string                `json:"why"`
}

type projectsAnswer struct {
	Projects []found       `json:"projects"`
	NotRead  []fileNotRead `json:"notRead"`
	// WithoutFile counts the repositories seen that have no project file:
	// they are not projects of the console.
	WithoutFile int       `json:"withoutFile"`
	ReadAt      time.Time `json:"readAt"`
}

// checked is the answer about one project file. Nil: there is no file.
func checked(file *repository.ProjectFile, at time.Time) projectFile {
	answer := projectFile{Problems: []project.Problem{}, ReadAt: at}
	if file == nil {
		return answer
	}
	answer.Found, answer.Commit, answer.Link, answer.ReadAt = true, file.Commit, file.Link, file.ReadAt
	if problems := project.Check(file.Content); len(problems) > 0 {
		answer.Problems = problems
	} else {
		answer.Valid = true
	}
	if json.Valid(file.Content) {
		answer.Content = file.Content
	}
	return answer
}

func (c *connections) projects(w http.ResponseWriter, r *http.Request) {
	access, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	list, err := c.GitHub.Repositories(r.Context(), access.Token)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	answer := projectsAnswer{Projects: []found{}, NotRead: []fileNotRead{}, ReadAt: c.Now().UTC()}
	var with []repository.Repository
	for _, repo := range list {
		if repo.Managed {
			// The whole answer of the vendor stays with the list of repositories.
			repo.Properties = nil
			with = append(with, repo)
		} else {
			answer.WithoutFile++
		}
	}
	files := make([]*repository.ProjectFile, len(with))
	errs := make([]error, len(with))
	var (
		wait  sync.WaitGroup
		slots = make(chan struct{}, filesTogether)
	)
	for i := range with {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			files[i], errs[i] = c.GitHub.ProjectFile(r.Context(), access.Token, with[i].Owner, with[i].Name)
		}(i)
	}
	wait.Wait()
	for i, repo := range with {
		switch {
		case errs[i] != nil:
			answer.NotRead = append(answer.NotRead, fileNotRead{Repository: repo, Kind: string(family.KindOf(errs[i])), Why: errs[i].Error()})
		case files[i] == nil:
			// The file left between the two readings.
			answer.WithoutFile++
		default:
			answer.Projects = append(answer.Projects, found{Repository: repo, File: checked(files[i], answer.ReadAt)})
		}
	}
	writeJSON(w, http.StatusOK, answer)
}
