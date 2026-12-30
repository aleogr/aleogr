package gcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the vendor's zone is known wherever the console runs

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	hostBigQuery = "bigquery.googleapis.com"

	// A reading of costs that would count more than this is refused by the
	// vendor instead of being charged. The vendor counts at least 10 MB a
	// query and gives 1 TiB a month for free (docs/facts.md): at this
	// ceiling, ten thousand readings a month still cost nothing.
	maxBytesBilled = 100 << 20

	// How long the vendor is given to answer a reading of costs.
	costsWait = 20 * time.Second
)

// A table of the billing export: project, dataset and table. The table's
// name carries the billing account, so it only comes from the settings.
var exportTable = regexp.MustCompile(`^([a-z][a-z0-9-]{4,28}[a-z0-9])\.([A-Za-z0-9_]{1,1000})\.([A-Za-z0-9_]{1,1000})$`)

// The one question asked of the export. Everything that varies goes as a
// parameter; the table is checked against exportTable before it is written
// in. Amounts come as whole millionths and the time as text, so that
// nothing is lost in the way. One more line, with no currency, says up to
// when the export goes in any period: the vendor fills it in late, and a
// past month may still be only partly there.
const costsQuery = "SELECT project.id AS box, currency," +
	" CAST(ROUND(SUM(cost) * 1000000) AS INT64) AS gross," +
	" CAST(ROUND(SUM(IFNULL((SELECT SUM(c.amount) FROM UNNEST(credits) c), 0)) * 1000000) AS INT64) AS credits," +
	" FORMAT_TIMESTAMP('%%Y-%%m-%%dT%%H:%%M:%%SZ', MAX(usage_end_time)) AS counted" +
	" FROM `%[1]s` WHERE usage_start_time >= @from AND usage_start_time < @to" +
	" GROUP BY box, currency" +
	" UNION ALL SELECT NULL, '', 0, 0," +
	" FORMAT_TIMESTAMP('%%Y-%%m-%%dT%%H:%%M:%%SZ', MAX(usage_end_time))" +
	" FROM `%[1]s`"

// The vendor's own report of costs counts a day, and so a month, from
// midnight to midnight in this zone (docs/facts.md).
var costsZone = func() *time.Location {
	zone, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(err)
	}
	return zone
}()

// CostsZone is the zone in which the vendor's report of costs turns the
// month. The console counts a month the same way, so that the two agree.
func (g *GCP) CostsZone() *time.Location { return costsZone }

// CanReadCosts tells whether the operator turned the billing export on and
// told the console where it is. Without it there is no cost to read.
func (g *GCP) CanReadCosts() bool {
	return g != nil && exportTable.MatchString(g.cfg.BillingTable)
}

// Costs reads what each box spent from from to to (not included), by the
// time of the usage. It asks one question of the billing export and
// changes nothing there.
func (g *GCP) Costs(ctx context.Context, access family.Access, from, to time.Time) (cloud.Costs, error) {
	costs := cloud.Costs{From: from.UTC(), To: to.UTC(), Items: []cloud.Cost{}, ReadAt: g.cfg.Now().UTC()}
	m := exportTable.FindStringSubmatch(g.cfg.BillingTable)
	if m == nil {
		return costs, &family.Error{Kind: family.NotFound, Detail: "the billing export is not turned on, or the console was not told where it is"}
	}
	if !from.Before(to) {
		return costs, &family.Error{Kind: family.Unavailable, Detail: "the period asked for ends before it starts"}
	}
	stamp := func(name string, t time.Time) map[string]any {
		return map[string]any{"name": name, "parameterType": map[string]any{"type": "TIMESTAMP"},
			"parameterValue": map[string]any{"value": t.UTC().Format("2006-01-02 15:04:05+00:00")}}
	}
	asked, err := json.Marshal(map[string]any{
		"query":              fmt.Sprintf(costsQuery, g.cfg.BillingTable),
		"useLegacySql":       false,
		"parameterMode":      "NAMED",
		"queryParameters":    []any{stamp("from", from), stamp("to", to)},
		"maximumBytesBilled": strconv.Itoa(maxBytesBilled),
		"timeoutMs":          costsWait.Milliseconds(),
		"maxResults":         1000,
	})
	if err != nil {
		return costs, err
	}
	var answer struct {
		Complete bool   `json:"jobComplete"`
		Page     string `json:"pageToken"`
		Rows     []struct {
			F []struct {
				V *string `json:"v"`
			} `json:"f"`
		} `json:"rows"`
	}
	address := g.at(hostBigQuery) + "/bigquery/v2/projects/" + url.PathEscape(m[1]) + "/queries"
	if err := g.ask(ctx, access.Token, address, asked, &answer); err != nil {
		return costs, err
	}
	switch {
	case !answer.Complete:
		return costs, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not finish reading the costs in time"}
	case answer.Page != "":
		return costs, &family.Error{Kind: family.Unavailable, Detail: "the vendor has more lines of cost than the console reads at once"}
	}
	for _, row := range answer.Rows {
		if len(row.F) != 5 {
			return costs, &family.Error{Kind: family.Unavailable, Detail: "a line of cost could not be read"}
		}
		text := func(i int) string {
			if row.F[i].V == nil {
				return ""
			}
			return *row.F[i].V
		}
		if text(1) == "" {
			// The line of the whole export; empty when it holds nothing.
			if text(4) != "" {
				last, err := time.Parse(time.RFC3339, text(4))
				if err != nil {
					return costs, &family.Error{Kind: family.Unavailable, Detail: "a line of cost could not be read"}
				}
				costs.LastCounted = last
			}
			continue
		}
		gross, err1 := strconv.ParseInt(text(2), 10, 64)
		credits, err2 := strconv.ParseInt(text(3), 10, 64)
		counted, err3 := time.Parse(time.RFC3339, text(4))
		if err1 != nil || err2 != nil || err3 != nil {
			return costs, &family.Error{Kind: family.Unavailable, Detail: "a line of cost could not be read"}
		}
		costs.Items = append(costs.Items, cloud.Cost{Box: text(0), Currency: text(1), Gross: gross, Credits: credits, Net: gross + credits})
		if counted.After(costs.CountedUntil) {
			costs.CountedUntil = counted
		}
	}
	sort.Slice(costs.Items, func(a, b int) bool {
		if costs.Items[a].Box != costs.Items[b].Box {
			return costs.Items[a].Box < costs.Items[b].Box
		}
		return costs.Items[a].Currency < costs.Items[b].Currency
	})
	return costs, nil
}

// ask sends the one question the console asks of the billing export. The
// vendor takes questions by POST; this one only reads. It is the only call
// of this package that is not a GET.
func (g *GCP) ask(ctx context.Context, token, address string, body []byte, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := *g.cfg.HTTP
	if client.Timeout < costsWait+10*time.Second {
		client.Timeout = costsWait + 10*time.Second
	}
	res, err := client.Do(req)
	if err != nil {
		return unavailable(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return unavailable(err)
	}
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(answer, v); err != nil {
			return &family.Error{Kind: family.Unavailable, Detail: "the answer could not be read: " + err.Error()}
		}
		return nil
	}
	var said struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer, &said)
	reason := ""
	if len(said.Error.Errors) > 0 {
		reason = said.Error.Errors[0].Reason
	}
	// The vendor's message names the table, and the table names the
	// billing account: it is never passed on.
	detail := fmt.Sprintf("the vendor answered %d", res.StatusCode)
	if reason != "" {
		detail += " (" + reason + ")"
	}
	kind := family.Unavailable
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		kind = family.Expired
	case res.StatusCode == http.StatusTooManyRequests || strings.Contains(reason, "rateLimitExceeded"):
		kind = family.TooManyCalls
	case res.StatusCode == http.StatusForbidden:
		kind, detail = family.Refused, detail+": the account may not read the billing export"
	case res.StatusCode == http.StatusNotFound:
		kind, detail = family.NotFound, detail+": the billing export has no table yet; the vendor takes some hours to make it"
	case reason == "bytesBilledLimitExceeded":
		detail += ": the reading would count more than the ceiling the console sets, so it was not made"
	}
	return &family.Error{Kind: kind, Detail: detail}
}
