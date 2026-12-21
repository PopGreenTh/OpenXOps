package sense

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/PopGreenTh/OpenXOps/record"
)

const focusHeader = "BillingAccountId,SubAccountId,ProviderName,ChargePeriodStart,ServiceName,RegionId,BillingCurrency,BilledCost,EffectiveCost,Tags"

// fixedNow makes 2026-10-15 the date for the test, so 2026-10 is the open month.
func fixedNow(t *testing.T) {
	t.Helper()
	prev := focusNow
	focusNow = func() time.Time { return time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { focusNow = prev })
}

// writeFocusCSV writes a FOCUS CSV with the standard header and the given lines.
func writeFocusCSV(t *testing.T, name string, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(focusHeader+"\n"+strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runFocus runs focus-cost with args and returns the records it wrote.
func runFocus(t *testing.T, args ...string) ([]record.Record, error) {
	t.Helper()
	cmd := focusCostCommand()
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		return nil, err
	}
	recs, err := record.Read(bytes.NewReader(out.Bytes()), "output", nil)
	if err != nil {
		t.Fatalf("the output is not valid records: %v", err)
	}
	return recs, nil
}

func ofKind(recs []record.Record, kind string) []record.Record {
	var out []record.Record
	for _, r := range recs {
		if r.Kind() == kind {
			out = append(out, r)
		}
	}
	return out
}

// setStdin replaces os.Stdin with a file that holds body, for the length of the test.
func setStdin(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdin
	os.Stdin = f
	t.Cleanup(func() { os.Stdin = prev; f.Close() })
}

func num(r record.Record, key string) float64 {
	v, _ := r[key].(float64)
	return v
}

func str(r record.Record, key string) string {
	v, _ := r[key].(string)
	return v
}

const smallTags = `"{""App"":""chk"",""Project"":""shop""}"`

func TestFocusCostGroupsAndSums(t *testing.T) {
	fixedNow(t)
	path := writeFocusCSV(t, "a.csv",
		`111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.10,9.00,`+smallTags,
		`111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,0.20,0.10,`+smallTags,
		`111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,eu-west-1,USD,1.00,1.00,`+smallTags,
		`111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AmazonS3,us-east-1,USD,5.5,5.5,"{""App"":""pay"",""Project"":""shop"",""Feature"":""cart""}"`,
		`111111111111,200000000002,AWS,2026-10-01T00:00:00Z,AmazonS3,us-east-1,USD,3.3,3.3,`)
	recs, err := runFocus(t, "--tenant", "testtnt", "--file", path)
	if err != nil {
		t.Fatal(err)
	}

	// One cost record per account, service, region, App tag, Feature tag and period, in
	// aws-cost's order: account, period, service, App tag, then region and Feature tag.
	type wantCost struct {
		account, period, service, app, region, feature string
		amount                                         float64
		estimated                                      bool
	}
	wantCosts := []wantCost{
		{"200000000001", "2026-09", "AWS Lambda", "chk", "eu-west-1", "", 1, false},
		{"200000000001", "2026-09", "AWS Lambda", "chk", "us-east-1", "", 10.3, false},
		{"200000000001", "2026-09", "AmazonS3", "pay", "us-east-1", "cart", 5.5, false},
		{"200000000002", "2026-10", "AmazonS3", "", "us-east-1", "", 3.3, true},
	}
	costs := ofKind(recs, "cost")
	if len(costs) != len(wantCosts) {
		t.Fatalf("%d cost records, want %d: %v", len(costs), len(wantCosts), costs)
	}
	for i, w := range wantCosts {
		c := costs[i]
		got := wantCost{str(c, "account_id"), str(c, "period"), str(c, "service"), str(c, "app_tag"), str(c, "region"), str(c, "feature_tag"), num(c, "amount"), c["estimated"] == true}
		if got != w {
			t.Errorf("cost %d = %+v, want %+v", i, got, w)
		}
		for k, v := range map[string]string{
			"csp": "aws", "management_account": "111111111111", "granularity": "monthly", "metric": "UnblendedCost",
			"currency": "USD", "source": "focus", "tenant": "testtnt",
		} {
			if str(c, k) != v {
				t.Errorf("cost %d: %s = %q, want %q", i, k, str(c, k), v)
			}
		}
	}

	// One project_tag_cost per account, Project tag and period, before the cost records.
	projects := ofKind(recs, "project_tag_cost")
	if len(projects) != 2 {
		t.Fatalf("%d project_tag_cost records, want 2: %v", len(projects), projects)
	}
	for i, w := range []struct {
		account, period, project string
		amount                   float64
	}{{"200000000001", "2026-09", "shop", 16.8}, {"200000000002", "2026-10", "", 3.3}} {
		p := projects[i]
		if str(p, "account_id") != w.account || str(p, "period") != w.period || str(p, "project_tag") != w.project || num(p, "amount") != w.amount {
			t.Errorf("project_tag_cost %d = %v, want %+v", i, p, w)
		}
		if str(p, "source") != "focus" || str(p, "tenant") != "testtnt" || str(p, "granularity") != "monthly" {
			t.Errorf("project_tag_cost %d = %v", i, p)
		}
	}
	for i, r := range recs {
		if want := "project_tag_cost"; i < 2 && r.Kind() != want {
			t.Errorf("record %d is %s, want %s first", i, r.Kind(), want)
		}
	}
}

func TestFocusCostMetric(t *testing.T) {
	path := writeFocusCSV(t, "m.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.00,4.25,`+smallTags)
	for metric, want := range map[string]float64{"UnblendedCost": 10, "AmortizedCost": 4.25} {
		recs, err := runFocus(t, "--tenant", "testtnt", "--file", path, "--metric", metric)
		if err != nil {
			t.Fatal(err)
		}
		c := ofKind(recs, "cost")
		if len(c) != 1 || num(c[0], "amount") != want || str(c[0], "metric") != metric {
			t.Errorf("%s: cost = %v, want amount %v", metric, c, want)
		}
		if p := ofKind(recs, "project_tag_cost"); len(p) != 1 || num(p[0], "amount") != want || str(p[0], "metric") != metric {
			t.Errorf("%s: project_tag_cost = %v, want amount %v", metric, p, want)
		}
	}
	// The default is UnblendedCost, which reads BilledCost.
	recs, err := runFocus(t, "--tenant", "testtnt", "--file", path)
	if err != nil {
		t.Fatal(err)
	}
	if c := ofKind(recs, "cost"); len(c) != 1 || num(c[0], "amount") != 10 || str(c[0], "metric") != "UnblendedCost" {
		t.Errorf("default metric: %v", c)
	}
}

func TestFocusCostUnsupportedMetric(t *testing.T) {
	path := writeFocusCSV(t, "m.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.00,4.25,`)
	for _, metric := range []string{"BlendedCost", "NetUnblendedCost", "unblendedcost", ""} {
		_, err := runFocus(t, "--tenant", "testtnt", "--file", path, "--metric", metric)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", metric)) || !strings.Contains(err.Error(), "FOCUS") {
			t.Errorf("metric %q: error = %v, want one naming the metric and FOCUS", metric, err)
		}
	}
}

func TestFocusCostMissingColumn(t *testing.T) {
	for _, col := range focusColumns {
		header := strings.Split(focusHeader, ",")
		var kept []string
		for _, h := range header {
			if h != col {
				kept = append(kept, h)
			}
		}
		path := filepath.Join(t.TempDir(), "missing.csv")
		if err := os.WriteFile(path, []byte(strings.Join(kept, ",")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := runFocus(t, "--tenant", "testtnt", "--file", path)
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), `"`+col+`"`) {
			t.Errorf("without %s: error = %v, want one naming the file and the column", col, err)
		}
	}
}

func TestFocusCostTags(t *testing.T) {
	cases := []struct {
		name, tags            string
		app, project, feature string
	}{
		{"present", `"{""App"":""chk"",""Project"":""shop"",""Feature"":""cart""}"`, "chk", "shop", "cart"},
		{"absent", `"{""Owner"":""x""}"`, "", "", ""},
		{"no Tags", ``, "", "", ""},
		{"an empty object", `"{}"`, "", "", ""},
		{"padded", `"{""App"":""  chk "",""Project"":"" shop"",""Feature"":""cart ""}"`, "chk", "shop", "cart"},
		{"a null value", `"{""App"":null}"`, "", "", ""},
		{"a number", `"{""App"":7}"`, "7", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFocusCSV(t, "t.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,2.00,2.00,`+tc.tags)
			recs, err := runFocus(t, "--tenant", "testtnt", "--file", path)
			if err != nil {
				t.Fatal(err)
			}
			c, p := ofKind(recs, "cost"), ofKind(recs, "project_tag_cost")
			if len(c) != 1 || len(p) != 1 {
				t.Fatalf("records = %v", recs)
			}
			if str(c[0], "app_tag") != tc.app || str(c[0], "feature_tag") != tc.feature || str(p[0], "project_tag") != tc.project {
				t.Errorf("app %q feature %q project %q, want %q %q %q", str(c[0], "app_tag"), str(c[0], "feature_tag"), str(p[0], "project_tag"), tc.app, tc.feature, tc.project)
			}
		})
	}

	t.Run("other tag keys", func(t *testing.T) {
		path := writeFocusCSV(t, "t.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,2.00,2.00,"{""user:App"":""chk"",""Team"":""blue"",""Func"":""search"",""App"":""ignored""}"`)
		recs, err := runFocus(t, "--tenant", "testtnt", "--file", path, "--app-tag", "user:App", "--project-tag", "Team", "--feature-tag", "Func")
		if err != nil {
			t.Fatal(err)
		}
		c, p := ofKind(recs, "cost"), ofKind(recs, "project_tag_cost")
		if str(c[0], "app_tag") != "chk" || str(c[0], "feature_tag") != "search" || str(p[0], "project_tag") != "blue" {
			t.Errorf("records = %v", recs)
		}
	})
	t.Run("a key with a quote", func(t *testing.T) {
		path := writeFocusCSV(t, "t.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,2.00,2.00,"{""a\""b"":""chk""}"`)
		recs, err := runFocus(t, "--tenant", "testtnt", "--file", path, "--app-tag", `a"b`)
		if err != nil {
			t.Fatal(err)
		}
		if c := ofKind(recs, "cost"); str(c[0], "app_tag") != "chk" {
			t.Errorf("cost = %v", c)
		}
	})
	t.Run("not JSON stops the command", func(t *testing.T) {
		path := writeFocusCSV(t, "t.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,2.00,2.00,App=chk`)
		_, err := runFocus(t, "--tenant", "testtnt", "--file", path)
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "Tags") {
			t.Errorf("error = %v, want one naming the file and Tags", err)
		}
	})
}

func TestFocusCostReadsParquet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "focus.parquet")
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := `COPY (SELECT * FROM (VALUES
	  ('111111111111', '200000000001', 'AWS', TIMESTAMP '2026-09-01 00:00:00', 'AWS Lambda', 'us-east-1', 'USD', 10.5, 4.0, '{"App":"chk","Project":"shop"}'),
	  ('111111111111', '200000000001', 'AWS', TIMESTAMP '2026-09-15 00:00:00', 'AWS Lambda', 'us-east-1', 'USD', 0.25, 0.0, '{"App":"chk","Project":"shop"}'),
	  ('111111111111', '200000000002', 'AWS', TIMESTAMP '2026-10-01 00:00:00', 'AmazonS3', 'eu-west-1', 'USD', 3.0, 3.0, NULL)
	) AS t(BillingAccountId, SubAccountId, ProviderName, ChargePeriodStart, ServiceName, RegionId, BillingCurrency, BilledCost, EffectiveCost, Tags))
	TO '` + path + `' (FORMAT parquet)`
	if _, err := db.Exec(q); err != nil {
		t.Fatalf("writing the parquet file: %v", err)
	}
	recs, err := runFocus(t, "--tenant", "testtnt", "--file", path)
	if err != nil {
		t.Fatal(err)
	}
	c := ofKind(recs, "cost")
	if len(c) != 2 || num(c[0], "amount") != 10.75 || str(c[0], "period") != "2026-09" || str(c[0], "app_tag") != "chk" ||
		num(c[1], "amount") != 3 || str(c[1], "region") != "eu-west-1" || str(c[1], "app_tag") != "" {
		t.Fatalf("cost = %v", c)
	}
	if p := ofKind(recs, "project_tag_cost"); len(p) != 2 || str(p[0], "project_tag") != "shop" || num(p[0], "amount") != 10.75 {
		t.Fatalf("project_tag_cost = %v", p)
	}
	recs, err = runFocus(t, "--tenant", "testtnt", "--file", path, "--metric", "AmortizedCost")
	if err != nil {
		t.Fatal(err)
	}
	if c := ofKind(recs, "cost"); num(c[0], "amount") != 4 {
		t.Errorf("AmortizedCost: %v", c)
	}
}

func TestFocusCostFileErrors(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "export.txt")
	if err := os.WriteFile(txt, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runFocus(t, "--tenant", "testtnt", "--file", txt); err == nil || !strings.Contains(err.Error(), txt) || !strings.Contains(err.Error(), ".parquet") {
		t.Errorf("a .txt file: error = %v, want one naming the file and the extensions", err)
	}
	gone := filepath.Join(dir, "gone.csv")
	if _, err := runFocus(t, "--tenant", "testtnt", "--file", gone); err == nil || !strings.Contains(err.Error(), gone) {
		t.Errorf("a missing file: error = %v, want one naming it", err)
	}
	bad := writeFocusCSV(t, "bad.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,lots,1,`)
	if _, err := runFocus(t, "--tenant", "testtnt", "--file", bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("a cost that is not a number: error = %v, want one naming the file", err)
	}
	nodate := writeFocusCSV(t, "nodate.csv", `111111111111,200000000001,AWS,soon,AWS Lambda,us-east-1,USD,1,1,`)
	if _, err := runFocus(t, "--tenant", "testtnt", "--file", nodate); err == nil || !strings.Contains(err.Error(), nodate) || !strings.Contains(err.Error(), "ChargePeriodStart") {
		t.Errorf("no date: error = %v, want one naming the file and ChargePeriodStart", err)
	}
	if _, err := runFocus(t, "--tenant", "testtnt", "--from-focus", filepath.Join(dir, "nothing.jsonl")); err == nil {
		t.Error("a missing --from-focus file must fail")
	}
}

// focusFileRecords writes focus_file records for the given paths to a JSON Lines file.
func focusFileRecords(t *testing.T, tenant string, paths ...string) (file, body string) {
	t.Helper()
	var b strings.Builder
	for i, p := range paths {
		fmt.Fprintf(&b, `{"kind":"focus_file","tenant":%q,"csp":"aws","lz":"main","management_account":"111111111111","period":"2026-0%d","path":%q,"bytes":10,"closed":true}`+"\n", tenant, i+1, p)
	}
	file = filepath.Join(t.TempDir(), "files.jsonl")
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return file, b.String()
}

func TestFocusCostFromFocusFileRecords(t *testing.T) {
	a := writeFocusCSV(t, "a.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.00,1,`+smallTags)
	b := writeFocusCSV(t, "b.csv",
		`111111111111,200000000001,AWS,2026-09-20T00:00:00Z,AWS Lambda,us-east-1,USD,0.30,1,`+smallTags,
		`111111111111,200000000001,AWS,2026-10-01T00:00:00Z,AWS Lambda,us-east-1,USD,2.00,1,`+smallTags)
	file, body := focusFileRecords(t, "testtnt", a, b)

	recs, err := runFocus(t, "--tenant", "testtnt", "--from-focus", file)
	if err != nil {
		t.Fatal(err)
	}
	// A month spread over two files is one group.
	c := ofKind(recs, "cost")
	if len(c) != 2 || num(c[0], "amount") != 10.3 || str(c[0], "period") != "2026-09" || num(c[1], "amount") != 2 {
		t.Fatalf("cost = %v", c)
	}
	// Every focus_file record passes through, after the output, unchanged.
	var passed []string
	for i, r := range recs {
		if r.Kind() == "focus_file" {
			passed = append(passed, fmt.Sprint(r["path"]))
			if i < len(c) {
				t.Errorf("focus_file at %d comes before the output", i)
			}
		}
	}
	if len(passed) != 2 || passed[0] != a || passed[1] != b {
		t.Errorf("focus_file records passed through = %v, want %v", passed, []string{a, b})
	}
	if last := recs[len(recs)-1]; last.Kind() != "focus_file" || last["bytes"] != 10.0 {
		t.Errorf("last record = %v", last)
	}

	// The same records on stdin.
	setStdin(t, body)
	piped, err := runFocus(t, "--tenant", "testtnt")
	if err != nil {
		t.Fatal(err)
	}
	if len(piped) != len(recs) {
		t.Errorf("piped: %d records, from a file: %d", len(piped), len(recs))
	}
}

func TestFocusCostTenant(t *testing.T) {
	a := writeFocusCSV(t, "a.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.00,1,`)
	other, _ := focusFileRecords(t, "othertnt", a)
	_, err := runFocus(t, "--tenant", "testtnt", "--from-focus", other)
	if err == nil || !strings.Contains(err.Error(), "othertnt") || !strings.Contains(err.Error(), "testtnt") || !strings.Contains(err.Error(), other+":1") {
		t.Errorf("error = %v, want one naming the file, the line and both tenants", err)
	}
	if _, err := runFocus(t, "--file", a); err == nil || !strings.Contains(err.Error(), "tenant") {
		t.Errorf("without --tenant: error = %v", err)
	}
}

func TestFocusCostNeedsAnInput(t *testing.T) {
	if _, err := runFocus(t, "--tenant", "testtnt", "--from-focus", func() string {
		f := filepath.Join(t.TempDir(), "empty.jsonl")
		_ = os.WriteFile(f, nil, 0o644)
		return f
	}()); err == nil || !strings.Contains(err.Error(), "--file") {
		t.Errorf("error = %v, want one that names --file", err)
	}
}

func TestFocusCostFilesAndRecordsTogether(t *testing.T) {
	a := writeFocusCSV(t, "a.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,10.00,1,`)
	b := writeFocusCSV(t, "b.csv", `111111111111,200000000001,AWS,2026-09-01T00:00:00Z,AWS Lambda,us-east-1,USD,5.00,1,`)
	file, _ := focusFileRecords(t, "testtnt", a)
	// --file never reads stdin, so this does not wait on a pipe; with --from-focus both are read.
	recs, err := runFocus(t, "--tenant", "testtnt", "--from-focus", file, "--file", b)
	if err != nil {
		t.Fatal(err)
	}
	if c := ofKind(recs, "cost"); len(c) != 1 || num(c[0], "amount") != 15 {
		t.Errorf("cost = %v", c)
	}
}

func TestFocusCostOpenMonthIsEstimated(t *testing.T) {
	fixedNow(t)
	path := writeFocusCSV(t, "a.csv",
		`111111111111,200000000001,AWS,2026-09-30T23:00:00Z,AWS Lambda,us-east-1,USD,1,1,`,
		`111111111111,200000000001,AWS,2026-10-01T00:00:00Z,AWS Lambda,us-east-1,USD,1,1,`)
	recs, err := runFocus(t, "--tenant", "testtnt", "--file", path)
	if err != nil {
		t.Fatal(err)
	}
	est := map[string]bool{}
	for _, r := range ofKind(recs, "cost") {
		est[str(r, "period")] = r["estimated"] == true
	}
	if est["2026-09"] || !est["2026-10"] || len(est) != 2 {
		t.Errorf("estimated by period = %v, want only 2026-10", est)
	}
}

// TestMockFocusTotalsEqualAwsCostMock is release criterion 4 for the mock: for every month, and
// both metrics, focus-cost's cost and project_tag_cost amounts are the ones aws-cost --mock reads
// from the same mock (aws/ce), per account, service and App tag, and per account and Project tag.
func TestMockFocusTotalsEqualAwsCostMock(t *testing.T) {
	fixedNow(t)
	months := mockFocusMonths()
	var args []string
	for _, p := range months {
		args = append(args, "--file", filepath.Join(mockFocusDir, p+".csv"))
	}
	for _, metric := range []string{"UnblendedCost", "AmortizedCost"} {
		recs, err := runFocus(t, append([]string{"--tenant", "testtnt", "--metric", metric}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		gotCost := map[string]float64{}
		gotProject := map[string]float64{}
		var regions, features = map[string]bool{}, map[string]bool{}
		for _, r := range recs {
			switch r.Kind() {
			case "cost":
				gotCost[strings.Join([]string{str(r, "period"), str(r, "account_id"), str(r, "service"), str(r, "app_tag")}, "|")] += num(r, "amount")
				regions[str(r, "region")] = true
				features[str(r, "feature_tag")] = true
			case "project_tag_cost":
				gotProject[strings.Join([]string{str(r, "period"), str(r, "account_id"), str(r, "project_tag")}, "|")] += num(r, "amount")
			}
		}
		wantCost := map[string]float64{}
		wantProject := map[string]float64{}
		monthTotalGot, monthTotalWant := map[string]float64{}, map[string]float64{}
		for _, p := range months {
			cells, shares := mockSeries(t, p, metric)
			for _, c := range cells {
				wantCost[strings.Join([]string{p, c.account, c.service, c.app}, "|")] += float64(c.cents) / 100
				monthTotalWant[p] += float64(c.cents) / 100
			}
			for _, s := range shares {
				wantProject[strings.Join([]string{p, s.account, s.project}, "|")] += float64(s.cents) / 100
			}
		}
		for k, v := range gotCost {
			monthTotalGot[strings.SplitN(k, "|", 2)[0]] += v
		}
		compare := func(what string, got, want map[string]float64) {
			var keys []string
			for k := range want {
				keys = append(keys, k)
			}
			for k := range got {
				if _, ok := want[k]; !ok {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				if math.Abs(got[k]-want[k]) > 1e-6 {
					t.Errorf("%s %s %s: focus-cost %.4f, aws-cost mock %.4f", metric, what, k, got[k], want[k])
				}
			}
		}
		compare("cost", gotCost, wantCost)
		compare("project_tag_cost", gotProject, wantProject)
		compare("month total", monthTotalGot, monthTotalWant)
		if len(monthTotalGot) != 25 || len(gotCost) < 25*50 {
			t.Errorf("%s: %d months and %d cost groups, want 25 months", metric, len(monthTotalGot), len(gotCost))
		}
		if !regions["us-east-1"] || !regions["eu-west-1"] || !features["search"] || !features[""] {
			t.Errorf("%s: regions %v and features %v: the mock should have both regions and a Feature tag", metric, regions, features)
		}
	}
}
