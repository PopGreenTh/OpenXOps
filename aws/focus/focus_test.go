package focus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	awscfg "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// fakeS3 serves keys in pages of pageSize and counts its calls.
type fakeS3 struct {
	keys     []string
	pageSize int
	lists    int
	gets     int
	failList int // fail this many list calls with a throttling error first
	prefixes []string
}

func (f *fakeS3) ListObjectsV2(_ context.Context, in *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	f.lists++
	f.prefixes = append(f.prefixes, awscfg.ToString(in.Prefix))
	if f.failList > 0 {
		f.failList--
		return nil, errors.New("fake: not retryable")
	}
	var match []string
	for _, k := range f.keys {
		if strings.HasPrefix(k, awscfg.ToString(in.Prefix)) {
			match = append(match, k)
		}
	}
	start := 0
	if in.ContinuationToken != nil {
		fmt.Sscanf(*in.ContinuationToken, "t%d", &start)
	}
	end := start + f.pageSize
	out := &s3.ListObjectsV2Output{}
	if end < len(match) {
		out.IsTruncated = awscfg.Bool(true)
		out.NextContinuationToken = awscfg.String(fmt.Sprintf("t%d", end))
	} else {
		end = len(match)
	}
	for _, k := range match[start:end] {
		out.Contents = append(out.Contents, types.Object{Key: awscfg.String(k), Size: awscfg.Int64(int64(len(k)))})
	}
	return out, nil
}

func (f *fakeS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.gets++
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader("body of " + awscfg.ToString(in.Key)))}, nil
}

func TestListPagesAndSorts(t *testing.T) {
	var keys []string
	for i := 7; i >= 0; i-- {
		keys = append(keys, fmt.Sprintf("exports/data/BILLING_PERIOD=2026-09/part-%02d.parquet", i))
	}
	keys = append(keys, "exports/data/BILLING_PERIOD=2026-08/part-00.parquet")
	f := &fakeS3{keys: keys, pageSize: 3}
	got, err := (&Client{svc: f}).List(context.Background(), "b", "exports/data/BILLING_PERIOD=2026-09/")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("got %d objects, want all 8 across pages", len(got))
	}
	if f.lists != 3 {
		t.Errorf("list calls = %d, want 3 pages of 3, 3 and 2", f.lists)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Key >= got[i].Key {
			t.Fatalf("not in key order: %q then %q", got[i-1].Key, got[i].Key)
		}
	}
	if got[0].Size != int64(len(got[0].Key)) {
		t.Errorf("size = %d, want %d", got[0].Size, len(got[0].Key))
	}
}

func TestListErrorNamesTheBucketAndPrefix(t *testing.T) {
	f := &fakeS3{keys: []string{"a/b"}, pageSize: 5, failList: 1}
	_, err := (&Client{svc: f}).List(context.Background(), "my-bucket", "a/")
	if err == nil || !strings.Contains(err.Error(), "s3://my-bucket/a/") {
		t.Fatalf("err = %v, want one naming s3://my-bucket/a/", err)
	}
}

func TestGet(t *testing.T) {
	f := &fakeS3{}
	rc, err := (&Client{svc: f}).Get(context.Background(), "b", "k/one.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "body of k/one.csv" {
		t.Fatalf("body = %q", data)
	}
}

func TestMockListsOneFilePerMonth(t *testing.T) {
	m := NewMock()
	all, err := m.List(context.Background(), MockBucket, MockPrefix+"/")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 25 {
		t.Fatalf("mock has %d files, want 25 months", len(all))
	}
	one, err := m.List(context.Background(), MockBucket, MockPrefix+"/BILLING_PERIOD=2026-09/")
	if err != nil || len(one) != 1 {
		t.Fatalf("one month: %v, %d files", err, len(one))
	}
	if one[0].Key != MockPrefix+"/BILLING_PERIOD=2026-09/2026-09.csv" || one[0].Size == 0 {
		t.Fatalf("object = %+v", one[0])
	}
	rc, err := m.Get(context.Background(), MockBucket, one[0].Key)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if int64(len(data)) != one[0].Size || !strings.HasPrefix(string(data), "BillingAccountId") {
		t.Fatalf("Get returned %d bytes, listed %d", len(data), one[0].Size)
	}
}

func TestMockErrors(t *testing.T) {
	m := NewMock()
	if _, err := m.List(context.Background(), "other", MockPrefix); err == nil {
		t.Error("List on another bucket: want an error")
	}
	for _, key := range []string{"nope", MockPrefix + "/BILLING_PERIOD=1999-01/1999-01.csv", MockPrefix + "/BILLING_PERIOD=2026-09/../x.csv"} {
		if _, err := m.Get(context.Background(), MockBucket, key); err == nil {
			t.Errorf("Get %q: want an error", key)
		}
	}
	if _, err := m.Get(context.Background(), "other", mockKey("2026-09")); err == nil {
		t.Error("Get on another bucket: want an error")
	}
}

// TestMockFilesAreTheFocusCostFixtures keeps the embedded mock equal to the files focus-cost's
// tests and docs use.
func TestMockFilesAreTheFocusCostFixtures(t *testing.T) {
	src := filepath.Join("..", "..", "xops", "sense", "testdata", "focus")
	want, err := filepath.Glob(filepath.Join(src, "*.csv"))
	if err != nil || len(want) == 0 {
		t.Fatalf("no fixtures in %s: %v", src, err)
	}
	have, _ := filepath.Glob(filepath.Join("testdata", "mock", "*.csv"))
	if len(have) != len(want) {
		t.Fatalf("aws/focus/testdata/mock has %d files, xops/sense/testdata/focus has %d", len(have), len(want))
	}
	for _, w := range want {
		a, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join("testdata", "mock", filepath.Base(w)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs from xops/sense/testdata/focus; copy the file again", filepath.Base(w))
		}
	}
}
