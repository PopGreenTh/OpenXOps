package sense

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/PopGreenTh/OpenXOps/aws/focus"
	"github.com/PopGreenTh/OpenXOps/record"
	"github.com/PopGreenTh/OpenXOps/record/schema"
	xsense "github.com/PopGreenTh/OpenXOps/xops/sense"
)

// fakeFocus is an in-memory export that counts its calls. It never touches AWS.
type fakeFocus struct {
	files   map[string]string // key -> content
	lists   int
	gets    int
	listed  []string
	failGet string // a key whose Get fails
}

func (f *fakeFocus) List(_ context.Context, bucket, prefix string) ([]focus.Object, error) {
	f.lists++
	f.listed = append(f.listed, bucket+"/"+prefix)
	var out []focus.Object
	for k, v := range f.files {
		if strings.HasPrefix(k, prefix) {
			out = append(out, focus.Object{Key: k, Size: int64(len(v))})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeFocus) Get(_ context.Context, bucket, key string) (io.ReadCloser, error) {
	f.gets++
	if key == f.failGet {
		return nil, errors.New("fake: access denied")
	}
	return io.NopCloser(strings.NewReader(f.files[key])), nil
}

const focusTestPrefix = "exports/focus/data"

func focusKey(period, name string) string {
	return fmt.Sprintf("%s/BILLING_PERIOD=%s/%s", focusTestPrefix, period, name)
}

// focusTaxonomy writes a taxonomy for tenant with one LZ and the given extra LZ YAML.
func focusTaxonomy(t *testing.T, tenant, extra string) string {
	t.Helper()
	body := "tenant: { code: " + tenant + ", name: T }\nlzs:\n  - { code: main, name: Main, csp: aws, currency: USD, management_account: \"111111111111\"" + extra + " }\n"
	path := filepath.Join(t.TempDir(), "taxonomy.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func withFocusEntry(t *testing.T) string {
	return focusTaxonomy(t, "testtnt", ", focus: { bucket: my-bucket, prefix: "+focusTestPrefix+" }")
}

// runFocusFiles runs RunAwsFocus against api and returns the records and the stderr summary.
func runFocusFiles(t *testing.T, opt FocusOptions) ([]record.Record, string, error) {
	t.Helper()
	var out, errw bytes.Buffer
	opt.Out, opt.Err = &out, &errw
	if opt.Tenant == "" {
		opt.Tenant = "testtnt"
	}
	err := RunAwsFocus(context.Background(), opt)
	if err != nil {
		return nil, errw.String(), err
	}
	recs, rerr := record.Read(bytes.NewReader(out.Bytes()), "test", nil)
	if rerr != nil {
		t.Fatal(rerr)
	}
	return recs, errw.String(), nil
}

func setClock(t *testing.T, now time.Time) {
	t.Helper()
	old := Clock
	Clock = func() time.Time { return now }
	t.Cleanup(func() { Clock = old })
}

func paths(recs []record.Record) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r["path"].(string))
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAwsFocusClosedMonthsAreDownloadedOnce(t *testing.T) {
	cache := t.TempDir()
	tax := withFocusEntry(t)
	api := &fakeFocus{files: map[string]string{
		focusKey("2026-08", "a.csv"): "aug",
		focusKey("2026-09", "a.csv"): "sep",
		focusKey("2026-10", "a.csv"): "oct",
	}}
	opt := FocusOptions{Taxonomy: tax, From: "2026-08", To: "2026-10", CacheRoot: cache, API: api}

	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	recs, summary, err := runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 || api.gets != 3 || api.lists != 3 {
		t.Fatalf("first run: %d records, %d lists, %d gets, want 3, 3, 3", len(recs), api.lists, api.gets)
	}
	if !strings.Contains(summary, "downloaded 3 files (9 bytes)") {
		t.Errorf("summary = %q, want 3 files and 9 bytes", summary)
	}
	for i, want := range []bool{true, true, false} {
		if recs[i]["closed"] != want {
			t.Errorf("record %d closed = %v, want %v", i, recs[i]["closed"], want)
		}
	}

	setClock(t, time.Date(2026, 10, 15, 13, 0, 0, 0, time.UTC))
	api.files[focusKey("2026-10", "a.csv")] = "oct, later"
	recs, summary, err = runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if api.lists != 4 || api.gets != 4 {
		t.Fatalf("second run made %d lists and %d gets in all, want 4 and 4: only the open month again", api.lists, api.gets)
	}
	if !strings.Contains(summary, "downloaded 1 files (10 bytes)") {
		t.Errorf("summary = %q, want 1 file and 10 bytes", summary)
	}
	if len(recs) != 3 {
		t.Fatalf("second run wrote %d records, want 3", len(recs))
	}
	if got := readFile(t, recs[2]["path"].(string)); got != "oct, later" {
		t.Errorf("open month file = %q, want the later download", got)
	}
}

func TestAwsFocusOpenMonthGetsANewFolderEachRunAndTheNewestIsUsed(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{files: map[string]string{focusKey("2026-10", "a.csv"): "v0"}}
	opt := FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-10", To: "2026-10", CacheRoot: cache, API: api}
	var last string
	for i, hour := range []int{10, 11, 12} {
		setClock(t, time.Date(2026, 10, 15, hour, 0, 0, 0, time.UTC))
		api.files[focusKey("2026-10", "a.csv")] = fmt.Sprintf("v%d", i)
		recs, _, err := runFocusFiles(t, opt)
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 {
			t.Fatalf("run %d wrote %d records, want 1", i, len(recs))
		}
		last = recs[0]["path"].(string)
		if want := fmt.Sprintf("2026-10@202610%02dT%02d0000Z", 15, hour); !strings.Contains(last, want) {
			t.Errorf("run %d path = %q, want the folder %s", i, last, want)
		}
		if got := readFile(t, last); got != fmt.Sprintf("v%d", i) {
			t.Errorf("run %d used %q", i, got)
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(cache, "111111111111", "2026-10@*"))
	if len(dirs) != 3 {
		t.Errorf("%d open-month folders, want 3 (earlier ones are kept)", len(dirs))
	}
	if api.gets != 3 {
		t.Errorf("gets = %d, want 3", api.gets)
	}
}

func TestAwsFocusRefreshNeverOverwritesAClosedMonth(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "original"}}
	opt := FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-09", To: "2026-09", CacheRoot: cache, API: api}

	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	recs, _, err := runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	plain := recs[0]["path"].(string)
	if !strings.HasSuffix(plain, "/111111111111/2026-09/a.csv") {
		t.Fatalf("closed month path = %q, want the plain folder", plain)
	}

	// The export is restated; --refresh downloads it again into a new @ folder.
	api.files[focusKey("2026-09", "a.csv")] = "restated"
	setClock(t, time.Date(2026, 10, 16, 8, 30, 0, 0, time.UTC))
	opt.Refresh = true
	recs, _, err = runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, plain); got != "original" {
		t.Errorf("the closed month's plain file now reads %q, want it untouched", got)
	}
	refreshed := recs[0]["path"].(string)
	if !strings.Contains(refreshed, "2026-09@20261016T083000Z") || readFile(t, refreshed) != "restated" {
		t.Errorf("--refresh used %q (%q), want the new @ folder with the restated file", refreshed, readFile(t, refreshed))
	}
	if recs[0]["closed"] != true {
		t.Errorf("closed = %v, want true", recs[0]["closed"])
	}

	// A later run without --refresh uses the refreshed folder and downloads nothing.
	gets, lists := api.gets, api.lists
	opt.Refresh = false
	setClock(t, time.Date(2026, 10, 17, 8, 0, 0, 0, time.UTC))
	recs, summary, err := runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if api.gets != gets || api.lists != lists {
		t.Errorf("a run over a cached closed month made %d lists and %d gets", api.lists-lists, api.gets-gets)
	}
	if recs[0]["path"] != refreshed {
		t.Errorf("path = %q, want the newest folder %q", recs[0]["path"], refreshed)
	}
	if !strings.Contains(summary, "downloaded 0 files (0 bytes)") {
		t.Errorf("summary = %q, want 0 files", summary)
	}
}

func TestAwsFocusAFolderMadeWhileTheMonthWasOpenIsNotTheClosedMonth(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "partial"}}
	opt := FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-09", To: "2026-09", CacheRoot: cache, API: api}

	setClock(t, time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC))
	recs, _, err := runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if recs[0]["closed"] != false || !strings.Contains(recs[0]["path"].(string), "2026-09@") {
		t.Fatalf("open month record = %v", recs[0])
	}

	api.files[focusKey("2026-09", "a.csv")] = "final"
	setClock(t, time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC))
	recs, _, err = runFocusFiles(t, opt)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, recs[0]["path"].(string)); got != "final" || recs[0]["closed"] != true {
		t.Fatalf("after the month closed the file reads %q (closed %v), want the final download", got, recs[0]["closed"])
	}
	if !strings.HasSuffix(recs[0]["path"].(string), "/2026-09/a.csv") {
		t.Errorf("path = %q, want the plain folder", recs[0]["path"])
	}
}

func TestAwsFocusRecords(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{files: map[string]string{
		focusKey("2026-09", "part-2.parquet"): "bbbb",
		focusKey("2026-09", "part-1.parquet"): "aa",
		focusKey("2026-08", "x.CSV"):          "c",
	}}
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	recs, _, err := runFocusFiles(t, FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-08", To: "2026-09", CacheRoot: cache, API: api})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("%d records, want 3", len(recs))
	}
	var order []string
	for _, r := range recs {
		order = append(order, r["period"].(string)+" "+filepath.Base(r["path"].(string)))
		if err := schema.Validate("test", 1, r, nil); err != nil {
			t.Errorf("record breaks the focus_file schema: %v", err)
		}
		for key, want := range map[string]any{"kind": "focus_file", "tenant": "testtnt", "csp": "aws", "lz": "main", "management_account": "111111111111"} {
			if r[key] != want {
				t.Errorf("%s = %v, want %v", key, r[key], want)
			}
		}
		if got := readFile(t, r["path"].(string)); float64(len(got)) != r["bytes"] {
			t.Errorf("bytes = %v, file holds %d", r["bytes"], len(got))
		}
	}
	want := []string{"2026-08 x.CSV", "2026-09 part-1.parquet", "2026-09 part-2.parquet"}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Errorf("order = %v, want %v", order, want)
	}
}

func TestAwsFocusListsTheBillingPeriodFolder(t *testing.T) {
	api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "x"}}
	tax := focusTaxonomy(t, "testtnt", ", focus: { bucket: my-bucket, prefix: \"/"+focusTestPrefix+"/\" }")
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	if _, _, err := runFocusFiles(t, FocusOptions{Taxonomy: tax, From: "2026-09", To: "2026-09", CacheRoot: t.TempDir(), API: api}); err != nil {
		t.Fatal(err)
	}
	if want := "my-bucket/" + focusTestPrefix + "/BILLING_PERIOD=2026-09/"; len(api.listed) != 1 || api.listed[0] != want {
		t.Errorf("listed %v, want [%s]", api.listed, want)
	}
}

func TestAwsFocusNeedsAFocusEntry(t *testing.T) {
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	cases := []struct{ name, extra string }{
		{"none", ""},
		{"no prefix", ", focus: { bucket: b }"},
		{"no bucket", ", focus: { prefix: p }"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tax := focusTaxonomy(t, "testtnt", tc.extra)
			api := &fakeFocus{}
			_, _, err := runFocusFiles(t, FocusOptions{Taxonomy: tax, CacheRoot: t.TempDir(), API: api})
			if err == nil {
				t.Fatal("want an error")
			}
			for _, w := range []string{`"main"`, "focus", filepath.Base(tax)} {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q should contain %q", err, w)
				}
			}
			if api.lists != 0 || api.gets != 0 {
				t.Errorf("made %d lists and %d gets before failing", api.lists, api.gets)
			}
		})
	}
}

func TestAwsFocusOptionErrors(t *testing.T) {
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	good := withFocusEntry(t)
	cases := []struct {
		name string
		opt  FocusOptions
		want string
	}{
		{"no taxonomy", FocusOptions{}, "--taxonomy is required"},
		{"another tenant's taxonomy", FocusOptions{Taxonomy: focusTaxonomy(t, "othertnt", "")}, `"othertnt"`},
		{"another LZ", FocusOptions{Taxonomy: good, LZ: "other"}, `--lz "other"`},
		{"bad range", FocusOptions{Taxonomy: good, From: "2026-10", To: "2026-09"}, "--to before --from"},
		{"bad month", FocusOptions{Taxonomy: good, From: "2026-1"}, "invalid --from"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.opt.CacheRoot, tc.opt.API = t.TempDir(), &fakeFocus{}
			_, _, err := runFocusFiles(t, tc.opt)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one containing %q", err, tc.want)
			}
		})
	}
	t.Run("the LZ code in any case is the LZ", func(t *testing.T) {
		api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "x"}}
		recs, _, err := runFocusFiles(t, FocusOptions{Taxonomy: good, LZ: "MAIN", From: "2026-09", To: "2026-09", CacheRoot: t.TempDir(), API: api})
		if err != nil || len(recs) != 1 {
			t.Fatalf("err = %v, %d records", err, len(recs))
		}
	})
}

func TestAwsFocusFilesFocusCostCannotRead(t *testing.T) {
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	opt := func(api *fakeFocus) FocusOptions {
		return FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-09", To: "2026-09", CacheRoot: t.TempDir(), API: api}
	}
	t.Run("only gzip files is an error naming the key", func(t *testing.T) {
		api := &fakeFocus{files: map[string]string{focusKey("2026-09", "part-0.csv.gz"): "x"}}
		_, _, err := runFocusFiles(t, opt(api))
		if err == nil || !strings.Contains(err.Error(), "part-0.csv.gz") || !strings.Contains(err.Error(), "Parquet") {
			t.Fatalf("err = %v, want one naming part-0.csv.gz and Parquet", err)
		}
		if api.gets != 0 {
			t.Errorf("gets = %d, want 0", api.gets)
		}
	})
	t.Run("other files beside data files are skipped", func(t *testing.T) {
		api := &fakeFocus{files: map[string]string{
			focusKey("2026-09", "part-0.parquet"): "p",
			focusKey("2026-09", "manifest.json"):  "{}",
			focusKey("2026-09", "folder/"):        "",
		}}
		recs, _, err := runFocusFiles(t, opt(api))
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 || api.gets != 1 {
			t.Fatalf("%d records, %d gets, want 1 and 1", len(recs), api.gets)
		}
	})
	t.Run("two keys with one file name are an error", func(t *testing.T) {
		api := &fakeFocus{files: map[string]string{
			focusKey("2026-09", "a/part.parquet"): "1",
			focusKey("2026-09", "b/part.parquet"): "2",
		}}
		_, _, err := runFocusFiles(t, opt(api))
		if err == nil || !strings.Contains(err.Error(), "part.parquet") {
			t.Fatalf("err = %v, want one naming part.parquet", err)
		}
	})
}

func TestAwsFocusAFailedDownloadLeavesNoHalfMonth(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{
		files:   map[string]string{focusKey("2026-09", "a.csv"): "a", focusKey("2026-09", "b.csv"): "b"},
		failGet: focusKey("2026-09", "b.csv"),
	}
	opt := FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-09", To: "2026-09", CacheRoot: cache, API: api}
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	if _, _, err := runFocusFiles(t, opt); err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("err = %v, want the download error", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(cache, "111111111111")); len(entries) != 0 {
		t.Errorf("the failed month left %d entries in the cache", len(entries))
	}
	api.failGet = ""
	recs, _, err := runFocusFiles(t, opt)
	if err != nil || len(recs) != 2 {
		t.Fatalf("retry: err = %v, %d records, want 2", err, len(recs))
	}
}

func TestAwsFocusAMonthWithoutFilesWritesNothing(t *testing.T) {
	cache := t.TempDir()
	api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "a"}}
	setClock(t, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))
	recs, summary, err := runFocusFiles(t, FocusOptions{Taxonomy: withFocusEntry(t), From: "2026-07", To: "2026-09", CacheRoot: cache, API: api})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0]["period"] != "2026-09" {
		t.Fatalf("records = %v, want only 2026-09", paths(recs))
	}
	if !strings.Contains(summary, "downloaded 1 files") {
		t.Errorf("summary = %q", summary)
	}
	for _, p := range []string{"2026-07", "2026-08"} {
		if _, err := os.Stat(filepath.Join(cache, "111111111111", p)); err == nil {
			t.Errorf("folder %s was made for an empty month", p)
		}
	}
}

func TestAwsFocusMockEmitsTheMockFiles(t *testing.T) {
	defer setupTestClock(t)()
	// The fixture is read from the package's tree, so look it up before the test changes directory.
	src, err := os.ReadFile(filepath.Join("..", "..", "xops", "sense", "testdata", "focus", "2026-09.csv"))
	if err != nil {
		t.Fatal(err)
	}
	chdirTemp(t)
	tax := focusTaxonomy(t, "testtnt", "") // the mock needs no focus entry
	recs, summary, err := runFocusFiles(t, FocusOptions{Taxonomy: tax, Mock: true, API: focus.NewMock()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "downloaded 25 files") {
		t.Errorf("summary = %q, want 25 files", summary)
	}
	if len(recs) != 25 || recs[0]["period"] != "2024-10" || recs[24]["period"] != "2026-10" {
		t.Fatalf("%d records from %v to %v, want 25 months 2024-10 to 2026-10", len(recs), recs[0]["period"], recs[len(recs)-1]["period"])
	}
	if p := recs[0]["path"].(string); p != "data/mock/cache/aws/focus/111111111111/2024-10/2024-10.csv" {
		t.Errorf("path = %q", p)
	}
	if _, err := os.Stat(recs[24]["path"].(string)); err != nil {
		t.Errorf("the open month's file is not in the cache: %v", err)
	}
	// The mock files are the ones focus-cost reads in WO-0202-A.
	for _, r := range recs {
		if r["period"] == "2026-09" && readFile(t, r["path"].(string)) != string(src) {
			t.Error("the cached mock file for 2026-09 differs from xops/sense/testdata/focus/2026-09.csv")
		}
	}
}

func TestAwsFocusMockPipesIntoFocusCost(t *testing.T) {
	defer setupTestClock(t)()
	chdirTemp(t)
	tax := focusTaxonomy(t, "testtnt", "")
	recs, _, err := runFocusFiles(t, FocusOptions{Taxonomy: tax, Mock: true, API: focus.NewMock()})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := record.Write(&buf, recs); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("focus.jsonl", buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := xsense.Commands()[0]
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetContext(context.Background())
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"focus-cost", "--tenant", "testtnt", "--from-focus", "focus.jsonl"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	costs, err := record.Read(bytes.NewReader(out.Bytes()), "focus-cost", nil)
	if err != nil {
		t.Fatal(err)
	}
	months := map[string]bool{}
	for _, r := range costs {
		if r.Kind() == "cost" {
			months[r["period"].(string)] = true
		}
	}
	if len(months) != 25 {
		t.Fatalf("focus-cost wrote cost records for %d months, want 25", len(months))
	}
}

func TestAwsFocusCommand(t *testing.T) {
	defer setupTestClock(t)()
	chdirTemp(t)
	tax := withFocusEntry(t)
	api := &fakeFocus{files: map[string]string{focusKey("2026-09", "a.csv"): "x"}}
	var gotProfile, gotRegion string
	old := newFocusClient
	newFocusClient = func(_ context.Context, profile, region string) (focus.API, error) {
		gotProfile, gotRegion = profile, region
		return api, nil
	}
	t.Cleanup(func() { newFocusClient = old })
	run := func(args ...string) ([]byte, error) {
		var out bytes.Buffer
		cmd := awsFocusCommand()
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		cmd.SetContext(context.Background())
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(args)
		err := cmd.Execute()
		return out.Bytes(), err
	}

	if _, err := run("--taxonomy", tax); err == nil || !strings.Contains(err.Error(), "tenant") {
		t.Fatalf("err = %v, want the missing --tenant error", err)
	}
	if api.lists != 0 {
		t.Errorf("listed %d times without a tenant", api.lists)
	}
	out, err := run("--tenant", "testtnt", "--taxonomy", tax, "--profile", "prof", "--region", "eu-west-1", "--from", "2026-09", "--to", "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if gotProfile != "prof" || gotRegion != "eu-west-1" {
		t.Errorf("client built with profile %q and region %q", gotProfile, gotRegion)
	}
	recs, err := record.Read(bytes.NewReader(out), "stdout", nil)
	if err != nil || len(recs) != 1 || recs[0]["period"] != "2026-09" {
		t.Fatalf("err = %v, records = %v", err, recs)
	}
	if _, err := run("--tenant", "othertnt", "--taxonomy", tax); err == nil || !strings.Contains(err.Error(), "taxonomy.yaml") {
		t.Fatalf("err = %v, want the taxonomy tenant error naming the file", err)
	}
	newFocusClient = func(context.Context, string, string) (focus.API, error) { return nil, errors.New("no credentials") }
	if _, err := run("--tenant", "testtnt", "--taxonomy", tax); err == nil || !strings.Contains(err.Error(), "no credentials") {
		t.Fatalf("err = %v, want the client error", err)
	}
}
