package github_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository/github"
	"github.com/aleogr/aleogr/api/internal/repository/github/githubtest"
)

func client(v *githubtest.Vendor) *github.GitHub {
	return github.New(github.Config{ClientID: githubtest.ClientID, ClientSecret: githubtest.ClientSecret,
		RedirectURL: "https://console.example/api/connections/github/callback",
		WebURL:      v.Srv.URL, APIURL: v.Srv.URL})
}

var ctx = context.Background()

func TestTheOperatorIsSentToTheVendorToAuthorize(t *testing.T) {
	g := client(githubtest.New(t))
	u, err := url.Parse(g.AuthorizeURL("the-state", "the-challenge"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	want := map[string]string{"client_id": githubtest.ClientID, "state": "the-state", "code_challenge": "the-challenge",
		"code_challenge_method": "S256", "redirect_uri": "https://console.example/api/connections/github/callback"}
	for k, w := range want {
		if q.Get(k) != w {
			t.Errorf("%s = %q, want %q", k, q.Get(k), w)
		}
	}
	if u.Path != "/login/oauth/authorize" || q.Has("client_secret") || q.Has("scope") {
		t.Errorf("unexpected address %s", u)
	}
}

func TestTheCodeIsExchangedForABorrowedAccess(t *testing.T) {
	v := githubtest.New(t)
	v.Codes["the-code"] = githubtest.Challenge("the-verifier")
	before := time.Now()
	got, err := client(v).Exchange(ctx, "the-code", "the-verifier")
	if err != nil {
		t.Fatal(err)
	}
	if !v.Tokens[got.Token] || !v.Renewals[got.Renewal] {
		t.Fatalf("got %+v", got)
	}
	if d := got.TokenEnds.Sub(before); d < 8*time.Hour-time.Minute || d > 8*time.Hour+time.Minute {
		t.Errorf("the access ends in %v, want 8 hours", d)
	}
	if got.RenewalEnds.Before(before.Add(180 * 24 * time.Hour)) {
		t.Errorf("the renewal ends at %v", got.RenewalEnds)
	}
	if v.LastToken.Get("redirect_uri") == "" {
		t.Error("the return address was not sent")
	}
}

func TestACodeThatIsNotGoodIsRefused(t *testing.T) {
	v := githubtest.New(t)
	v.Codes["the-code"] = githubtest.Challenge("the-verifier")
	for _, c := range [][2]string{{"another-code", "the-verifier"}, {"the-code", "another-verifier"}} {
		if _, err := client(v).Exchange(ctx, c[0], c[1]); family.KindOf(err) != family.Refused {
			t.Errorf("%v: got %v", c, err)
		}
	}
}

func TestTheAccessIsRenewedOnceWithEachRenewal(t *testing.T) {
	v := githubtest.New(t)
	v.Codes["c"] = githubtest.Challenge("v")
	g := client(v)
	first, _ := g.Exchange(ctx, "c", "v")
	second, err := g.Renew(ctx, first.Renewal)
	if err != nil || second.Token == first.Token || !v.Tokens[second.Token] || second.Renewal == first.Renewal {
		t.Fatalf("got %+v, %v", second, err)
	}
	if _, err := g.Renew(ctx, first.Renewal); family.KindOf(err) != family.Expired {
		t.Fatalf("a used renewal: got %v, want expired", err)
	}
}

func TestDisconnectingTakesTheAccessBackAtTheVendor(t *testing.T) {
	v := githubtest.New(t)
	tok := v.Lend()
	if err := client(v).Revoke(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if v.Tokens[tok] {
		t.Fatal("the token still works")
	}
}

func TestTheAccountIsTheVendorsName(t *testing.T) {
	v := githubtest.New(t)
	if got, err := client(v).Account(ctx, v.Lend()); err != nil || got != "operator" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestReachTellsWhatTheVendorSays(t *testing.T) {
	v := githubtest.New(t)
	v.Installs = []githubtest.Install{{ID: 1, Account: "operator", Selection: "selected"}, {ID: 2, Account: "example-org", Selection: "all"}}
	got, err := client(v).Reach(ctx, family.Access{Token: v.Lend()})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got.Accounts) != "[operator example-org]" || fmt.Sprint(got.Can) != "[contents: read metadata: read]" {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(got.Manage, "the-console-app") || got.Sees == "" {
		t.Fatalf("got %+v", got)
	}
}

func TestReachWithoutAnyInstallationSaysNothingIsSeen(t *testing.T) {
	v := githubtest.New(t)
	got, err := client(v).Reach(ctx, family.Access{Token: v.Lend()})
	if err != nil || len(got.Accounts) != 0 || !strings.Contains(got.Sees, "not installed") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestRepositoriesOfEveryInstallationAndPageAreListed(t *testing.T) {
	v := githubtest.New(t)
	var many []string
	for i := 0; i < 205; i++ {
		many = append(many, fmt.Sprintf("example-org/repo%03d", i))
	}
	v.Installs = []githubtest.Install{{ID: 1, Account: "operator", Repos: []string{"operator/loja", "operator/notes"}},
		{ID: 2, Account: "example-org", Repos: many}}
	v.Files["operator/loja"] = `{"version": 1}`
	got, err := client(v).Repositories(ctx, v.Lend())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 207 {
		t.Fatalf("got %d repositories, want 207", len(got))
	}
	loja, notes := got[0], got[1]
	if loja.Name != "loja" || loja.Owner != "operator" || loja.Visibility != "private" ||
		loja.Link != "https://github.example/operator/loja" || loja.ID == "" ||
		!loja.LastChange.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) || loja.ReadAt.IsZero() {
		t.Errorf("got %+v", loja)
	}
	if !loja.Managed || notes.Managed {
		t.Errorf("managed: loja %v, notes %v; only loja has a project file", loja.Managed, notes.Managed)
	}
	var other map[string]any
	if json.Unmarshal(loja.Properties, &other) != nil || other["default_branch"] != "main" || other["archived"] != false {
		t.Errorf("every other property should come as the vendor sent it, got %s", loja.Properties)
	}
}

func TestTheProjectFileComesWithThePointInHistory(t *testing.T) {
	v := githubtest.New(t)
	v.Installs = []githubtest.Install{{ID: 1, Account: "operator", Repos: []string{"operator/loja", "operator/notes", "operator/new"}}}
	v.Files["operator/loja"] = `{"version": 1, "name": "loja"}`
	v.Empty["operator/new"] = true
	g, tok := client(v), v.Lend()

	got, err := g.ProjectFile(ctx, tok, "operator", "loja")
	if err != nil || got == nil {
		t.Fatalf("got %v, %v", got, err)
	}
	if string(got.Content) != `{"version": 1, "name": "loja"}` || got.Commit != "c0ffee" || got.Link == "" || got.ReadAt.IsZero() {
		t.Errorf("got %+v", got)
	}
	for _, name := range []string{"notes", "new"} {
		if got, err := g.ProjectFile(ctx, tok, "operator", name); err != nil || got != nil {
			t.Errorf("%s has no file: got %v, %v", name, got, err)
		}
	}
	if _, err := g.ProjectFile(ctx, tok, "operator", "elsewhere"); family.KindOf(err) != family.NotFound {
		t.Errorf("a repository that is not seen: got %v", err)
	}
	if _, err := g.ProjectFile(ctx, tok, "operator/loja/contents", "x"); family.KindOf(err) != family.NotFound {
		t.Errorf("a name that is an address: got %v", err)
	}
}

func TestTheVendorsRefusalsComeInCommonWords(t *testing.T) {
	status := func(code int, header, value, body string) func(http.ResponseWriter, *http.Request) bool {
		return func(w http.ResponseWriter, _ *http.Request) bool {
			if header != "" {
				w.Header().Set(header, value)
			}
			w.WriteHeader(code)
			w.Write([]byte(body))
			return true
		}
	}
	cases := []struct {
		name string
		fail func(http.ResponseWriter, *http.Request) bool
		want family.Kind
	}{
		{"a token that ended", status(401, "", "", `{"message":"Bad credentials"}`), family.Expired},
		{"not allowed", status(403, "", "", `{"message":"Resource not accessible by integration"}`), family.Refused},
		{"the hourly limit", status(403, "X-RateLimit-Remaining", "0", `{"message":"API rate limit exceeded"}`), family.TooManyCalls},
		{"asked to wait", status(403, "Retry-After", "60", `{"message":"You have exceeded a secondary rate limit"}`), family.TooManyCalls},
		{"too many", status(429, "", "", `{}`), family.TooManyCalls},
		{"the vendor is down", status(503, "", "", `oops`), family.Unavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := githubtest.New(t)
			v.Fail = c.fail
			if _, err := client(v).Repositories(ctx, v.Lend()); family.KindOf(err) != c.want {
				t.Fatalf("got %v, want %s", err, c.want)
			}
		})
	}
	t.Run("the vendor does not answer", func(t *testing.T) {
		v := githubtest.New(t)
		g, tok := client(v), v.Lend()
		v.Srv.Close()
		if _, err := g.Account(ctx, tok); family.KindOf(err) != family.Unavailable {
			t.Fatalf("got %v", err)
		}
	})
}

func TestAnErrorNeverCarriesTheToken(t *testing.T) {
	v := githubtest.New(t)
	_, err := client(v).Account(ctx, "ghu_secret-token")
	if err == nil || strings.Contains(err.Error(), "ghu_secret-token") {
		t.Fatalf("got %v", err)
	}
}

func TestWithoutItsSettingsTheConnectionIsNotConfigured(t *testing.T) {
	if github.New(github.Config{}).Configured() || !client(githubtest.New(t)).Configured() {
		t.Fatal("configured should need the identifier, the secret and the return address")
	}
}
