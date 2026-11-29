package git

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
)

func TestNetworkOperationsCheckTheRemote(t *testing.T) {
	saved := checkRemote
	var checked []string
	checkRemote = func(_ context.Context, url string) error {
		checked = append(checked, url)
		return validate.ErrHostNotAllowed
	}
	t.Cleanup(func() { checkRemote = saved })

	const url = "https://git.example.com/acme/addons.git"
	ctx := context.Background()
	_, lsErr := LsRemote(ctx, url, nil)
	_, cloneErr := CloneAndZip(ctx, url, nil, "refs/heads/main", "0123456789abcdef0123456789abcdef01234567", "r", "", testLimits)
	_, fetchErr := CloneAndZipAtSHA(ctx, url, nil, "0123456789abcdef0123456789abcdef01234567", "r", "", testLimits)
	for _, err := range []error{lsErr, cloneErr, fetchErr} {
		if !errors.Is(err, validate.ErrHostNotAllowed) {
			t.Errorf("err = %v, want ErrHostNotAllowed", err)
		}
	}
	if len(checked) != 3 {
		t.Errorf("checked %d remotes, want 3", len(checked))
	}
}

// The host check already refuses other schemes; the transports themselves
// are the second line, and file:// would start a local git-upload-pack.
func TestOnlyHTTPSAndSSHAreSupported(t *testing.T) {
	SkipRemoteCheck(t)
	for _, url := range []string{
		"http://127.0.0.1:1/acme/addons.git",
		"git://127.0.0.1:1/acme/addons.git",
		"file://" + t.TempDir(),
	} {
		_, err := LsRemote(context.Background(), url, nil)
		if err == nil || !strings.Contains(err.Error(), "unsupported scheme") {
			t.Errorf("%s: err = %v, want unsupported scheme", url, err)
		}
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	SkipRemoteCheck(t)
	TrustAnyTLS(t)

	var hits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer target.Close()
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.RequestURI(), http.StatusFound)
	}))
	defer origin.Close()

	if _, err := LsRemote(context.Background(), origin.URL+"/acme/addons.git", nil); err == nil {
		t.Fatal("want an error from a redirecting remote")
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("redirect target saw %d requests, want 0", n)
	}
}
