package gcp

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// Promotion (decision 68): the version that runs in one environment is put
// to run in another, from the registry it is already in, named by its
// exact digest. Nothing is copied.

// Image is the name of an image kept in a registry of the vendor.
type Image struct {
	Region, Box, Registry, Name string
	Tag                         string // empty when the digest names it
	Digest                      string // "sha256:…"; empty when the tag names it
}

var imageName = regexp.MustCompile(`^([a-z]+(?:-[a-z]+)+[0-9])-docker\.pkg\.dev/([a-z][a-z0-9-]{4,28}[a-z0-9])/([a-z][a-z0-9-]{0,62})/([a-z0-9][a-z0-9._-]*)(?::([A-Za-z0-9_][A-Za-z0-9_.-]{0,127})|@(sha256:[0-9a-f]{64}))$`)

// ParseImage reads the name of an image. One kept anywhere else, such as
// the vendor's sample, is not one that can be promoted.
func ParseImage(ref string) (Image, bool) {
	m := imageName.FindStringSubmatch(ref)
	if m == nil {
		return Image{}, false
	}
	return Image{Region: m[1], Box: m[2], Registry: m[3], Name: m[4], Tag: m[5], Digest: m[6]}, true
}

// Exact is the image named by its digest.
func (i Image) Exact() string {
	return i.Region + "-docker.pkg.dev/" + i.Box + "/" + i.Registry + "/" + i.Name + "@" + i.Digest
}

func (g *GCP) repository(i Image) string {
	return g.at(hostRegistry) + "/v1/projects/" + url.PathEscape(i.Box) + "/locations/" + url.PathEscape(i.Region) + "/repositories/" + url.PathEscape(i.Registry)
}

// Digest finds the digest a tag names now.
func (g *GCP) Digest(ctx context.Context, access family.Access, i Image) (Image, error) {
	if i.Digest != "" {
		return i, nil
	}
	var tag struct {
		Version string `json:"version"`
	}
	_, err := g.get(ctx, access.Token, g.repository(i)+"/packages/"+url.PathEscape(i.Name)+"/tags/"+url.PathEscape(i.Tag), &tag)
	if missing(err) {
		return i, &family.Error{Kind: family.NotFound, Detail: "the image " + i.Name + ":" + i.Tag + " is no longer in the registry " + i.Registry}
	}
	if err != nil {
		return i, err
	}
	i.Digest = last(tag.Version)
	if _, ok := ParseImage(i.Exact()); !ok {
		return i, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say the digest of " + i.Name + ":" + i.Tag}
	}
	return i, nil
}

// EnsureReader lets what runs the programs of another box, by its number,
// read the registry an image is in: that registry alone, and only read.
func (g *GCP) EnsureReader(ctx context.Context, access family.Access, i Image, number string) error {
	return g.grant(ctx, access.Token, http.MethodGet, g.repository(i), "roles/artifactregistry.reader",
		runs(number))
}

// Placed is one program in a box: a service or a job.
type Placed struct {
	Box, Region, Name string
	Job               bool
}

func (g *GCP) placed(p Placed) string {
	kind := "services"
	if p.Job {
		kind = "jobs"
	}
	return g.at(hostRun) + "/v2/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/" + kind + "/" + url.PathEscape(p.Name)
}

// Running is what a program runs.
type Running struct {
	Image   string
	Version string // the name people know the version by, when it was written
	Fine    bool   // the vendor says it came up
	Most    int    // how many instances it may have at once; zero: no ceiling
}

// kept is a service or a job as the vendor keeps it, with everything
// it says.
type kept struct {
	all    map[string]any
	first  map[string]any // its container
	labels map[string]any
	now    Running
	busy   bool
	failed string // why it did not come up
}

func (g *GCP) keptAt(ctx context.Context, access family.Access, p Placed) (kept, error) {
	k := kept{}
	if _, err := g.get(ctx, access.Token, g.placed(p), &k.all); err != nil {
		return k, err
	}
	k.labels, _ = k.all["labels"].(map[string]any)
	plain := map[string]string{}
	for name, v := range k.labels {
		plain[name], _ = v.(string)
	}
	if !cloud.Managed(plain) {
		return k, madeOutside("the program " + p.Name)
	}
	template, _ := k.all["template"].(map[string]any)
	// The name of the revision that runs is not the name of the next one.
	delete(template, "revision")
	if p.Job && template != nil {
		template, _ = template["template"].(map[string]any)
	}
	containers, _ := template["containers"].([]any)
	if len(containers) != 1 {
		return k, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say the one container " + p.Name + " runs"}
	}
	k.first, _ = containers[0].(map[string]any)
	k.now.Image, _ = k.first["image"].(string)
	k.now.Version = plain[cloud.LabelVersion]
	k.busy, _ = k.all["reconciling"].(bool)
	scaling, _ := k.all["scaling"].(map[string]any)
	most, _ := scaling["maxInstanceCount"].(float64)
	k.now.Most = int(most)
	said, _ := k.all["terminalCondition"].(map[string]any)
	switch said["state"] {
	case "CONDITION_SUCCEEDED":
		k.now.Fine = !k.busy
	case "CONDITION_FAILED":
		if k.failed, _ = said["message"].(string); k.failed == "" {
			k.failed = "the vendor did not say why"
		}
	}
	return k, nil
}

// Runs reads what a program runs.
func (g *GCP) Runs(ctx context.Context, access family.Access, p Placed) (Running, error) {
	k, err := g.keptAt(ctx, access, p)
	return k.now, err
}

// EnsureVersion puts a version to run in a program, and changes nothing
// else in it. again: one that did not come up before is sent once more.
// Not ready with no error: ask again later.
func (g *GCP) EnsureVersion(ctx context.Context, access family.Access, p Placed, want Running, again bool) (ready bool, err error) {
	k, err := g.keptAt(ctx, access, p)
	switch {
	case err != nil:
		return false, err
	case k.busy:
		return false, nil
	}
	address := g.placed(p)
	if k.now.Image == want.Image && k.now.Version == want.Version {
		switch {
		case k.now.Fine:
			return true, nil
		case k.failed == "":
			return false, nil
		case !again:
			return false, &family.Error{Kind: family.Refused, Detail: p.Name + " did not come up with the version: " + k.failed}
		}
		if !p.Job {
			// The same version once more is no change to the vendor.
			address += "?forceNewRevision=true"
		}
	}
	k.first["image"] = want.Image
	if want.Version == "" {
		delete(k.labels, cloud.LabelVersion)
	} else {
		k.labels[cloud.LabelVersion] = want.Version
	}
	for _, own := range vendorsOwn {
		delete(k.all, own)
	}
	_, err = g.call(ctx, access.Token, http.MethodPatch, address, k.all, nil)
	return false, waiting(err)
}

// NotReadYet tells whether the vendor could not read the image: right
// after the permission is given, it may not know it yet.
func NotReadYet(err error) bool {
	if err == nil {
		return false
	}
	said := strings.ToLower(err.Error())
	return strings.Contains(said, "permission") && strings.Contains(said, "image")
}
