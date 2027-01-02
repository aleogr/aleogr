package cloudflare_test

import (
	"context"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	launched = "aleogr-prd-loja"
	own      = "loja.com.br"
)

func ownDoor(address string) cloudflare.Door {
	return cloudflare.Door{Name: launched, Routes: door.Routes{address: {{Path: "/", Origin: "https://web.example.app"}}}, Same: address,
		Provider: "//iam.example/providers/access", Account: "door@example"}
}

// An environment that is launched answers at the project's own domain,
// which is another domain of the same account.
func TestADoorStandsAtTheDomainOfAProject(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	v.Zones[own] = "active"
	if _, err := c.EnsureList(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := c.EnsureDoor(ctx, ownDoor(own)); err != nil {
			t.Fatal(err)
		}
	}
	doors, err := c.Doors(ctx)
	if err != nil || len(doors) != 1 || doors[0] != (cloudflare.Standing{Address: own, Name: launched, Project: "loja", Environment: "prd", Closed: true, Own: true}) {
		t.Fatalf("%+v, %v", doors, err)
	}
	// It leaves as any other address, also when the domain itself is no
	// longer one the token reads.
	delete(v.Zones, own)
	v.Zones[own] = "moved"
	if err := c.Detach(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveDoor(ctx, launched); err != nil || len(v.Domains)+len(v.Scripts) != 0 {
		t.Errorf("%v: %v %v", err, v.Domains, v.Scripts)
	}
}

func TestADoorStandsOnlyAtADomainThatIsThere(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	v.Zones[own], v.Zones["bistro.com.br"] = "active", "pending"
	for _, address := range []string{"bistro.com.br", "acme.com.br", "www." + own, "example.dev", "a.b.example.dev", "not a domain"} {
		if _, err := c.EnsureList(ctx, launched, address); family.KindOf(err) != family.Refused {
			t.Errorf("the list at %s: %v", address, err)
		}
		if err := c.EnsureDoor(ctx, ownDoor(address)); family.KindOf(err) != family.Refused {
			t.Errorf("the door at %s: %v", address, err)
		}
	}
	if len(v.Calls) != 0 {
		t.Errorf("wrote %v", v.Calls)
	}
}

// What another Worker holds is never taken, on any domain.
func TestTheDomainOfAProjectHeldByAnotherWorkerStays(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	v.Zones[own], v.Domains[own] = "active", "a-site"
	if err := c.EnsureDoor(ctx, ownDoor(own)); family.KindOf(err) != family.MadeOutside {
		t.Errorf("%v", err)
	}
	if err := c.Detach(ctx, launched, own); family.KindOf(err) != family.MadeOutside || v.Domains[own] != "a-site" {
		t.Errorf("%v %v", err, v.Domains)
	}
}
