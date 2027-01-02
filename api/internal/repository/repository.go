// Package repository is the contract of the repository family
// (docs/families.md): what is read and what is written. Each vendor is a
// package below it.
package repository

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"
)

// ProjectFilePath is where a project keeps its file.
const ProjectFilePath = ".aleogr/project.json"

// Repository is one repository as the vendor has it.
type Repository struct {
	ID    string `json:"id"`   // the vendor's own identifier
	Link  string `json:"link"` // its page at the vendor
	Name  string `json:"name"`
	Owner string `json:"owner"`
	// OwnerID is the vendor's own identifier of the owner, and MainLine the
	// branch versions are published from. Filled when one repository is read.
	OwnerID    string    `json:"ownerId,omitempty"`
	MainLine   string    `json:"mainLine,omitempty"`
	Visibility string    `json:"visibility"`
	LastChange time.Time `json:"lastChange"`
	// Managed means the repository has a project file.
	Managed bool      `json:"managed"`
	ReadAt  time.Time `json:"readAt"`
	// Properties is everything the vendor returned, as it came.
	Properties json.RawMessage `json:"properties"`
}

// ProjectFile is the project file of a repository and the point in history
// it was read from.
type ProjectFile struct {
	Content []byte
	Commit  string // the vendor's identifier of that point
	Link    string // the file at that point, at the vendor
	ReadAt  time.Time
}

// New is what a repository is created with. A representative fills what
// its vendor has and says what it left out.
type New struct {
	Owner       string
	Name        string
	Description string
	Private     bool
	// Merge is the single way to merge that is allowed: squash,
	// mergeCommit or rebase.
	Merge               string
	DeleteBranchOnMerge bool
	Issues              bool
	Wiki                bool
	Projects            bool
}

// File is one file to write: its place from the root of the repository,
// what it holds, and the sentence that goes with it in the history. Gone:
// it is taken out instead, and one that is not there is done.
type File struct {
	Path    string
	Content []byte
	Message string
	Gone    bool
}

// Written is what writing the first files answers.
type Written struct {
	Paths  []string // the files this call wrote; the ones already there are not here
	Commit string   // the newest point of the main line afterwards
}

// Tree is the files of a repository at one point of its history.
type Tree struct {
	Commit string
	// Files gives, for each path, the identifier git has for its content.
	Files map[string]string
	// Whole is false when the vendor cut the list short.
	Whole bool
}

// Proposal is a change offered to the main line: the operator merges it,
// never the console.
type Proposal struct {
	Branch string
	Title  string
	Text   string
}

// Proposed is a proposal as the vendor has it.
type Proposed struct {
	Number int
	Link   string // its page at the vendor
}

// BlobID is the identifier git gives to a file with this content: the
// same content has the same identifier in every repository.
func BlobID(content []byte) string {
	h := sha1.New()
	h.Write([]byte("blob " + strconv.Itoa(len(content)) + "\x00"))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}
