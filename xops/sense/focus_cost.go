package sense

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/PopGreenTh/OpenXOps/record"
	// DuckDB reads the FOCUS files (D-022). Build with the tag no_duckdb_arrow.
	_ "github.com/marcboeker/go-duckdb"
	"github.com/spf13/cobra"
)

// focusSource is the `source` of the records focus-cost writes (D-014).
const focusSource = "focus"

// focusColumns are the FOCUS 1.0 columns focus-cost reads. A file without one is an error.
var focusColumns = []string{
	"BillingAccountId", "SubAccountId", "ProviderName", "ChargePeriodStart", "ServiceName",
	"RegionId", "BillingCurrency", "BilledCost", "EffectiveCost", "Tags",
}

// focusNow is the clock, which tests can set. The month of focusNow is the open one.
var focusNow = time.Now

var periodRule = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// focusKey is what a FOCUS row is grouped by: an account, service, region, currency and the tag
// values, in one month.
type focusKey struct {
	Management, Account, CSP, Period, Service, Region, Currency string
	App, Project, Feature                                       string
}

// focusRow is one group of FOCUS rows with its cost, summed exactly (as a decimal).
type focusRow struct {
	focusKey
	Amount *big.Rat
}

// focusOptions are the flags of focus-cost that shape the records.
type focusOptions struct {
	Metric                         string
	AppTag, ProjectTag, FeatureTag string
}

func focusCostCommand() *cobra.Command {
	var tenant string
	var files []string
	from := record.From{Name: "focus", Kinds: []string{"focus_file"}}
	opt := focusOptions{}
	cmd := &cobra.Command{
		Use:   "focus-cost",
		Short: "Turn FOCUS cost files into cost and project_tag_cost records",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			record.LogStart("xops sense focus-cost", map[string]string{"focus": from.File}, map[string]string{
				"tenant":      tenant,
				"metric":      opt.Metric,
				"file":        strings.Join(files, ","),
				"app-tag":     opt.AppTag,
				"project-tag": opt.ProjectTag,
				"feature-tag": opt.FeatureTag,
			})
			if _, err := focusCostColumn(opt.Metric); err != nil {
				return err
			}
			// --file is an input of its own: stdin is read only when neither it nor --from-focus is
			// given (D-030), so a command run with --file never waits on a pipe.
			var in io.Reader = os.Stdin
			if len(files) > 0 {
				in = nil
			}
			recs, err := record.AssembleTenant(in, tenant, []record.From{from})
			if err != nil {
				return err
			}
			paths := append(focusPaths(recs), files...)
			if len(paths) == 0 {
				return fmt.Errorf("focus_file records (--from-focus or a pipe) or --file are required")
			}
			rows, err := readFocusFiles(paths, opt)
			if err != nil {
				return err
			}
			out := focusRecords(rows, opt.Metric, focusNow())
			out = append(out, recs...)
			record.SetTenantOwn(recs, out, tenant)
			return record.Write(cmd.OutOrStdout(), out)
		},
	}
	record.AddTenantFlag(cmd, &tenant)
	record.AddFromFlags(cmd, []*record.From{&from})
	cmd.Flags().StringArrayVar(&files, "file", nil, "FOCUS file to read, .parquet or .csv (repeatable)")
	cmd.Flags().StringVar(&opt.Metric, "metric", "UnblendedCost", "UnblendedCost (BilledCost) or AmortizedCost (EffectiveCost)")
	cmd.Flags().StringVar(&opt.AppTag, "app-tag", "App", "tag key of the App")
	cmd.Flags().StringVar(&opt.ProjectTag, "project-tag", "Project", "tag key of the Project")
	cmd.Flags().StringVar(&opt.FeatureTag, "feature-tag", "Feature", "tag key of the Feature")
	return cmd
}

// focusCostColumn returns the FOCUS column that holds a metric: BilledCost for UnblendedCost and
// EffectiveCost for AmortizedCost. FOCUS has no other metric.
func focusCostColumn(metric string) (string, error) {
	switch metric {
	case "UnblendedCost":
		return "BilledCost", nil
	case "AmortizedCost":
		return "EffectiveCost", nil
	}
	return "", fmt.Errorf("metric %q is not provided by FOCUS (use UnblendedCost or AmortizedCost)", metric)
}

// focusPaths returns the `path` of every focus_file record, in order.
func focusPaths(recs []record.Record) []string {
	var out []string
	for _, r := range recs {
		if r.Kind() != "focus_file" {
			continue
		}
		if p, _ := r["path"].(string); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseTags reads the App, Project and Feature tag values from a FOCUS Tags column, a JSON
// object. An empty column has no tags. Values are trimmed; a missing tag is "". Anything that is
// not a JSON object is an error.
func parseTags(tags string, opt focusOptions) (app, project, feature string, err error) {
	if strings.TrimSpace(tags) == "" {
		return "", "", "", nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(tags), &m); err != nil {
		return "", "", "", fmt.Errorf("Tags is not a JSON object (%.40q): %w", tags, err)
	}
	get := func(key string) string {
		switch v := m[key].(type) {
		case nil:
			return ""
		case string:
			return strings.TrimSpace(v)
		default:
			return strings.TrimSpace(fmt.Sprint(v))
		}
	}
	return get(opt.AppTag), get(opt.ProjectTag), get(opt.FeatureTag), nil
}

// focusReader returns the DuckDB table function that reads path, by its extension.
func focusReader(path string) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".parquet":
		return "read_parquet(?)", nil
	case ".csv":
		return "read_csv(?, header = true, all_varchar = true)", nil
	}
	return "", fmt.Errorf("%s: unsupported file (want .parquet or .csv)", path)
}

// focusQuery groups one file's rows by their dimensions and Tags text. The cost is summed as an
// exact decimal and returned as text. DuckDB's JSON extension is not linked, so the Tags are
// read in Go (parseTags).
func focusQuery(reader, costCol string) string {
	return fmt.Sprintf(`
WITH src AS (
  SELECT
    coalesce(CAST("BillingAccountId" AS VARCHAR), '') AS mgmt,
    coalesce(CAST("SubAccountId" AS VARCHAR), '') AS acct,
    lower(coalesce(CAST("ProviderName" AS VARCHAR), '')) AS csp,
    substr(coalesce(CAST("ChargePeriodStart" AS VARCHAR), ''), 1, 7) AS period,
    coalesce(CAST("ServiceName" AS VARCHAR), '') AS service,
    coalesce(CAST("RegionId" AS VARCHAR), '') AS region,
    coalesce(CAST("BillingCurrency" AS VARCHAR), '') AS currency,
    CAST("%s" AS DECIMAL(38,10)) AS cost,
    coalesce(CAST("Tags" AS VARCHAR), '') AS tags
  FROM %s
)
SELECT mgmt, acct, csp, period, service, region, currency, tags,
  CAST(coalesce(sum(cost), 0) AS VARCHAR) AS amount
FROM src
GROUP BY ALL
ORDER BY ALL`, costCol, reader)
}

// readFocusFiles reads every file and merges the groups of files that share a group (a month can
// be spread over several files). Sums stay exact until the records are made. Errors name the file.
func readFocusFiles(paths []string, opt focusOptions) ([]focusRow, error) {
	costCol, err := focusCostColumn(opt.Metric)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("open DuckDB: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	merged := map[focusKey]*big.Rat{}
	var order []focusKey
	seen := map[string]bool{}
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		reader, err := focusReader(path)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("FOCUS file: %w", err)
		}
		if err := checkFocusColumns(db, path, reader); err != nil {
			return nil, err
		}
		rows, err := db.Query(focusQuery(reader, costCol), path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for rows.Next() {
			var r focusKey
			var tags, amount string
			if err := rows.Scan(&r.Management, &r.Account, &r.CSP, &r.Period, &r.Service, &r.Region, &r.Currency, &tags, &amount); err != nil {
				rows.Close()
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			var terr error
			if r.App, r.Project, r.Feature, terr = parseTags(tags, opt); terr != nil {
				rows.Close()
				return nil, fmt.Errorf("%s: account %q, service %q: %w", path, r.Account, r.Service, terr)
			}
			if !periodRule.MatchString(r.Period) {
				rows.Close()
				return nil, fmt.Errorf("%s: ChargePeriodStart is not a date for account %q, service %q", path, r.Account, r.Service)
			}
			v, ok := new(big.Rat).SetString(amount)
			if !ok {
				rows.Close()
				return nil, fmt.Errorf("%s: %s is not a number", path, costCol)
			}
			if sum, dup := merged[r]; dup {
				sum.Add(sum, v)
				continue
			}
			merged[r] = v
			order = append(order, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		rows.Close()
	}
	out := make([]focusRow, 0, len(order))
	for _, k := range order {
		out = append(out, focusRow{focusKey: k, Amount: merged[k]})
	}
	return out, nil
}

// checkFocusColumns stops on the first FOCUS column the file lacks, naming file and column.
func checkFocusColumns(db *sql.DB, path, reader string) error {
	rows, err := db.Query("SELECT * FROM "+reader+" LIMIT 0", path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	have := map[string]bool{}
	for _, c := range cols {
		have[c] = true
	}
	for _, want := range focusColumns {
		if !have[want] {
			return fmt.Errorf("%s: missing FOCUS column %q", path, want)
		}
	}
	return nil
}

// focusRecords turns grouped FOCUS rows into `cost` and `project_tag_cost` records, with the
// same fields and sort order as `aws-cost` plus `region`, `feature_tag` and `source` on `cost`
// and `source` on `project_tag_cost`. It does no I/O. A `cost` record is one account, service,
// region, App tag value, Feature tag value and period; a `project_tag_cost` record one account,
// Project tag value and period. The month of now is the open one (`estimated`).
func focusRecords(rows []focusRow, metric string, now time.Time) []record.Record {
	open := now.UTC().Format("2006-01")
	type costKey struct{ mgmt, acct, csp, period, service, region, currency, app, feature string }
	type projKey struct{ mgmt, acct, csp, period, currency, project string }
	costs := map[costKey]*big.Rat{}
	projects := map[projKey]*big.Rat{}
	var costOrder []costKey
	var projOrder []projKey
	for _, r := range rows {
		ck := costKey{r.Management, r.Account, r.CSP, r.Period, r.Service, r.Region, r.Currency, r.App, r.Feature}
		if sum, ok := costs[ck]; ok {
			sum.Add(sum, r.Amount)
		} else {
			costs[ck] = new(big.Rat).Set(r.Amount)
			costOrder = append(costOrder, ck)
		}
		pk := projKey{r.Management, r.Account, r.CSP, r.Period, r.Currency, r.Project}
		if sum, ok := projects[pk]; ok {
			sum.Add(sum, r.Amount)
		} else {
			projects[pk] = new(big.Rat).Set(r.Amount)
			projOrder = append(projOrder, pk)
		}
	}
	var out []record.Record
	for _, k := range projOrder {
		amount, _ := projects[k].Float64()
		out = append(out, record.Record{
			"kind":               "project_tag_cost",
			"csp":                k.csp,
			"management_account": k.mgmt,
			"account_id":         k.acct,
			"granularity":        "monthly",
			"period":             k.period,
			"metric":             metric,
			"project_tag":        k.project,
			"amount":             amount,
			"currency":           k.currency,
			"estimated":          k.period >= open,
			"source":             focusSource,
		})
	}
	for _, k := range costOrder {
		amount, _ := costs[k].Float64()
		out = append(out, record.Record{
			"kind":               "cost",
			"csp":                k.csp,
			"management_account": k.mgmt,
			"account_id":         k.acct,
			"granularity":        "monthly",
			"period":             k.period,
			"metric":             metric,
			"service":            k.service,
			"app_tag":            k.app,
			"amount":             amount,
			"currency":           k.currency,
			"estimated":          k.period >= open,
			"region":             k.region,
			"feature_tag":        k.feature,
			"source":             focusSource,
		})
	}
	sortFocusRecords(out)
	return out
}

// sortFocusRecords orders records as aws-cost does: project_tag_cost first, then by account and
// period, then by service and App tag (cost) or Project tag, and last by region and Feature tag.
func sortFocusRecords(recs []record.Record) {
	str := func(r record.Record, key string) string { s, _ := r[key].(string); return s }
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		if ka, kb := a.Kind(), b.Kind(); ka != kb {
			return ka == "project_tag_cost"
		}
		keys := []string{"account_id", "period", "project_tag", "currency", "management_account"}
		if a.Kind() == "cost" {
			keys = []string{"account_id", "period", "service", "app_tag", "region", "feature_tag", "currency", "management_account"}
		}
		for _, k := range keys {
			if sa, sb := str(a, k), str(b, k); sa != sb {
				return sa < sb
			}
		}
		return false
	})
}
