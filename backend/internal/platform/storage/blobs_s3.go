package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"cybercompass/internal/platform/config"
)

// PartTTL is how long a presigned part URL works.
const PartTTL = 2 * time.Hour

// s3Blobs is the subset of the S3 client the transfers use, so tests can stand in for S3.
type s3Blobs interface {
	CreateMultipartUpload(ctx context.Context, in *s3.CreateMultipartUploadInput, opts ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	CompleteMultipartUpload(ctx context.Context, in *s3.CompleteMultipartUploadInput, opts ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(ctx context.Context, in *s3.AbortMultipartUploadInput, opts ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
	HeadObject(ctx context.Context, in *s3.HeadObjectInput, opts ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// S3Blobs keeps transfer files in the private transfers bucket. It sends no ACL (the bucket refuses them).
type S3Blobs struct {
	client  s3Blobs
	presign *s3.PresignClient
	bucket  string
}

// NewS3Blobs connects with the AWS default credential chain; c.Bucket names the transfers bucket.
func NewS3Blobs(ctx context.Context, c config.S3) (*S3Blobs, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(c.Region))
	if err != nil {
		return nil, fmt.Errorf("storage: aws configuration: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
		}
		o.UsePathStyle = c.PathStyle
	})
	// Presigned URLs go to browsers, which may reach a local S3 at another address than the API does.
	signer := client
	if c.PublicEndpoint != "" {
		signer = s3.NewFromConfig(cfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(c.PublicEndpoint)
			o.UsePathStyle = c.PathStyle
		})
	}
	return &S3Blobs{client: client, presign: s3.NewPresignClient(signer), bucket: c.Bucket}, nil
}

// Mode implements Blobs.
func (*S3Blobs) Mode() string { return "s3" }

// Start implements Blobs.
func (b *S3Blobs) Start(ctx context.Context, name string, parts int) (string, []string, error) {
	k, err := key(name)
	if err != nil {
		return "", nil, err
	}
	out, err := b.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: &b.bucket, Key: &k, ContentType: aws.String("application/octet-stream")})
	if err != nil {
		return "", nil, err
	}
	urls := make([]string, parts)
	for n := 1; n <= parts; n++ {
		req, err := b.presign.PresignUploadPart(ctx, &s3.UploadPartInput{Bucket: &b.bucket, Key: &k, UploadId: out.UploadId, PartNumber: aws.Int32(int32(n))}, //nolint:gosec // at most a few hundred
			s3.WithPresignExpires(PartTTL))
		if err != nil {
			return "", nil, err
		}
		urls[n-1] = req.URL
	}
	return aws.ToString(out.UploadId), urls, nil
}

// PutPart implements Blobs: on S3 the browser sends parts itself.
func (*S3Blobs) PutPart(context.Context, string, int, []byte) error {
	return errors.New("storage: parts go to S3 directly")
}

// Complete implements Blobs.
func (b *S3Blobs) Complete(ctx context.Context, name, uploadID string, parts int, etags []string) error {
	k, err := key(name)
	if err != nil {
		return err
	}
	if len(etags) != parts {
		return fmt.Errorf("storage: %d ETags for %d parts", len(etags), parts)
	}
	done := make([]types.CompletedPart, parts)
	for i, e := range etags {
		done[i] = types.CompletedPart{PartNumber: aws.Int32(int32(i + 1)), ETag: aws.String(e)} //nolint:gosec // at most a few hundred
	}
	_, err = b.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: &b.bucket, Key: &k, UploadId: &uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: done}})
	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "EntityTooSmall", "InvalidPart", "InvalidPartOrder", "NoSuchUpload":
			return fmt.Errorf("%w: %s", ErrBadParts, ae.ErrorMessage())
		}
	}
	return err
}

func notFound(err error) bool {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "NotFound", "NoSuchKey":
			return true
		}
	}
	return false
}

// Size implements Blobs.
func (b *S3Blobs) Size(ctx context.Context, name string) (int64, error) {
	k, err := key(name)
	if err != nil {
		return 0, err
	}
	out, err := b.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &b.bucket, Key: &k})
	if notFound(err) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return aws.ToInt64(out.ContentLength), nil
}

// Open implements Blobs.
func (b *S3Blobs) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	k, err := key(name)
	if err != nil {
		return nil, err
	}
	out, err := b.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &b.bucket, Key: &k})
	if notFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}

// PutFile implements Blobs.
func (b *S3Blobs) PutFile(ctx context.Context, name, file string) error {
	k, err := key(name)
	if err != nil {
		return err
	}
	f, err := os.Open(file) //nolint:gosec // the caller's own temporary file
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = b.client.PutObject(ctx, &s3.PutObjectInput{Bucket: &b.bucket, Key: &k, Body: f, ContentType: aws.String("application/octet-stream")})
	return err
}

// Remove implements Blobs. S3 answers success for a key that is not there.
func (b *S3Blobs) Remove(ctx context.Context, name, uploadID string) error {
	k, err := key(name)
	if err != nil {
		return err
	}
	if uploadID != "" {
		// An unfinished upload; a finished one makes this fail with NoSuchUpload, which is fine.
		_, _ = b.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &b.bucket, Key: &k, UploadId: &uploadID})
	}
	_, err = b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &b.bucket, Key: &k})
	return err
}

// DownloadURL implements Blobs: a presigned GET that names the download.
func (b *S3Blobs) DownloadURL(ctx context.Context, name, filename string, ttl time.Duration) (string, bool, error) {
	k, err := key(name)
	if err != nil {
		return "", false, err
	}
	req, err := b.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &b.bucket, Key: &k,
		ResponseContentDisposition: aws.String(fmt.Sprintf("attachment; filename=%q", filename))}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", false, err
	}
	return req.URL, true, nil
}
