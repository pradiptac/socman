// Package document keeps uploaded files in object storage and hands out short-lived links to them. It
// does not decide who may see a file: the module that owns the record does. See ADR-0009.
package document

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// LinkLifetime is long enough to start a download and too short to be worth passing on.
const LinkLifetime = time.Minute

// Store keeps the bytes of files.
type Store interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	// Get is for checking a file. People get a Link.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Size is the number of bytes, or an error when there is no such file.
	Size(ctx context.Context, key string) (int64, error)
	// Remove deletes the bytes. It is no mistake when there are none.
	Remove(ctx context.Context, key string) error
	// Link returns an address that downloads the file under the given name until LinkLifetime passes.
	Link(ctx context.Context, key, fileName, contentType string) (string, error)
	// Ping says whether the storage is there and lets us in.
	Ping(ctx context.Context) error
}

// S3Config describes a bucket in any storage that speaks the S3 protocol. PublicEndpoint is the address
// that browsers use for the same storage.
type S3Config struct {
	Endpoint, PublicEndpoint *url.URL
	Region, Bucket           string
	AccessKey, SecretKey     string
}

type s3 struct {
	bucket string
	write  *minio.Client
	// The signature covers the host name, so links are signed for the address that browsers use.
	sign *minio.Client
}

func NewS3(c S3Config) (Store, error) {
	client := func(u *url.URL) (*minio.Client, error) {
		return minio.New(u.Host, &minio.Options{
			Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
			Secure: u.Scheme == "https", Region: c.Region, BucketLookup: minio.BucketLookupPath,
		})
	}
	write, err := client(c.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("file storage: %w", err)
	}
	sign, err := client(c.PublicEndpoint)
	if err != nil {
		return nil, fmt.Errorf("file storage: %w", err)
	}
	return &s3{bucket: c.Bucket, write: write, sign: sign}, nil
}

func (s *s3) Put(ctx context.Context, key, contentType string, body []byte) error {
	_, err := s.write.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)),
		minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("store file: %w", err)
	}
	return nil
}

func (s *s3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	file, err := s.write.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return file, nil
}

func (s *s3) Size(ctx context.Context, key string) (int64, error) {
	about, err := s.write.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return 0, fmt.Errorf("look at file: %w", err)
	}
	return about.Size, nil
}

func (s *s3) Ping(ctx context.Context) error {
	there, err := s.write.BucketExists(ctx, s.bucket)
	if err == nil && !there {
		err = errors.New("the bucket is missing")
	}
	if err != nil {
		return fmt.Errorf("file storage: %w", err)
	}
	return nil
}

func (s *s3) Remove(ctx context.Context, key string) error {
	if err := s.write.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove file: %w", err)
	}
	return nil
}

func (s *s3) Link(ctx context.Context, key, fileName, contentType string) (string, error) {
	// Always a download: a file from a stranger must not run as a page.
	u, err := s.sign.PresignedGetObject(ctx, s.bucket, key, LinkLifetime, url.Values{
		"response-content-disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": fileName})},
		"response-content-type":        {contentType},
	})
	if err != nil {
		return "", fmt.Errorf("sign link: %w", err)
	}
	return u.String(), nil
}
