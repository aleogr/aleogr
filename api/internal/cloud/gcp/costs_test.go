package gcp_test

import (
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const billing = "/bigquery.googleapis.com/bigquery/v2/projects/" + gcptest.BillingProject + "/queries"

var (
	march = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	april = time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
)

func spend(v *gcptest.Vendor) {
	v.Usage = []gcptest.Usage{
		{Box: "aleogr-uat-loja-a4d2", Currency: "BRL", Cost: 1_500_000, Credit: -500_000, Start: march.Add(10 * time.Hour)},
		{Box: "aleogr-uat-loja-a4d2", Currency: "BRL", Cost: 250_000, Start: march.Add(40 * time.Hour)},
		{Box: "aleogr-dev-loja-b7c1", Currency: "BRL", Cost: 100_000, Credit: -100_000, Start: march.Add(5 * time.Hour)},
		{Box: "", Currency: "BRL", Cost: 70_000, Start: march.Add(2 * time.Hour)},
		{Box: "aleogr-uat-loja-a4d2", Currency: "USD", Cost: 30_000, Start: march.Add(3 * time.Hour)},
		// Outside the period: the last hour of February and the first of April.
		{Box: "aleogr-uat-loja-a4d2", Currency: "BRL", Cost: 9_000_000, Start: march.Add(-time.Hour)},
		{Box: "aleogr-uat-loja-a4d2", Currency: "BRL", Cost: 8_000_000, Start: april},
	}
}

func TestCostsOfAPeriodComeByBoxAndCurrency(t *testing.T) {
	v := gcptest.New(t)
	spend(v)
	got, err := client(v).Costs(ctx, lent(v), march, april)
	if err != nil {
		t.Fatal(err)
	}
	want := []cloud.Cost{
		{Box: "", Currency: "BRL", Gross: 70_000, Net: 70_000},
		{Box: "aleogr-dev-loja-b7c1", Currency: "BRL", Gross: 100_000, Credits: -100_000, Net: 0},
		{Box: "aleogr-uat-loja-a4d2", Currency: "BRL", Gross: 1_750_000, Credits: -500_000, Net: 1_250_000},
		{Box: "aleogr-uat-loja-a4d2", Currency: "USD", Gross: 30_000, Net: 30_000},
	}
	if len(got.Items) != len(want) {
		t.Fatalf("got %+v", got.Items)
	}
	for i, w := range want {
		if got.Items[i] != w {
			t.Errorf("item %d: got %+v, want %+v", i, got.Items[i], w)
		}
	}
	if !got.From.Equal(march) || !got.To.Equal(april) {
		t.Errorf("period: %v to %v", got.From, got.To)
	}
	if until := march.Add(41 * time.Hour); !got.CountedUntil.Equal(until) {
		t.Errorf("counted until %v, want %v", got.CountedUntil, until)
	}
	// The export goes further than the period: up to the first hour of April.
	if last := april.Add(time.Hour); !got.LastCounted.Equal(last) {
		t.Errorf("last counted %v, want %v", got.LastCounted, last)
	}
	if got.ReadAt.IsZero() {
		t.Error("the answer does not say when it was read")
	}
	// The fake does not run SQL: the bounds of the period are pinned here,
	// and the rest of the question is only proved on the real export.
	sql, _ := v.Questions[0]["query"].(string)
	for _, part := range []string{"usage_start_time >= @from", "usage_start_time < @to", "GROUP BY box, currency", "UNION ALL", "MAX(usage_end_time)) FROM `"} {
		if !strings.Contains(sql, part) {
			t.Errorf("the question lacks %q: %s", part, sql)
		}
	}
	// One question, and nothing else asked of the vendor.
	if len(v.Calls) != 1 || v.Calls[billing] != 1 {
		t.Errorf("calls: %v", v.Calls)
	}
}

func TestAMonthWithNothingSpentIsEmptyNotAnError(t *testing.T) {
	v := gcptest.New(t)
	got, err := client(v).Costs(ctx, lent(v), march, april)
	if err != nil || len(got.Items) != 0 || !got.CountedUntil.IsZero() || !got.LastCounted.IsZero() {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCostsSayWhatWentWrongWithoutNamingTheTable(t *testing.T) {
	cases := []struct {
		name string
		set  func(*gcptest.Vendor)
		want family.Kind
		says string
	}{
		{"no table yet", func(v *gcptest.Vendor) { v.NoTable = true }, family.NotFound, "no table yet"},
		{"may not read", func(v *gcptest.Vendor) { v.CostsRefuse = "accessDenied" }, family.Refused, "may not read"},
		{"over the ceiling", func(v *gcptest.Vendor) { v.CostsRefuse = "bytesBilledLimitExceeded" }, family.Unavailable, "more than"},
		{"too many", func(v *gcptest.Vendor) { v.CostsRefuse = "rateLimitExceeded" }, family.TooManyCalls, ""},
		{"not finished", func(v *gcptest.Vendor) { v.CostsSlow = true }, family.Unavailable, ""},
		{"vendor down", func(v *gcptest.Vendor) { v.Fail = 503 }, family.Unavailable, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := gcptest.New(t)
			spend(v)
			c.set(v)
			_, err := client(v).Costs(ctx, lent(v), march, april)
			if family.KindOf(err) != c.want {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Errorf("%q does not say %q", err, c.says)
			}
			for _, secret := range []string{gcptest.BillingTable, gcptest.BillingProject, "000000_AAAAAA_111111"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error names %s: %v", secret, err)
				}
			}
		})
	}
}

func TestCostsWithAnAccessThatEndedSayExpired(t *testing.T) {
	v := gcptest.New(t)
	_, err := client(v).Costs(ctx, family.Access{Token: "ended"}, march, april)
	if family.KindOf(err) != family.Expired {
		t.Fatalf("got %v", err)
	}
}

func TestWithoutATableCostsAreNotAsked(t *testing.T) {
	for _, table := range []string{"", "only-a-name", "a.b", "proj-ab12.data`set.table", "example-console-ab12.d.t; DROP"} {
		v := gcptest.New(t)
		g := gcp.New(gcp.Config{ClientID: gcptest.ClientID, ClientSecret: gcptest.ClientSecret, BaseURL: v.Srv.URL, BillingTable: table})
		if g.CanReadCosts() {
			t.Errorf("%q was taken as a table", table)
		}
		if _, err := g.Costs(ctx, lent(v), march, april); err == nil {
			t.Errorf("%q: costs were read", table)
		}
		if len(v.Calls) != 0 {
			t.Errorf("%q: the vendor was called: %v", table, v.Calls)
		}
	}
	if !client(gcptest.New(t)).CanReadCosts() {
		t.Error("a good table was not taken")
	}
}

func TestAPeriodTurnedAroundIsNotAsked(t *testing.T) {
	v := gcptest.New(t)
	if _, err := client(v).Costs(ctx, lent(v), april, march); err == nil || len(v.Calls) != 0 {
		t.Fatalf("got %v, calls %v", err, v.Calls)
	}
}
