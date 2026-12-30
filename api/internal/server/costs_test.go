package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
)

const billing = "/bigquery.googleapis.com/bigquery/v2/projects/" + gcptest.BillingProject + "/queries"

func (h *hosted) readCosts(query string) costsAnswer {
	h.t.Helper()
	code, body, _ := h.call("GET", CostsPath+query)
	var got costsAnswer
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		h.t.Fatalf("costs: %d %s", code, body)
	}
	return got
}

// spend puts usage in January 2026 (the month of the test clock) and in
// December 2025. A month turns when the vendor's own report says it does:
// at midnight in the vendor's zone, eight hours after UTC in winter.
func (h *hosted) spend() {
	jan := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	h.cloud.Usage = []gcptest.Usage{
		{Box: uatBox, Currency: "BRL", Cost: 2_000_000, Credit: -500_000, Start: jan.Add(time.Hour)},
		{Box: "aleogr-dev-loja-b7c1", Currency: "BRL", Cost: 300_000, Start: jan.Add(2 * time.Hour)},
		{Box: "aleogr-shared-k7m2", Currency: "BRL", Cost: 4_000_000, Start: jan.Add(3 * time.Hour)},
		{Box: "aleogr-lost-x1y2", Currency: "BRL", Cost: 10_000, Start: jan.Add(time.Hour)},
		{Box: "by-hand", Currency: "BRL", Cost: 20_000, Start: jan.Add(time.Hour)},
		{Box: "gone-box", Currency: "BRL", Cost: 30_000, Start: jan.Add(time.Hour)},
		{Box: "", Currency: "BRL", Cost: 40_000, Start: jan.Add(time.Hour)},
		{Box: uatBox, Currency: "USD", Cost: 7_000, Start: jan.Add(time.Hour)},
		{Box: uatBox, Currency: "BRL", Cost: 99_000_000, Start: jan.Add(-48 * time.Hour)},
	}
}

func TestCostsAreGroupedAsTheCloudIs(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	h.landscape()
	h.spend()
	got := h.readCosts("")

	if !got.Able || got.Delay == "" || got.CountedUntil == nil || got.From == nil || got.To == nil {
		t.Fatalf("got %+v", got)
	}
	if got.From.Format("2006-01-02") != "2026-01-01" || got.To.Format("2006-01-02") != "2026-02-01" {
		t.Errorf("period: %v to %v", got.From, got.To)
	}
	if len(got.Projects) != 1 || got.Projects[0].Name != "loja" || len(got.Projects[0].Environments) != 2 {
		t.Fatalf("projects: %+v", got.Projects)
	}
	loja := got.Projects[0]
	dev, uat := loja.Environments[0], loja.Environments[1]
	if dev.Name != "dev" || len(dev.Costs) != 1 || dev.Costs[0].Net != 300_000 {
		t.Errorf("dev: %+v", dev)
	}
	if uat.Name != "uat" || uat.Box != uatBox || len(uat.Costs) != 2 ||
		uat.Costs[0] != (money{"BRL", 2_000_000, -500_000, 1_500_000}) || uat.Costs[1] != (money{"USD", 7_000, 0, 7_000}) {
		t.Errorf("uat: %+v", uat)
	}
	if len(loja.Total) != 2 || loja.Total[0] != (money{"BRL", 2_300_000, -500_000, 1_800_000}) {
		t.Errorf("total of the project: %+v", loja.Total)
	}
	// The platform is a cost of its own, in no project.
	if len(got.Platform) != 1 || got.Platform[0].Box != "aleogr-shared-k7m2" || got.Platform[0].Costs[0].Net != 4_000_000 {
		t.Errorf("platform: %+v", got.Platform)
	}
	if len(got.Mislabelled) != 1 || got.Mislabelled[0].Costs[0].Net != 10_000 {
		t.Errorf("mislabelled: %+v", got.Mislabelled)
	}
	if len(got.NotManaged) != 1 || got.NotManaged[0].Box != "by-hand" || got.NotManaged[0].Costs[0].Net != 20_000 {
		t.Errorf("not managed: %+v", got.NotManaged)
	}
	if len(got.Other) != 2 || got.Other[0].Box != "" || got.Other[0].Costs[0].Net != 40_000 || got.Other[1].Box != "gone-box" {
		t.Errorf("other: %+v", got.Other)
	}

	// The total is the sum of every line shown, each currency apart.
	sum := map[string]int64{}
	add := func(lines []boxCost) {
		for _, l := range lines {
			for _, m := range l.Costs {
				sum[m.Currency] += m.Net
			}
		}
	}
	for _, e := range loja.Environments {
		add([]boxCost{e.boxCost})
	}
	add(got.Platform)
	add(got.Mislabelled)
	add(got.NotManaged)
	add(got.Other)
	if len(got.Total) != 2 || got.Total[0].Net != sum["BRL"] || got.Total[1].Net != sum["USD"] || sum["BRL"] != 5_900_000 {
		t.Errorf("total %+v, sum of the lines %v", got.Total, sum)
	}
}

func TestCostsOfAnotherMonth(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	h.landscape()
	h.spend()
	got := h.readCosts("?month=2025-12")
	if len(got.Total) != 1 || got.Total[0].Net != 99_000_000 || got.From.Format("2006-01") != "2025-12" {
		t.Fatalf("got %+v", got)
	}
	// An environment that spent nothing still shows, with no amount.
	if envs := got.Projects[0].Environments; len(envs) != 2 || len(envs[0].Costs) != 0 {
		t.Errorf("environments: %+v", envs)
	}
	// A box made outside that spent nothing is not listed.
	if len(got.NotManaged) != 0 {
		t.Errorf("not managed: %+v", got.NotManaged)
	}
	for _, bad := range []string{"2026-02", "2026", "jan", "2026-13"} {
		h.wantError(CostsPath+"?month="+bad, http.StatusBadRequest, "bad month")
	}
}

// A month with nothing counted still answers every list and the total,
// empty: the screen tells "nothing spent" from "could not read".
func TestAMonthWithNothingCountedAnswersEmptyLists(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	h.spend()
	code, body, _ := h.call("GET", CostsPath+"?month=2025-10")
	if code != 200 {
		t.Fatalf("costs: %d %s", code, body)
	}
	for _, list := range []string{"projects", "platform", "mislabelled", "notManaged", "other", "total"} {
		if !strings.Contains(body, `"`+list+`":[]`) {
			t.Errorf("%s is missing from %s", list, body)
		}
	}
	if strings.Contains(body, "countedUntil") {
		t.Errorf("a time counted until, with nothing counted: %s", body)
	}
	// The export itself goes further: the screen can say the month is whole.
	if !strings.Contains(body, `"lastCounted":"2026-01-01T12:00:00Z"`) {
		t.Errorf("up to when the export goes is missing from %s", body)
	}
}

// The vendor's own report turns the month at midnight in its own zone.
// The console counts the same way, so that the two show the same amounts:
// usage in the first hours of January by UTC is still December there.
func TestAMonthTurnsWhenTheVendorsReportSaysItDoes(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	h.landscape()
	h.cloud.Usage = []gcptest.Usage{
		{Box: uatBox, Currency: "BRL", Cost: 1_000_000, Start: time.Date(2026, 1, 1, 7, 0, 0, 0, time.UTC)},
		{Box: uatBox, Currency: "BRL", Cost: 20_000_000, Start: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)},
	}
	january, december := h.readCosts(""), h.readCosts("?month=2025-12")
	if january.Zone != "America/Los_Angeles" || !january.From.Equal(time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("january: zone %q from %v", january.Zone, january.From)
	}
	if len(january.Total) != 1 || january.Total[0].Net != 20_000_000 {
		t.Errorf("january: %+v", january.Total)
	}
	if len(december.Total) != 1 || december.Total[0].Net != 1_000_000 {
		t.Errorf("december: %+v", december.Total)
	}
	// A month with daylight saving at its start is an hour shorter in UTC.
	july := h.readCosts("?month=2025-07")
	if !july.From.Equal(time.Date(2025, 7, 1, 7, 0, 0, 0, time.UTC)) || !july.To.Equal(time.Date(2025, 8, 1, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("july: %v to %v", july.From, july.To)
	}
}

func TestCostsNeedTheConnection(t *testing.T) {
	h := newHosted(t)
	h.wantError(CostsPath, http.StatusConflict, "not connected")
	if len(h.cloud.Calls) != 0 {
		t.Fatalf("the vendor was called: %v", h.cloud.Calls)
	}
}

func TestWithoutTheExportCostsSayWhy(t *testing.T) {
	h := newHostedWith(t, "")
	h.connectCloud()
	h.landscape()
	before := len(h.cloud.Calls)
	got := h.readCosts("")
	if got.Able || got.Why == "" || got.Total != nil || got.Projects != nil {
		t.Fatalf("got %+v", got)
	}
	if h.cloud.Calls[billing] != 0 || len(h.cloud.Calls) != before {
		t.Errorf("the vendor was called: %v", h.cloud.Calls)
	}
}

func TestCostsThatCannotBeReadSayWhyWithoutNamingTheTable(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	h.landscape()
	h.cloud.NoTable = true
	code, body, _ := h.call("GET", CostsPath)
	if code != http.StatusNotFound || !strings.Contains(body, "no table yet") {
		t.Fatalf("got %d %s", code, body)
	}
	h.cloud.NoTable, h.cloud.CostsRefuse = false, "accessDenied"
	code, body2, _ := h.call("GET", CostsPath)
	if code != http.StatusForbidden {
		t.Fatalf("got %d %s", code, body2)
	}
	for _, secret := range []string{gcptest.BillingTable, "000000_AAAAAA_111111"} {
		if strings.Contains(body+body2, secret) {
			t.Errorf("the answer names %s", secret)
		}
	}
}
