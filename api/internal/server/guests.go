package server

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
)

// GuestsPath reads the guest list of an environment and puts a guest on it
// (docs/layout.md, "Guests"). It is one step and costs nothing, so it is no
// task: the e-mail of a guest never passes by the notebook. It goes in the
// body, never in the address, which logs keep.
const GuestsPath = "/api/guests"

func (c *connections) guestsAble(w http.ResponseWriter) bool {
	if c.Door.Configured() {
		return true
	}
	writeJSON(w, http.StatusConflict, map[string]string{"error": string(family.NotConnected), "detail": string(family.NotConnected)})
	return false
}

func (c *connections) guestsAnswer(w http.ResponseWriter, r *http.Request, name string) {
	guests, err := c.Door.GuestsOf(r.Context(), name)
	if err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, guests)
}

func (c *connections) guests(w http.ResponseWriter, r *http.Request) {
	if c.guestsAble(w) {
		c.guestsAnswer(w, r, door.Name(r.URL.Query().Get("project"), r.URL.Query().Get("environment")))
	}
}

func (c *connections) guestAdd(w http.ResponseWriter, r *http.Request) {
	if !c.guestsAble(w) {
		return
	}
	var asked struct {
		Project     string `json:"project"`
		Environment string `json:"environment"`
		Email       string `json:"email"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&asked) != nil || !doorcf.Mail(asked.Email) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "not the e-mail address of a guest"})
		return
	}
	name := door.Name(asked.Project, asked.Environment)
	if err := c.Door.EnsureGuest(r.Context(), name, asked.Email); err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	c.guestsAnswer(w, r, name)
}
