package git

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// A remote that accepts the connection and never answers must not hold a
// build past its context, and the build must not leave its temp directory.
func TestGitStopsAtTheContextDeadline(t *testing.T) {
	SkipRemoteCheck(t)
	TrustAnyTLS(t)

	release := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	url := srv.URL + "/acme/addons.git"
	ops := map[string]func(context.Context) error{
		"ls-remote": func(ctx context.Context) error {
			_, err := LsRemote(ctx, url, nil)
			return err
		},
		"clone": func(ctx context.Context) error {
			_, err := CloneAndZip(ctx, url, nil, "refs/heads/main", "0123456789abcdef0123456789abcdef01234567", "addons", "", testLimits)
			return err
		},
		"fetch": func(ctx context.Context) error {
			_, err := CloneAndZipAtSHA(ctx, url, nil, "0123456789abcdef0123456789abcdef01234567", "addons", "", testLimits)
			return err
		},
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			start := time.Now()
			err := op(ctx)
			if elapsed := time.Since(start); elapsed > 10*time.Second {
				t.Errorf("returned after %s, want shortly after the 1s deadline", elapsed)
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("err = %v, want context.DeadlineExceeded", err)
			}
			entries, err := os.ReadDir(tmp)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				t.Errorf("left %s in the temp directory", e.Name())
			}
		})
	}
}

func TestLowSpeedTransportStopsATricklingRemote(t *testing.T) {
	TrustAnyTLS(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fast" {
			_, _ = w.Write(make([]byte, 64<<10))
			return
		}
		for {
			if _, err := w.Write([]byte{0}); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()

	client := &http.Client{Transport: &lowSpeedTransport{minBytes: 1000, window: 200 * time.Millisecond}}
	get := func(path string) error {
		res, err := client.Get(srv.URL + path)
		if err != nil {
			return err
		}
		defer func() { _ = res.Body.Close() }()
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	if err := get("/fast"); err != nil {
		t.Errorf("fast remote: %v", err)
	}
	if err := get("/slow"); !errors.Is(err, errTooSlow) {
		t.Errorf("slow remote: err = %v, want errTooSlow", err)
	}
}
