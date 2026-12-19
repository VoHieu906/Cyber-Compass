package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"cybercompass/internal/platform/config"
)

func TestLocalPutDeleteAndTraversal(t *testing.T) {
	root := t.TempDir()
	l := Local{Root: root, BaseURL: "http://api.test/storage/"}
	ctx := context.Background()
	if err := l.Put(ctx, "avatars/1/a.webp", []byte("x"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "avatars", "1", "a.webp")); err != nil || string(b) != "x" {
		t.Fatal(err, string(b))
	}
	if got := l.URL("avatars/1/a.webp"); got != "http://api.test/storage/avatars/1/a.webp" {
		t.Error(got)
	}
	if err := l.Delete(ctx, "avatars/1/a.webp"); err != nil {
		t.Fatal(err)
	}
	if err := l.Delete(ctx, "avatars/1/a.webp"); err != nil {
		t.Fatal("deleting a missing file is not an error:", err)
	}
	// A path never leaves the root.
	if err := l.Put(ctx, "../../escape.txt", []byte("x"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape.txt")); err == nil {
		t.Fatal("a path left the root")
	}
	if err := l.Put(ctx, "a\\b", nil, ""); err == nil {
		t.Error("a backslash path is refused")
	}
}

type fakeS3 struct {
	put  *s3.PutObjectInput
	del  *s3.DeleteObjectInput
	body string
}

func (f *fakeS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.put = in
	b, _ := io.ReadAll(in.Body)
	f.body = string(b)
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3) GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.del = in
	return &s3.DeleteObjectOutput{}, nil
}

func (f *fakeS3) HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return &s3.HeadObjectOutput{}, nil
}

func (f *fakeS3) ListObjectsV2(context.Context, *s3.ListObjectsV2Input, ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	return &s3.ListObjectsV2Output{}, nil
}

func TestLocalExistsAndList(t *testing.T) {
	l := Local{Root: t.TempDir()}
	ctx := context.Background()
	if ok, err := l.Exists(ctx, "m/a.webp"); ok || err != nil {
		t.Fatalf("missing file: %v %v", ok, err)
	}
	_ = l.Put(ctx, "m/a.webp", []byte("1"), "")
	_ = l.Put(ctx, "m/sub/b.webp", []byte("2"), "")
	if ok, _ := l.Exists(ctx, "m/a.webp"); !ok {
		t.Error("stored file exists")
	}
	got, err := l.List(ctx, "m")
	if err != nil || len(got) != 2 || got[0] != "m/a.webp" || got[1] != "m/sub/b.webp" {
		t.Fatalf("%v %v", got, err)
	}
	if got, err := l.List(ctx, "nothing"); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestS3SendsNoACLAndCachesForGood(t *testing.T) {
	f := &fakeS3{}
	d := &S3{client: f, bucket: "uploads", baseURL: "https://cdn.example.test/"}
	ctx := context.Background()
	if err := d.Put(ctx, "/avatars/7/x.webp", []byte("img"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	in := f.put
	if *in.Bucket != "uploads" || *in.Key != "avatars/7/x.webp" || *in.ContentType != "image/webp" || *in.CacheControl != CacheControl || f.body != "img" {
		t.Fatalf("%+v", in)
	}
	if in.ACL != "" {
		t.Fatalf("a private bucket refuses ACLs: %q", in.ACL)
	}
	if err := d.Delete(ctx, "avatars/7/x.webp"); err != nil || *f.del.Key != "avatars/7/x.webp" {
		t.Fatal(err)
	}
	if got := d.URL("avatars/7/x.webp"); got != "https://cdn.example.test/avatars/7/x.webp" {
		t.Error(got)
	}
	if err := d.Put(ctx, "../..", nil, ""); err == nil {
		t.Error("an empty key is refused")
	}
	if got := d.URL("a/../../b.webp"); got != "https://cdn.example.test/b.webp" {
		t.Errorf("a key never leaves the bucket root: %s", got)
	}
}

func TestPublicURL(t *testing.T) {
	for name, tc := range map[string]struct {
		c    config.S3
		want string
	}{
		"cdn":           {config.S3{Bucket: "b", Endpoint: "https://storage.googleapis.com", PublicURL: "https://media.example.com"}, "https://media.example.com"},
		"cloud storage": {config.S3{Bucket: "b", Endpoint: "https://storage.googleapis.com"}, "https://b.storage.googleapis.com"},
		"path style":    {config.S3{Bucket: "b", Endpoint: "http://seaweed:8333", PathStyle: true}, "http://seaweed:8333/b"},
		"virtual host":  {config.S3{Bucket: "b", Endpoint: "http://seaweed:8333"}, "http://b.seaweed:8333"},
	} {
		if got := publicURL(tc.c); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}
