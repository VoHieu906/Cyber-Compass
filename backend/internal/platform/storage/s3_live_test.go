package storage

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"

	"cybercompass/internal/platform/config"
)

// TestS3AgainstARealStore runs the S3 disk against an S3-compatible server (SeaweedFS of the local
// production stack, docker-compose.prod.yml) when S3_TEST_ENDPOINT names it; it is skipped
// otherwise. AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be the stack's keys, and the bucket
// is `uploads`:
//
//	S3_TEST_ENDPOINT=http://host.docker.internal:9000 AWS_ACCESS_KEY_ID=cybercompass \
//	AWS_SECRET_ACCESS_KEY=<PROD_S3_SECRET> go test ./internal/platform/storage -run Real -v
func TestS3AgainstARealStore(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT is not set")
	}
	ctx := context.Background()
	d, err := NewS3(ctx, config.S3{Bucket: "uploads", Region: "ap-southeast-1", Endpoint: endpoint, PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	const name = "test/live-check.webp"
	if err := d.Put(ctx, name, []byte("live-bytes"), "image/webp"); err != nil {
		t.Fatalf("put (a private bucket with ACLs disabled must accept a put with no ACL): %v", err)
	}
	get := func() (int, string, http.Header) {
		resp, err := http.Get(d.URL(name))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}
	code, body, header := get()
	if code != 200 || body != "live-bytes" {
		t.Fatalf("read back: %d %q (url %s)", code, body, d.URL(name))
	}
	if header.Get("Content-Type") != "image/webp" || header.Get("Cache-Control") != CacheControl {
		t.Errorf("headers %q %q", header.Get("Content-Type"), header.Get("Cache-Control"))
	}
	if err := d.Delete(ctx, name); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := get(); code != 404 {
		t.Fatalf("after delete: %d", code)
	}
	if err := d.Delete(ctx, name); err != nil {
		t.Fatalf("deleting again: %v", err)
	}
}
