package storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"cybercompass/internal/platform/config"
)

func TestLocalBlobsKeepAMultipartFileAndForgetIt(t *testing.T) {
	b := LocalBlobs{Root: t.TempDir()}
	ctx := context.Background()
	if _, _, err := b.Start(ctx, "imports/1/package", 2); err != nil {
		t.Fatal(err)
	}
	if err := b.PutPart(ctx, "imports/1/package", 1, []byte("ab")); err != nil {
		t.Fatal(err)
	}
	if err := b.Complete(ctx, "imports/1/package", "", 2, nil); err == nil {
		t.Fatal("a missing part is refused")
	}
	if err := b.PutPart(ctx, "imports/1/package", 2, []byte("cd")); err != nil {
		t.Fatal(err)
	}
	if err := b.Complete(ctx, "imports/1/package", "", 2, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := b.Size(ctx, "imports/1/package"); err != nil || n != 4 {
		t.Fatalf("%d %v", n, err)
	}
	if err := b.Remove(ctx, "imports/1/package", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Size(ctx, "imports/1/package"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed: %v", err)
	}
	if _, err := b.Size(ctx, "../escape"); err == nil {
		t.Error("a key never leaves the root")
	}
}

// The presigned part and download URLs are made locally, so a fake endpoint is enough to prove
// what they say; nothing here calls AWS.
func TestS3BlobsPresignPartsAndDownloadsWithoutAnACL(t *testing.T) {
	var gotACL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotACL = r.Header.Get("x-amz-acl")
		if r.Method == http.MethodPost && r.URL.Query().Has("uploads") {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<InitiateMultipartUploadResult><Bucket>b</Bucket><Key>k</Key><UploadId>UP1</UploadId></InitiateMultipartUploadResult>`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	b, err := NewS3Blobs(context.Background(), config.S3{Region: "us-east-1", Bucket: "transfers", Endpoint: srv.URL, PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	if b.Mode() != "s3" {
		t.Error(b.Mode())
	}
	id, urls, err := b.Start(context.Background(), "imports/7/package", 2)
	if err != nil || id != "UP1" || len(urls) != 2 {
		t.Fatalf("%q %v %v", id, urls, err)
	}
	for i, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Host != strings.TrimPrefix(srv.URL, "http://") || u.Path != "/transfers/imports/7/package" ||
			q.Get("partNumber") != string(rune('1'+i)) || q.Get("uploadId") != "UP1" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Expires") != "7200" {
			t.Errorf("part %d: %s", i+1, raw)
		}
		if strings.Contains(strings.ToLower(raw), "acl") {
			t.Errorf("no ACL is signed: %s", raw)
		}
	}
	if gotACL != "" {
		t.Errorf("no ACL is sent: %q", gotACL)
	}
	link, external, err := b.DownloadURL(context.Background(), "exports/7/package.zip", "course.ccpkg.zip", 10*time.Minute)
	if err != nil || !external {
		t.Fatalf("%v %v", external, err)
	}
	if lu, _ := url.Parse(link); !strings.Contains(lu.Query().Get("response-content-disposition"), "course.ccpkg.zip") || lu.Query().Get("X-Amz-Expires") != "600" {
		t.Errorf("a download names its file: %s", link)
	}
	if err := b.PutPart(context.Background(), "x", 1, nil); err == nil {
		t.Error("the server never relays a part to S3")
	}
	if err := b.Complete(context.Background(), "x", "UP1", 2, []string{"only-one"}); err == nil {
		t.Error("an ETag per part")
	}
}
