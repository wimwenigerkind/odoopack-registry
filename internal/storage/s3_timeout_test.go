package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A storage that accepts the connection and never answers must fail Get
// after the header timeout of each attempt, not hold the request until the
// client gives up.
func TestS3GetFailsFastWhenTheStorageHangs(t *testing.T) {
	savedTimeout := s3ResponseHeaderTimeout
	s3ResponseHeaderTimeout = 200 * time.Millisecond
	t.Cleanup(func() { s3ResponseHeaderTimeout = savedTimeout })

	var objectRequests atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Trim(r.URL.Path, "/") == "acme-bucket" {
			w.WriteHeader(http.StatusOK)
			return
		}
		objectRequests.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	s, err := NewS3Storage(S3Config{
		Endpoint:        strings.TrimPrefix(srv.URL, "http://"),
		Region:          "us-east-1",
		Bucket:          "acme-bucket",
		AccessKeyID:     "acme",
		SecretAccessKey: "acme-secret",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	rc, err := s.Get(context.Background(), "packages/acme.zip")
	elapsed := time.Since(start)
	if err == nil {
		_ = rc.Close()
		t.Fatal("Get succeeded against a storage that never answers")
	}
	if elapsed > 3*time.Second {
		t.Errorf("Get returned after %s, want about two header timeouts", elapsed)
	}
	if n := objectRequests.Load(); n != int32(s3Attempts) {
		t.Errorf("storage saw %d requests, want %d attempts", n, s3Attempts)
	}
}
