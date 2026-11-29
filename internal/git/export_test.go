package git

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
)

// SkipRemoteCheck lets a test fetch from an httptest server, which listens on
// loopback and would fail the host check.
func SkipRemoteCheck(t *testing.T) {
	saved := checkRemote
	checkRemote = func(context.Context, string) error { return nil }
	t.Cleanup(func() { checkRemote = saved })
}

// TrustAnyTLS accepts the self-signed certificates of httptest servers.
func TrustAnyTLS(t *testing.T) {
	saved := baseTransport
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // test servers only
	baseTransport = tr
	t.Cleanup(func() { baseTransport = saved })
}
