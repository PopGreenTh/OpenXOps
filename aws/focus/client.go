package focus

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"

	"github.com/PopGreenTh/OpenXOps/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// s3API is the part of the S3 client the package uses.
type s3API interface {
	ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// Client calls S3 through the shared retry wrapper.
type Client struct {
	svc s3API
}

// NewClient returns an S3 client for cfg. cfg's region must be the bucket's region.
func NewClient(cfg awscfg.Config) *Client {
	return &Client{svc: s3.NewFromConfig(cfg)}
}

// List returns every object under prefix. Each list page is one retried call.
func (c *Client) List(ctx context.Context, bucket, prefix string) ([]Object, error) {
	var out []Object
	var token *string
	for page := 1; ; page++ {
		slog.Debug("s3 list", slog.String("bucket", bucket), slog.String("prefix", prefix), slog.Int("page", page))
		var res *s3.ListObjectsV2Output
		err := aws.Retry(ctx, func() error {
			var err error
			res, err = c.svc.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
				Bucket:            awscfg.String(bucket),
				Prefix:            awscfg.String(prefix),
				ContinuationToken: token,
			})
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("list s3://%s/%s: %w", bucket, prefix, err)
		}
		for _, o := range res.Contents {
			out = append(out, Object{Key: awscfg.ToString(o.Key), Size: awscfg.ToInt64(o.Size)})
		}
		if !awscfg.ToBool(res.IsTruncated) || res.NextContinuationToken == nil {
			break
		}
		token = res.NextContinuationToken
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Get opens one object. The call is retried; reading the body is not.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	slog.Debug("s3 get", slog.String("bucket", bucket), slog.String("key", key))
	var res *s3.GetObjectOutput
	err := aws.Retry(ctx, func() error {
		var err error
		res, err = c.svc.GetObject(ctx, &s3.GetObjectInput{
			Bucket: awscfg.String(bucket),
			Key:    awscfg.String(key),
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("get s3://%s/%s: %w", bucket, key, err)
	}
	return res.Body, nil
}
