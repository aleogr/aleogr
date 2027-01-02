package server

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
)

// GuestsPath reads the guest list of an environment, or of a tenant of it,
// and puts a guest on it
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

func (c *connections) guestsAnswer(w http.ResponseWriter, r *http.Request, name string, changed bool, left []string) {
	guests, err := c.Door.GuestsOf(r.Context(), name)
	if err != nil {
		detail := err.Error()
		if changed {
			detail = "the change was made, and the list could not be read again (" + detail + ")"
		}
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": detail})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		doorcf.Guests
		// Left is what could not be done for the guest just taken off.
		Left []string `json:"left,omitempty"`
	}{guests, left})
}

// listOf names the list a call is about: of an environment, or of one of
// its tenants.
func listOf(project, environment, tenant string) string {
	if tenant == "" {
		return door.Name(project, environment)
	}
	return door.TenantList(project, environment, tenant)
}

func (c *connections) guests(w http.ResponseWriter, r *http.Request) {
	if c.guestsAble(w) {
		c.guestsAnswer(w, r, listOf(r.URL.Query().Get("project"), r.URL.Query().Get("environment"), r.URL.Query().Get("tenant")), false, nil)
	}
}

// guestAsked reads whom a call is about, and answers when it cannot.
func (c *connections) guestAsked(w http.ResponseWriter, r *http.Request) (name, email string, ok bool) {
	if !c.guestsAble(w) {
		return "", "", false
	}
	var asked struct {
		Project     string `json:"project"`
		Environment string `json:"environment"`
		Tenant      string `json:"tenant"`
		Email       string `json:"email"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&asked) != nil || !doorcf.Mail(asked.Email) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "not the e-mail address of a guest"})
		return "", "", false
	}
	return listOf(asked.Project, asked.Environment, asked.Tenant), asked.Email, true
}

func (c *connections) guestAdd(w http.ResponseWriter, r *http.Request) {
	name, email, ok := c.guestAsked(w, r)
	if !ok {
		return
	}
	if err := c.Door.EnsureGuest(r.Context(), name, email); err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	c.guestsAnswer(w, r, name, true, nil)
}

// guestRemove takes a guest off the list. The screen asked for
// confirmation; asked twice, it does only what is missing.
func (c *connections) guestRemove(w http.ResponseWriter, r *http.Request) {
	name, email, ok := c.guestAsked(w, r)
	if !ok {
		return
	}
	left, err := c.Door.RemoveGuest(r.Context(), name, email)
	if err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	c.guestsAnswer(w, r, name, true, left)
}
