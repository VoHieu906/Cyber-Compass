package storage

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// recorder answers every call in place of the network and keeps the requests as sent.
type recorder struct{ reqs []*http.Request }

func (r *recorder) Do(req *http.Request) (*http.Response, error) {
	r.reqs = append(r.reqs, req)
	if req.Body != nil { // a server reads the body; a trailing checksum is computed as it is read
		_, _ = io.Copy(io.Discard, req.Body)
	}
	body := ""
	if req.Method == http.MethodPost && req.URL.Query().Has("uploads") {
		body = `<InitiateMultipartUploadResult><Bucket>b</Bucket><Key>k</Key><UploadId>UP1</UploadId></InitiateMultipartUploadResult>`
	} else if req.Method == http.MethodGet {
		body = "data"
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func signedHeaders(req *http.Request) string {
	auth := req.Header.Get("Authorization")
	i := strings.Index(auth, "SignedHeaders=")
	if i < 0 {
		return ""
	}
	rest := auth[i+len("SignedHeaders="):]
	if j := strings.Index(rest, ","); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// sendsChecksum reports whether a request carries a checksum the SDK added by default.
func sendsChecksum(req *http.Request) bool {
	for name := range req.Header {
		if n := strings.ToLower(name); strings.HasPrefix(n, "x-amz-checksum-") || n == "x-amz-sdk-checksum-algorithm" || n == "x-amz-trailer" {
			return true
		}
	}
	return strings.Contains(req.Header.Get("Content-Encoding"), "aws-chunked") ||
		strings.HasPrefix(req.Header.Get("X-Amz-Content-Sha256"), "STREAMING-")
}

// exercise runs every signed call and presign the two disks make, against the endpoint.
func exercise(t *testing.T, endpoint string, pathStyle bool) (*recorder, []string) {
	t.Helper()
	rec := &recorder{}
	region := "auto"
	if endpoint == "" {
		region = "ap-southeast-1"
	}
	// The production constructors load the default configuration; so does the test, with the network,
	// the credentials and the retries swapped out.
	cfg, err := awsconfig.LoadDefaultConfig(context.Background(), awsconfig.WithRegion(region), awsconfig.WithHTTPClient(rec),
		awsconfig.WithRetryer(func() aws.Retryer { return aws.NopRetryer{} }),
		awsconfig.WithCredentialsProvider(aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "GOOG1EXAMPLE", SecretAccessKey: "secret"}, nil
		})))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client := newClient(cfg, endpoint, pathStyle)
	disk := &S3{client: client, bucket: "uploads", baseURL: "https://media.example.com"}
	if err := disk.Put(ctx, "avatars/a.webp", []byte("image bytes"), "image/webp"); err != nil {
		t.Fatalf("put: %v", err)
	}
	if _, err := disk.Get(ctx, "avatars/a.webp"); err != nil {
		t.Fatalf("get: %v", err)
	}
	if err := disk.Delete(ctx, "avatars/a.webp"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	blobs := &S3Blobs{client: client, presign: s3.NewPresignClient(client), bucket: "transfers"}
	_, urls, err := blobs.Start(ctx, "imports/1/package", 2)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	link, _, err := blobs.DownloadURL(ctx, "exports/1/course.zip", "course.ccpkg.zip", PartTTL)
	if err != nil {
		t.Fatalf("download url: %v", err)
	}
	return rec, append(urls, link)
}

// Cloud Storage (D104): Google's front end rewrites Accept-Encoding, so it must be sent but never
// signed, and the SDK's default checksums must not be sent. Presigned URLs sign the host only.
func TestCloudStorageRequestsLeaveAcceptEncodingUnsignedAndSendNoDefaultChecksums(t *testing.T) {
	rec, urls := exercise(t, "https://storage.googleapis.com", false)
	if len(rec.reqs) != 4 {
		t.Fatalf("put, get, delete and the multipart start: %d requests", len(rec.reqs))
	}
	for _, req := range rec.reqs {
		what := req.Method + " " + req.URL.String()
		signed := signedHeaders(req)
		if signed == "" || strings.Contains(signed, "accept-encoding") {
			t.Errorf("%s: Accept-Encoding must not be signed: %q", what, signed)
		}
		if req.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("%s: Accept-Encoding is still sent (the client must not decompress): %q", what, req.Header.Get("Accept-Encoding"))
		}
		if sendsChecksum(req) {
			t.Errorf("%s: no default checksum, trailer or aws-chunked body: %v", what, req.Header)
		}
		if !strings.HasSuffix(req.URL.Host, "storage.googleapis.com") {
			t.Errorf("%s: goes to Cloud Storage", what)
		}
	}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if u.Host != "transfers.storage.googleapis.com" {
			t.Errorf("a presigned URL names the bucket's own host (one CSP origin): %s", u.Host)
		}
		if got := u.Query().Get("X-Amz-SignedHeaders"); got != "host" {
			t.Errorf("a presigned URL signs the host only: %q in %s", got, raw)
		}
		if strings.Contains(strings.ToLower(u.RawQuery), "checksum") {
			t.Errorf("a presigned URL carries no checksum: %s", raw)
		}
	}
}

// AWS keeps the SDK's defaults: Accept-Encoding signed, default checksums on uploads.
func TestAWSRequestsKeepTheSDKDefaults(t *testing.T) {
	rec, _ := exercise(t, "", false)
	put := rec.reqs[0]
	if put.Method != http.MethodPut || !strings.HasSuffix(put.URL.Host, ".amazonaws.com") {
		t.Fatalf("the first request is the upload to AWS: %s %s", put.Method, put.URL)
	}
	if !sendsChecksum(put) {
		t.Errorf("AWS uploads keep the default checksum: %v", put.Header)
	}
	for _, req := range rec.reqs {
		if !strings.Contains(signedHeaders(req), "accept-encoding") {
			t.Errorf("%s %s: AWS signing is unchanged (Accept-Encoding signed): %q", req.Method, req.URL, signedHeaders(req))
		}
	}
}

// Another S3-compatible store (SeaweedFS locally) gets checksums only when required, and its
// signing is unchanged: only Cloud Storage rewrites Accept-Encoding.
func TestOtherEndpointsSendNoDefaultChecksumsButSignAsBefore(t *testing.T) {
	rec, _ := exercise(t, "http://s3:8333", true)
	for _, req := range rec.reqs {
		if sendsChecksum(req) {
			t.Errorf("%s %s: no default checksum: %v", req.Method, req.URL, req.Header)
		}
		if !strings.Contains(signedHeaders(req), "accept-encoding") {
			t.Errorf("%s %s: signing unchanged: %q", req.Method, req.URL, signedHeaders(req))
		}
	}
}

func TestIsCloudStorage(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://storage.googleapis.com":              true,
		"https://STORAGE.googleapis.com/":             true,
		"http://s3:8333":                              false,
		"https://s3.amazonaws.com":                    false,
		"https://storage.googleapis.com.evil.example": false,
	} {
		if got := isCloudStorage(endpoint); got != want {
			t.Errorf("%s: %v", endpoint, got)
		}
	}
}
