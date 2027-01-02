package server

import (
	"context"
	"strings"
	"testing"

	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
)

const guestsOfDev = GuestsPath + "?project=loja&environment=dev"

func TestAGuestIsPutOnTheListAndReadBack(t *testing.T) {
	h := newHosted(t)
	h.enter()
	if code, body, _ := h.call("GET", guestsOfDev); code != 404 {
		t.Errorf("with no list: %d %s", code, body)
	}
	if code, _ := h.send("POST", GuestsPath, `{"project":"loja","environment":"dev","email":"ana@example.com"}`); code != 404 {
		t.Errorf("a guest on a list that is not there: %d", code)
	}
	if _, err := h.vendors.Door.EnsureList(context.Background(), "aleogr-dev-loja", "loja-dev."+doortest.Domain); err != nil {
		t.Fatal(err)
	}
	if code, body, _ := h.call("GET", guestsOfDev); code != 200 || !strings.Contains(body, `"guests":[]`) {
		t.Errorf("empty: %d %s", code, body)
	}
	for _, bad := range []string{`{`, `{"project":"loja","environment":"dev","email":"ana"}`} {
		if code, body := h.send("POST", GuestsPath, bad); code != 400 || strings.Contains(body, "ana") {
			t.Errorf("%s: %d %s", bad, code, body)
		}
	}
	code, body := h.send("POST", GuestsPath, `{"project":"loja","environment":"dev","email":"ana@example.com"}`)
	if code != 200 || !strings.Contains(body, `"email":"ana@example.com"`) || strings.Contains(body, doortest.Token) {
		t.Errorf("added: %d %s", code, body)
	}
	// It is no task, so nothing of it is in the notebook.
	if _, body, _ := h.call("GET", TasksPath); strings.Contains(body, "ana") || !strings.Contains(body, `"tasks":[]`) {
		t.Errorf("tasks: %s", body)
	}
	// Put on the list, and the list did not answer after it: the two are
	// not the same failure, and the answer says which one it was.
	h.door.See(func() { h.door.Calls, h.door.RefuseAfterWrite = nil, "/access/policies" })
	if code, body := h.send("POST", GuestsPath, `{"project":"loja","environment":"dev","email":"caio@example.com"}`); code != 403 ||
		!strings.Contains(body, "the change was made, and the list could not be read again") || strings.Contains(body, "caio") {
		t.Errorf("changed and not read: %d %s", code, body)
	}
	h.door.See(func() { h.door.RefuseAfterWrite = "" })
	// Refused by the vendor: the answer does not carry who it was.
	h.door.See(func() { h.door.Refuse = "/access/policies" })
	if code, body := h.send("POST", GuestsPath, `{"project":"loja","environment":"dev","email":"bia@example.com"}`); code != 403 || strings.Contains(body, "bia") {
		t.Errorf("refused: %d %s", code, body)
	}
}

func TestAGuestIsTakenOffTheList(t *testing.T) {
	h := newHosted(t)
	h.enter()
	ctx := context.Background()
	h.vendors.Door.EnsureList(ctx, "aleogr-dev-loja", "loja-dev."+doortest.Domain)
	h.vendors.Door.EnsureGuest(ctx, "aleogr-dev-loja", "ana@example.com")
	ana := `{"project":"loja","environment":"dev","email":"ana@example.com"}`
	h.door.See(func() { h.door.Refuse = "/access/users" })
	if code, body := h.send("POST", GuestsPath+"/remove", ana); code != 200 || !strings.Contains(body, `"guests":[]`) || !strings.Contains(body, `"left":["sign out","seat"]`) {
		t.Errorf("without the permission: %d %s", code, body)
	}
	h.door.See(func() { h.door.Refuse = "" })
	if code, body := h.send("POST", GuestsPath+"/remove", ana); code != 200 || strings.Contains(body, `"left"`) {
		t.Errorf("asked again: %d %s", code, body)
	}
	if code, _ := h.send("POST", GuestsPath+"/remove", `{"project":"loja","environment":"dev","email":"ana"}`); code != 400 {
		t.Errorf("not an e-mail: %d", code)
	}
}

func TestTheListOfATenantIsApart(t *testing.T) {
	h := newHosted(t)
	h.enter()
	ctx := context.Background()
	h.vendors.Door.EnsureList(ctx, "aleogr-dev-loja", "loja-dev."+doortest.Domain)
	if _, err := h.vendors.Door.EnsureTenantList(ctx, "aleogr-dev-loja", "acme", "acme-loja-dev."+doortest.Domain); err != nil {
		t.Fatal(err)
	}
	h.vendors.Door.EnsureGuest(ctx, "aleogr-dev-loja", "ana@example.com")
	bia := `{"project":"loja","environment":"dev","tenant":"acme","email":"bia@example.com"}`
	if code, body := h.send("POST", GuestsPath, bia); code != 200 || !strings.Contains(body, "bia@") || strings.Contains(body, "ana@") || !strings.Contains(body, `"environment":1`) {
		t.Errorf("added: %d %s", code, body)
	}
	if code, body, _ := h.call("GET", guestsOfDev); code != 200 || strings.Contains(body, "bia@") {
		t.Errorf("of the environment: %d %s", code, body)
	}
	if code, body := h.send("POST", GuestsPath+"/remove", bia); code != 200 || !strings.Contains(body, `"guests":[]`) {
		t.Errorf("removed: %d %s", code, body)
	}
	if code, body, _ := h.call("GET", guestsOfDev+"&tenant=acme"); code != 200 || strings.Contains(body, "bia@") {
		t.Errorf("of the tenant: %d %s", code, body)
	}
	if code, _, _ := h.call("GET", guestsOfDev+"&tenant=bistro"); code != 404 {
		t.Errorf("a tenant with no address: %d", code)
	}
}
