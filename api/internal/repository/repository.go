// Package repository is the contract of the repository family
// (docs/families.md), reading part. Each vendor is a package below it.
package repository

import (
	"encoding/json"
	"time"
)

// ProjectFilePath is where a project keeps its file.
const ProjectFilePath = ".aleogr/project.json"

// Repository is one repository as the vendor has it.
type Repository struct {
	ID         string    `json:"id"`   // the vendor's own identifier
	Link       string    `json:"link"` // its page at the vendor
	Name       string    `json:"name"`
	Owner      string    `json:"owner"`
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

// Reach says what the access lets the console see and do.
type Reach struct {
	Accounts []string `json:"accounts"` // whose repositories are seen
	Can      []string `json:"can"`      // the permissions, as the vendor names them
	Sees     string   `json:"sees"`     // a sentence on what is and is not seen
	Manage   string   `json:"manage"`   // where the operator changes it, at the vendor
}
