package focus

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
)

// MockBucket and MockPrefix are where the mock keeps its export, as a taxonomy `focus` entry would.
const (
	MockBucket = "mock-focus-export"
	MockPrefix = "exports/focus/data"
)

// mockFS holds one CSV per month, 2024-10 to 2026-10. It is a copy of xops/sense/testdata/focus;
// TestMockFilesAreTheFocusCostFixtures keeps the two equal.
//
//go:embed testdata/mock/*.csv
var mockFS embed.FS

// Mock is a deterministic export in memory. It makes no AWS call.
type Mock struct{}

// NewMock returns the mock export.
func NewMock() *Mock { return &Mock{} }

// mockKey is the key of one month's file.
func mockKey(period string) string {
	return fmt.Sprintf("%s/BILLING_PERIOD=%s/%s.csv", MockPrefix, period, period)
}

// List returns the mock files whose key starts with prefix.
func (m *Mock) List(_ context.Context, bucket, prefix string) ([]Object, error) {
	if bucket != MockBucket {
		return nil, fmt.Errorf("mock export has no bucket %q", bucket)
	}
	entries, err := fs.ReadDir(mockFS, "testdata/mock")
	if err != nil {
		return nil, err
	}
	var out []Object
	for _, e := range entries {
		period := strings.TrimSuffix(e.Name(), ".csv")
		key := mockKey(period)
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Object{Key: key, Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Get opens one mock file.
func (m *Mock) Get(_ context.Context, bucket, key string) (io.ReadCloser, error) {
	if bucket != MockBucket {
		return nil, fmt.Errorf("mock export has no bucket %q", bucket)
	}
	period, ok := mockPeriod(key)
	if !ok {
		return nil, fmt.Errorf("mock export has no object %q", key)
	}
	data, err := mockFS.ReadFile("testdata/mock/" + period + ".csv")
	if err != nil {
		return nil, fmt.Errorf("mock export has no object %q", key)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// mockPeriod returns the period of a key made by mockKey.
func mockPeriod(key string) (string, bool) {
	const marker = "/BILLING_PERIOD="
	i := strings.Index(key, marker)
	if i < 0 || !strings.HasPrefix(key, MockPrefix) {
		return "", false
	}
	rest := key[i+len(marker):]
	period, _, ok := strings.Cut(rest, "/")
	if !ok || mockKey(period) != key {
		return "", false
	}
	return period, true
}
