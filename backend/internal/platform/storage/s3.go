package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"cybercompass/internal/platform/config"
)

// s3API is the calls used, so tests can stand in for S3.
type s3API interface {
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	HeadObject(ctx context.Context, in *s3.HeadObjectInput, opts ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	ListObjectsV2(ctx context.Context, in *s3.ListObjectsV2Input, opts ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

// CacheControl is sent with every upload: names are random or content-addressed and never reused,
// so a file can be cached for good (CloudFront, D41).
const CacheControl = "public, max-age=31536000, immutable"

// S3 stores files in a bucket. It never sends an ACL or a visibility option: a private bucket with
// ACLs disabled (the AWS default, D41) refuses them, and CloudFront reads the bucket instead.
type S3 struct {
	client  s3API
	bucket  string
	baseURL string
}

// NewS3 connects with the AWS default credential chain (the task role in production).
func NewS3(ctx context.Context, c config.S3) (*S3, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(c.Region))
	if err != nil {
		return nil, fmt.Errorf("storage: aws configuration: %w", err)
	}
	return &S3{client: newClient(cfg, c.Endpoint, c.PathStyle), bucket: c.Bucket, baseURL: publicURL(c)}, nil
}

// newClient is the one S3 client of both disks. On AWS (no endpoint) it is the SDK's default. Any
// other endpoint gets checksums only where an operation requires them: the SDK's default CRC32
// trailers and aws-chunked bodies are refused by Cloud Storage and some other S3-compatible stores
// (D104). Cloud Storage also keeps Accept-Encoding out of the signature (unsignAcceptEncoding).
func newClient(cfg aws.Config, endpoint string, pathStyle bool) *s3.Client {
	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = pathStyle
		if endpoint == "" {
			return
		}
		o.BaseEndpoint = aws.String(endpoint)
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		if isCloudStorage(endpoint) {
			o.APIOptions = append(o.APIOptions, unsignAcceptEncoding)
		}
	})
}

// isCloudStorage reports whether the endpoint is Cloud Storage's XML API.
func isCloudStorage(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && strings.EqualFold(u.Hostname(), "storage.googleapis.com")
}

// unsignAcceptEncoding keeps Accept-Encoding out of the SigV4 signature but still sends it. The SDK
// sets "Accept-Encoding: identity" before signing, and Google's front end rewrites it before Cloud
// Storage checks the signature, so every signed request would fail with 403 SignatureDoesNotMatch
// (aws/aws-sdk-go-v2#1816). The header is taken off just before Signing and put back just after. A
// presign stack has no Signing step (and no such header): it is left alone.
func unsignAcceptEncoding(stack *middleware.Stack) error {
	if _, ok := stack.Finalize.Get("Signing"); !ok {
		return nil
	}
	var held []string // one stack per call, so this is per request
	take := middleware.FinalizeMiddlewareFunc("cybercompass:TakeAcceptEncoding",
		func(ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
			if req, ok := in.Request.(*smithyhttp.Request); ok {
				held = req.Header.Values("Accept-Encoding")
				req.Header.Del("Accept-Encoding")
			}
			return next.HandleFinalize(ctx, in)
		})
	restore := middleware.FinalizeMiddlewareFunc("cybercompass:RestoreAcceptEncoding",
		func(ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
			if req, ok := in.Request.(*smithyhttp.Request); ok {
				for _, v := range held {
					req.Header.Add("Accept-Encoding", v)
				}
			}
			return next.HandleFinalize(ctx, in)
		})
	if err := stack.Finalize.Insert(take, "Signing", middleware.Before); err != nil {
		return err
	}
	return stack.Finalize.Insert(restore, "Signing", middleware.After)
}

// publicURL is where browsers load files: AWS_URL (CloudFront) when set, else the bucket.
func publicURL(c config.S3) string {
	switch {
	case c.PublicURL != "":
		return c.PublicURL
	case c.Endpoint != "" && c.PathStyle:
		return c.Endpoint + "/" + c.Bucket
	case c.Endpoint != "":
		u, err := url.Parse(c.Endpoint)
		if err != nil {
			return c.Endpoint
		}
		return u.Scheme + "://" + c.Bucket + "." + u.Host
	}
	return "https://" + c.Bucket + ".s3." + c.Region + ".amazonaws.com"
}

func key(name string) (string, error) {
	clean := path.Clean("/" + name)
	if clean == "/" || strings.Contains(name, "\\") {
		return "", fmt.Errorf("storage: invalid path %q", name)
	}
	return clean[1:], nil
}

// Put implements Disk.
func (s *S3) Put(ctx context.Context, name string, data []byte, contentType string) error {
	k, err := key(name)
	if err != nil {
		return err
	}
	in := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(k), Body: bytes.NewReader(data),
		CacheControl: aws.String(CacheControl),
	}
	if contentType != "" {
		in.ContentType = aws.String(contentType)
	}
	_, err = s.client.PutObject(ctx, in)
	return err
}

// Delete implements Disk. S3 answers success for a key that is not there.
func (s *S3) Delete(ctx context.Context, name string) error {
	k, err := key(name)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(k)})
	return err
}

// Get implements Disk.
func (s *S3) Get(ctx context.Context, name string) ([]byte, error) {
	k, err := key(name)
	if err != nil {
		return nil, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(k)})
	if notFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = out.Body.Close() }()
	return io.ReadAll(out.Body)
}

// Exists implements Disk.
func (s *S3) Exists(ctx context.Context, name string) (bool, error) {
	k, err := key(name)
	if err != nil {
		return false, err
	}
	_, err = s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(k)})
	if notFound(err) {
		return false, nil
	}
	return err == nil, err
}

// List implements Disk.
func (s *S3) List(ctx context.Context, prefix string) ([]string, error) {
	k, err := key(prefix)
	if err != nil {
		return nil, err
	}
	var names []string
	in := &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(k + "/")}
	for {
		out, err := s.client.ListObjectsV2(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, o := range out.Contents {
			names = append(names, aws.ToString(o.Key))
		}
		if !aws.ToBool(out.IsTruncated) {
			return names, nil
		}
		in.ContinuationToken = out.NextContinuationToken
	}
}

// URL implements Disk.
func (s *S3) URL(name string) string {
	k, err := key(name)
	if err != nil {
		return ""
	}
	return strings.TrimRight(s.baseURL, "/") + "/" + k
}
