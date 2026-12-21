// Package focus reads an AWS FOCUS export from S3: it lists the files of a billing period and
// opens one. The S3 client sits behind API so commands and tests can use a fake or the mock.
package focus

import (
	"context"
	"io"
)

// Object is one file under the export's prefix.
type Object struct {
	// Key is the full S3 key.
	Key string
	// Size is the object's size in bytes.
	Size int64
}

// API is what aws-focus needs from S3.
type API interface {
	// List returns every object whose key starts with prefix, across all list pages, in key order.
	List(ctx context.Context, bucket, prefix string) ([]Object, error)
	// Get opens one object. The caller closes the reader.
	Get(ctx context.Context, bucket, key string) (io.ReadCloser, error)
}
