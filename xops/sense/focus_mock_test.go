package sense

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/PopGreenTh/OpenXOps/aws/ce"
)

// The mock FOCUS files are generated from the aws-cost mock (aws/ce), so that every amount equals
// the one aws-cost --mock gives (release criterion 4). They are committed, and TestMockFocusFiles
// fails when they drift from what this generator writes. To rewrite them after the mock changes:
//
//	OPENXOPS_UPDATE_FOCUS=1 go test -tags=no_duckdb_arrow ./xops/sense -run TestMockFocusFiles

// mockFocusDir holds one CSV per month.
const mockFocusDir = "testdata/focus"

// mockFocusMonths are the 25 months of the mock: the 24 complete months before 2026-10 and
// 2026-10 itself, the month the tests treat as open.
func mockFocusMonths() []string {
	var out []string
	y, m := 2024, 10
	for i := 0; i < 25; i++ {
		out = append(out, fmt.Sprintf("%04d-%02d", y, m))
		if m++; m > 12 {
			y, m = y+1, 1
		}
	}
	return out
}

func nextMonth(period string) string {
	var y, m int
	fmt.Sscanf(period, "%d-%d", &y, &m)
	if m++; m > 12 {
		y, m = y+1, 1
	}
	return fmt.Sprintf("%04d-%02d", y, m)
}

// mockCost is one (account, service, App tag) amount of the aws-cost mock, in cents.
type mockCell struct {
	account, service, app string
	cents                 int64
}

type mockShare struct {
	account, project string
	cents            int64
}

// mockSeries returns the aws-cost mock's `cost` amounts (by account, service and App tag) and
// `project_tag_cost` amounts (by account and Project tag) for one month and metric, in cents.
func mockSeries(t testing.TB, period, metric string) ([]mockCell, []mockShare) {
	t.Helper()
	api := ce.NewMock()
	in := ce.GetCostAndUsageInput{
		Start: period + "-01", End: nextMonth(period) + "-01", Granularity: "MONTHLY", Metric: metric,
		GroupBy: []ce.GroupBy{{Type: "TAG", Key: "App"}},
	}
	out, err := api.GetCostAndUsage(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	var cells []mockCell
	for _, r := range out.Results[0].Rows {
		cells = append(cells, mockCell{r.LinkedAccount, r.Service, r.TagValue, int64(math.Round(r.Amount * 100))})
	}
	in.GroupBy = []ce.GroupBy{{Type: "TAG", Key: "Project"}}
	out, err = api.GetCostAndUsage(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	var shares []mockShare
	for _, r := range out.Results[0].Rows {
		shares = append(shares, mockShare{r.LinkedAccount, r.TagValue, int64(math.Round(r.Amount * 100))})
	}
	return cells, shares
}

// focusPiece is the cost of one account, service, App tag, Project tag, region and Feature tag.
type focusPiece struct {
	account, service, app, project, region, feature string
}

// allocate spreads each account's (service, App) amounts over its Project tag values, filling one
// Project at a time, so that the cost of every (service, App) and of every Project tag adds up to
// the mock's, to the cent. It returns cents by account, service, App tag and Project tag.
func allocate(cells []mockCell, shares []mockShare) map[[4]string]int64 {
	type bucket struct {
		project string
		cents   int64
	}
	buckets := map[string][]bucket{}
	for _, s := range shares {
		buckets[s.account] = append(buckets[s.account], bucket{s.project, s.cents})
	}
	next := map[string]int{}
	out := map[[4]string]int64{}
	for _, c := range cells {
		bs := buckets[c.account]
		for need := c.cents; need > 0 && len(bs) > 0; {
			i := next[c.account]
			last := i == len(bs)-1
			take := need
			if !last && take > bs[i].cents {
				take = bs[i].cents
			}
			if take > 0 {
				out[[4]string{c.account, c.service, c.app, bs[i].project}] += take
			}
			bs[i].cents -= take
			need -= take
			if bs[i].cents == 0 && !last {
				next[c.account]++
			}
		}
	}
	return out
}

// splitRegion splits one cost into the regions and Feature tag values of the mock: some stay in
// us-east-1, some are split with eu-west-1, some carry a Feature tag. The choice is a hash of the
// key, so it is the same for both metrics.
func splitRegion(key [4]string, cents int64) []struct {
	region, feature string
	cents           int64
} {
	type part = struct {
		region, feature string
		cents           int64
	}
	h := fnv.New32a()
	h.Write([]byte(strings.Join(key[:], "\x00")))
	var parts []part
	switch h.Sum32() % 3 {
	case 0:
		parts = []part{{"us-east-1", "", cents}}
	case 1:
		first := cents * 7 / 10
		parts = []part{{"us-east-1", "", first}, {"eu-west-1", "", cents - first}}
	default:
		first := cents / 2
		parts = []part{{"us-east-1", "search", first}, {"eu-west-1", "", cents - first}}
	}
	var out []part
	for _, p := range parts {
		if p.cents > 0 {
			out = append(out, p)
		}
	}
	return out
}

func money(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// mockFocusCSV is the FOCUS file of one month.
func mockFocusCSV(t testing.TB, period string) []byte {
	t.Helper()
	billed := map[focusPiece]int64{}
	effective := map[focusPiece]int64{}
	for metric, dst := range map[string]map[focusPiece]int64{"UnblendedCost": billed, "AmortizedCost": effective} {
		cells, shares := mockSeries(t, period, metric)
		for key, cents := range allocate(cells, shares) {
			for _, p := range splitRegion(key, cents) {
				dst[focusPiece{key[0], key[1], key[2], key[3], p.region, p.feature}] += p.cents
			}
		}
	}
	seen := map[focusPiece]bool{}
	var keys []focusPiece
	for _, m := range []map[focusPiece]int64{billed, effective} {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		x := []string{a.account, a.service, a.app, a.project, a.region, a.feature}
		y := []string{b.account, b.service, b.app, b.project, b.region, b.feature}
		return strings.Join(x, "\x00") < strings.Join(y, "\x00")
	})

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(focusColumns)
	for _, k := range keys {
		tags := map[string]string{}
		for name, v := range map[string]string{"App": k.app, "Project": k.project, "Feature": k.feature} {
			if v != "" {
				tags[name] = v
			}
		}
		tagJSON, err := json.Marshal(tags)
		if err != nil {
			t.Fatal(err)
		}
		_ = w.Write([]string{
			"111111111111", k.account, "AWS", period + "-01T00:00:00Z", k.service, k.region, "USD",
			money(billed[k]), money(effective[k]), string(tagJSON),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMockFocusFiles(t *testing.T) {
	update := os.Getenv("OPENXOPS_UPDATE_FOCUS") != ""
	if update {
		if err := os.MkdirAll(mockFocusDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	months := mockFocusMonths()
	for _, period := range months {
		path := filepath.Join(mockFocusDir, period+".csv")
		want := mockFocusCSV(t, period)
		if update {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (OPENXOPS_UPDATE_FOCUS=1 writes the mock files)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from the generator (OPENXOPS_UPDATE_FOCUS=1 rewrites it)", path)
		}
	}
	entries, err := os.ReadDir(mockFocusDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(months) {
		t.Errorf("%d files in %s, want %d", len(entries), mockFocusDir, len(months))
	}
}
