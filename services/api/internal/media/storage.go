// Package media owns uploaded files: the signed upload into quarantine, the
// checks in the worker and the clean page pictures (doc 03 §8).
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// MaxUploadBytes is the largest file the storage takes (doc 03 §8: 25 MB).
const MaxUploadBytes = 25 << 20

// uploadTTL is how long a signed upload form can be used.
const uploadTTL = 15 * time.Minute

// Upload is a signed form: the browser posts Fields, then the file, to URL.
type Upload struct {
	URL    string
	Fields map[string]string
}

// Storage is the private bucket (D-95): Amazon S3 in production, SeaweedFS in
// tests and local development (D-88).
type Storage interface {
	// Bucket is the bucket's name, recorded with each upload.
	Bucket() string
	// PresignUpload signs one upload of at most maxBytes to key, with the
	// given content type.
	PresignUpload(ctx context.Context, key, contentType string, maxBytes int64) (Upload, error)
	// PresignView signs a link that reads key for ttl.
	PresignView(ctx context.Context, key string, ttl time.Duration) (string, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Put(ctx context.Context, key, contentType string, r io.Reader) error
	Delete(ctx context.Context, key string) error
}

// ErrNoObject is Open's error for a key that holds nothing.
var ErrNoObject = errors.New("no such object")

// S3Config names the bucket. Endpoint and the two keys are for a local
// S3-compatible server; production leaves them empty and uses the instance role.
type S3Config struct {
	Bucket, Region, Endpoint, AccessKeyID, SecretAccessKey string
}

// S3 is Storage on one bucket.
type S3 struct {
	bucket  string
	client  *s3.Client
	presign *s3.PresignClient
}

var _ Storage = (*S3)(nil)

// Bucket is the bucket's name.
func (s *S3) Bucket() string { return s.bucket }

// NewS3 loads the AWS configuration. It makes no request.
func NewS3(ctx context.Context, cfg S3Config) (*S3, error) {
	if cfg.Bucket == "" {
		return nil, errors.New("no bucket is configured")
	}
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.Region)}
	if cfg.AccessKeyID != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, "")))
	}
	loaded, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load the AWS configuration: %w", err)
	}
	client := s3.NewFromConfig(loaded, func(o *s3.Options) {
		if cfg.Endpoint == "" {
			return
		}
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true
		// A local server need not know Amazon's newer checksum trailers.
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return &S3{bucket: cfg.Bucket, client: client, presign: s3.NewPresignClient(client)}, nil
}

// CreateBucket makes the bucket unless it is there; for tests. Production's
// bucket is made by OpenTofu (infra/stacks/production/storage.tf).
func (s *S3) CreateBucket(ctx context.Context) error {
	_, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket})
	var owned *types.BucketAlreadyOwnedByYou
	var exists *types.BucketAlreadyExists
	if errors.As(err, &owned) || errors.As(err, &exists) {
		return nil
	}
	return err
}

// PresignUpload signs a POST policy: the key, the content type and the size
// range are part of the signature, so the storage refuses anything else.
func (s *S3) PresignUpload(ctx context.Context, key, contentType string, maxBytes int64) (Upload, error) {
	out, err := s.presign.PresignPostObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: &key},
		func(o *s3.PresignPostOptions) {
			o.Expires = uploadTTL
			o.Conditions = []any{
				[]any{"content-length-range", 1, maxBytes},
				map[string]string{"Content-Type": contentType},
			}
		})
	if err != nil {
		return Upload{}, fmt.Errorf("sign the upload: %w", err)
	}
	fields := out.Values
	fields["Content-Type"] = contentType
	return Upload{URL: out.URL, Fields: fields}, nil
}

// PresignView signs a GET link to key.
func (s *S3) PresignView(ctx context.Context, key string, ttl time.Duration) (string, error) {
	out, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("sign the link: %w", err)
	}
	return out.URL, nil
}

// Open reads key; the caller closes the body.
func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	var missing *types.NoSuchKey
	if errors.As(err, &missing) {
		return nil, ErrNoObject
	}
	if err != nil {
		return nil, fmt.Errorf("read the object: %w", err)
	}
	return out.Body, nil
}

// Put stores r under key. A reader that cannot seek is read into memory: the
// signature needs the length and the hash before the body is sent.
func (s *S3) Put(ctx context.Context, key, contentType string, r io.Reader) error {
	body, ok := r.(io.ReadSeeker)
	if !ok {
		all, err := io.ReadAll(r)
		if err != nil {
			return fmt.Errorf("read the body: %w", err)
		}
		body = bytes.NewReader(all)
	}
	if _, err := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, ContentType: &contentType, Body: body}); err != nil {
		return fmt.Errorf("store the object: %w", err)
	}
	return nil
}

// Delete removes key; a key that is not there is no error.
func (s *S3) Delete(ctx context.Context, key string) error {
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key}); err != nil {
		return fmt.Errorf("delete the object: %w", err)
	}
	return nil
}
