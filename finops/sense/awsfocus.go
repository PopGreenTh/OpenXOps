package sense

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/PopGreenTh/OpenXOps/aws"
	"github.com/PopGreenTh/OpenXOps/aws/ce"
	"github.com/PopGreenTh/OpenXOps/aws/focus"
	"github.com/PopGreenTh/OpenXOps/record"
	"github.com/PopGreenTh/OpenXOps/record/taxonomy"
	"github.com/spf13/cobra"
)

// stampFormat names the folder of one download of a month: <YYYY-MM>@<stamp>.
const stampFormat = "20060102T150405Z"

// newFocusClient makes the S3 client; tests replace it.
var newFocusClient = func(ctx context.Context, profile, region string) (focus.API, error) {
	cfg, err := aws.LoadConfig(ctx, aws.Config{Profile: profile, Region: region})
	if err != nil {
		return nil, err
	}
	return focus.NewClient(cfg), nil
}

// FocusOptions configures aws-focus.
type FocusOptions struct {
	// Tenant is written on every record (D-045); the command checks it first.
	Tenant   string
	Taxonomy string
	// LZ is optional; when set it must name the taxonomy's one LZ (D-052).
	LZ string
	// From and To are YYYY-MM, inclusive; empty means the default range.
	From, To string
	Refresh  bool
	Mock     bool
	// CacheRoot replaces the default cache folder (tests).
	CacheRoot string
	// API is the S3 client or the mock.
	API focus.API
	// Out receives the focus_file records; Err receives the download summary (os.Stderr when nil).
	Out io.Writer
	Err io.Writer
}

// RunAwsFocus downloads the months of a FOCUS export that are not in the cache and writes one
// focus_file record per file the cache holds for each month in range.
func RunAwsFocus(ctx context.Context, opt FocusOptions) error {
	now := Clock()
	if opt.Mock {
		now = ce.NowFunc()
	}
	if opt.Taxonomy == "" {
		return fmt.Errorf("--taxonomy is required (it names the LZ and where its FOCUS export lives)")
	}
	tax, err := loadTaxonomy(opt.Taxonomy, opt.Tenant)
	if err != nil {
		return err
	}
	lz, err := focusLZ(tax, opt.Taxonomy, opt.LZ)
	if err != nil {
		return err
	}
	bucket, prefix, err := focusSource(lz, opt.Taxonomy, opt.Mock)
	if err != nil {
		return err
	}
	from, to := opt.From, opt.To
	df, dt := defaultRange("monthly", now)
	if from == "" {
		from = df
	}
	if to == "" {
		to = dt
	}
	periods, err := listMonths(from, to)
	if err != nil {
		return err
	}
	if opt.API == nil {
		return fmt.Errorf("no S3 client")
	}
	root := filepath.Join("data", "cache", "aws", "focus")
	if opt.Mock {
		root = filepath.Join("data", "mock", "cache", "aws", "focus")
	}
	if opt.CacheRoot != "" {
		root = opt.CacheRoot
	}
	store := &focusStore{root: root, management: lz.Management()}

	var recs []record.Record
	var files int
	var size int64
	for _, p := range periods {
		closed := periodClosed(p, "monthly", now)
		dir, ok := "", false
		if closed && !opt.Refresh {
			dir, ok = store.cached(p)
		}
		if ok {
			slog.Debug("focus cache hit", slog.String("period", p), slog.String("dir", dir))
		} else {
			target := store.plain(p)
			if !closed || opt.Refresh {
				target = store.stamped(p, now)
			}
			n, b, err := store.download(ctx, opt.API, bucket, prefix, p, target)
			if err != nil {
				return err
			}
			if n == 0 {
				slog.Info("no FOCUS files for period", slog.String("period", p))
				continue
			}
			dir, files, size = target, files+n, size+b
		}
		month, err := focusRecords(dir, opt.Tenant, lz, p, closed)
		if err != nil {
			return err
		}
		recs = append(recs, month...)
	}
	record.SetTenant(recs, opt.Tenant)
	if err := record.Write(opt.Out, recs); err != nil {
		return err
	}
	errw := opt.Err
	if errw == nil {
		errw = os.Stderr
	}
	fmt.Fprintf(errw, "FOCUS export: downloaded %d files (%d bytes)\n", files, size)
	return nil
}

// focusLZ returns the taxonomy's one LZ; name, when set, must be its code.
func focusLZ(tax taxonomy.Taxonomy, file, name string) (taxonomy.LZ, error) {
	if len(tax.LZs) != 1 {
		return taxonomy.LZ{}, fmt.Errorf("taxonomy %s has %d LZs, want exactly one", file, len(tax.LZs))
	}
	lz := tax.LZs[0]
	if name != "" && !strings.EqualFold(name, lz.Code) {
		return taxonomy.LZ{}, fmt.Errorf("--lz %q is not the LZ %q of taxonomy %s", name, lz.Code, file)
	}
	if lz.Management() == "" {
		return taxonomy.LZ{}, fmt.Errorf("LZ %q of taxonomy %s has no management_account", lz.Code, file)
	}
	return lz, nil
}

// focusSource returns the bucket and the prefix (ending in "/") of the LZ's export. The mock
// needs no `focus` entry.
func focusSource(lz taxonomy.LZ, file string, mock bool) (bucket, prefix string, err error) {
	if mock {
		return focus.MockBucket, focus.MockPrefix + "/", nil
	}
	if lz.Focus == nil {
		return "", "", fmt.Errorf("LZ %q of taxonomy %s has no focus entry (add focus: { bucket: ..., prefix: ... })", lz.Code, file)
	}
	if lz.Focus.Bucket == "" || lz.Focus.Prefix == "" {
		return "", "", fmt.Errorf("the focus entry of LZ %q in taxonomy %s needs a bucket and a prefix", lz.Code, file)
	}
	return lz.Focus.Bucket, strings.Trim(lz.Focus.Prefix, "/") + "/", nil
}

// focusStore is the cache folder of one management account:
// <root>/<management account>/<YYYY-MM>/ for a closed month downloaded once, and
// <root>/<management account>/<YYYY-MM>@<UTC stamp>/ for every other download.
type focusStore struct {
	root       string
	management string
}

func (s *focusStore) plain(period string) string {
	return filepath.Join(s.root, s.management, period)
}

func (s *focusStore) stamped(period string, t time.Time) string {
	return filepath.Join(s.root, s.management, period+"@"+t.UTC().Format(stampFormat))
}

// cached returns the folder to use for a closed month without downloading it: the newest `@`
// folder made after the month ended (a --refresh), else the plain folder. A folder made while the
// month was still open is never used for the closed month.
func (s *focusStore) cached(period string) (string, bool) {
	start, err := time.Parse("2006-01", period)
	if err != nil {
		return "", false
	}
	monthEnd := start.AddDate(0, 1, 0)
	dirs, _ := filepath.Glob(filepath.Join(s.root, s.management, period+"@*"))
	best, bestAt := "", time.Time{}
	for _, d := range dirs {
		at, err := time.Parse(stampFormat, strings.TrimPrefix(filepath.Base(d), period+"@"))
		if err != nil || at.Before(monthEnd) || !hasFiles(d) {
			continue
		}
		if best == "" || at.After(bestAt) {
			best, bestAt = d, at
		}
	}
	if best != "" {
		return best, true
	}
	if plain := s.plain(period); hasFiles(plain) {
		return plain, true
	}
	return "", false
}

// download lists the month in S3 and copies its data files into target. It returns the number of
// files and bytes written; 0 files means the export has nothing for the month and target is not
// made. Files are written to a `.part` folder first, so a failed run leaves no half month behind.
func (s *focusStore) download(ctx context.Context, api focus.API, bucket, prefix, period, target string) (int, int64, error) {
	listPrefix := prefix + "BILLING_PERIOD=" + period + "/"
	objs, err := api.List(ctx, bucket, listPrefix)
	if err != nil {
		return 0, 0, err
	}
	var data []focus.Object
	var skipped []string
	seen := map[string]string{}
	for _, o := range objs {
		if strings.HasSuffix(o.Key, "/") {
			continue
		}
		switch strings.ToLower(path.Ext(o.Key)) {
		case ".parquet", ".csv":
		default:
			skipped = append(skipped, o.Key)
			continue
		}
		name := path.Base(o.Key)
		if prev, dup := seen[name]; dup {
			return 0, 0, fmt.Errorf("s3://%s/%s and %s have the same file name %q; the cache keeps one folder per month", bucket, o.Key, prev, name)
		}
		seen[name] = o.Key
		data = append(data, o)
	}
	for _, k := range skipped {
		slog.Warn("skipping a file focus-cost cannot read (want .parquet or .csv)", slog.String("key", k))
	}
	if len(data) == 0 {
		if len(skipped) > 0 {
			return 0, 0, fmt.Errorf("s3://%s/%s has no .parquet or .csv file (found %s); create the FOCUS export as Parquet", bucket, listPrefix, strings.Join(skipped, ", "))
		}
		return 0, 0, nil
	}
	part := target + ".part"
	if err := os.RemoveAll(part); err != nil {
		return 0, 0, err
	}
	if err := os.MkdirAll(part, 0o755); err != nil {
		return 0, 0, err
	}
	var total int64
	for _, o := range data {
		n, err := fetchFile(ctx, api, bucket, o.Key, filepath.Join(part, path.Base(o.Key)))
		if err != nil {
			_ = os.RemoveAll(part)
			return 0, 0, err
		}
		total += n
	}
	// target is a plain folder only when it holds no files (cached found none), or a stamped one
	// from an earlier run in the same second; neither is a month worth keeping.
	if err := os.RemoveAll(target); err != nil {
		return 0, 0, err
	}
	if err := os.Rename(part, target); err != nil {
		return 0, 0, err
	}
	return len(data), total, nil
}

// fetchFile copies one S3 object to dst and returns its size.
func fetchFile(ctx context.Context, api focus.API, bucket, key, dst string) (int64, error) {
	body, err := api.Get(ctx, bucket, key)
	if err != nil {
		return 0, err
	}
	defer body.Close()
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, fmt.Errorf("download s3://%s/%s to %s: %w", bucket, key, dst, err)
	}
	return n, nil
}

// hasFiles reports whether dir holds at least one file.
func hasFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			return true
		}
	}
	return false
}

// focusRecords returns one focus_file record per file of dir, in file name order.
func focusRecords(dir, tenant string, lz taxonomy.LZ, period string, closed bool) ([]record.Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var recs []record.Record
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		recs = append(recs, record.Record{
			"kind":               "focus_file",
			"tenant":             tenant,
			"csp":                "aws",
			"lz":                 lz.Code,
			"management_account": lz.Management(),
			"period":             period,
			"path":               filepath.ToSlash(filepath.Join(dir, e.Name())),
			"bytes":              info.Size(),
			"closed":             closed,
		})
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i]["path"].(string) < recs[j]["path"].(string) })
	return recs, nil
}

func awsFocusCommand() *cobra.Command {
	var mock, refresh bool
	var profile, region, lz, taxPath, from, to, tenant string
	cmd := &cobra.Command{
		Use:   "aws-focus",
		Short: "Download the AWS FOCUS export from S3 and emit focus_file records",
		Long: `Download the months of the LZ's AWS FOCUS export that are not in the cache, and emit one
focus_file record per file for each month in range. Pipe the records to xops sense focus-cost.

The export is the taxonomy LZ's focus entry: focus: { bucket: ..., prefix: ... }, the prefix being
the export's data/ folder, whose BILLING_PERIOD=YYYY-MM/ subfolders hold the files. Closed months are
downloaded once; the open month is downloaded again on every run. --refresh downloads every month
in range again, into new folders. IAM: s3:ListBucket and s3:GetObject on the bucket and prefix.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			record.LogStart("finops sense aws-focus", map[string]string{"taxonomy": taxPath}, map[string]string{
				"mock":    fmt.Sprintf("%t", mock),
				"profile": profile,
				"region":  region,
				"lz":      lz,
				"from":    from,
				"to":      to,
				"refresh": fmt.Sprintf("%t", refresh),
				"tenant":  tenant,
			})
			var api focus.API
			if mock {
				api = focus.NewMock()
			} else {
				c, err := newFocusClient(ctx, profile, region)
				if err != nil {
					return err
				}
				api = c
			}
			return RunAwsFocus(ctx, FocusOptions{
				Tenant:   tenant,
				Taxonomy: taxPath,
				LZ:       lz,
				From:     from,
				To:       to,
				Refresh:  refresh,
				Mock:     mock,
				API:      api,
				Out:      cmd.OutOrStdout(),
			})
		},
	}
	record.AddTenantFlag(cmd, &tenant)
	cmd.Flags().BoolVar(&mock, "mock", false, "use the embedded mock FOCUS files instead of S3")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "download every month in range again, into new folders (never overwrites a closed month's folder)")
	cmd.Flags().StringVar(&profile, "profile", "", "AWS shared config profile")
	cmd.Flags().StringVar(&region, "region", "", "region of the export's bucket (default us-east-1)")
	cmd.Flags().StringVar(&lz, "lz", "", "landing zone code (defaults to the taxonomy's one LZ)")
	cmd.Flags().StringVar(&taxPath, "taxonomy", "", "taxonomy YAML (required): the LZ and its focus entry (its tenant must be --tenant)")
	cmd.Flags().StringVar(&from, "from", "", "first month YYYY-MM, inclusive (default: 24 complete months before this one)")
	cmd.Flags().StringVar(&to, "to", "", "last month YYYY-MM, inclusive (default: the current month)")
	return cmd
}
