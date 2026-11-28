package workload

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
)

const fetchTimeout = 10 * time.Second

// signingAlgs leaves out HS* and none: a shared secret would let anyone who
// knows it mint tokens, and the issuer publishes public keys only.
var signingAlgs = []string{
	oidc.RS256, oidc.RS384, oidc.RS512,
	oidc.PS256, oidc.PS384, oidc.PS512,
	oidc.ES256, oidc.ES384, oidc.ES512,
}

var (
	ErrUnknownProvider = errors.New("unknown workload identity provider")
	errNoSubject       = errors.New("the token has no sub")
	errRedirect        = errors.New("redirects are not followed")
)

type Provider struct {
	Name   string `json:"name"`
	Issuer string `json:"issuer"`
}

// Verifier checks CI tokens against the configured providers. It connects to
// an issuer on the first token of that provider, not at startup, so an
// unreachable issuer never keeps the registry from starting.
type Verifier struct {
	audience  string
	client    *http.Client
	providers []*provider
}

type provider struct {
	config.WorkloadIdentityProvider
	mu   sync.Mutex
	keys oidc.KeySet
}

// NewVerifier is nil without providers, which turns workload identity off.
// transport is nil outside of tests.
func NewVerifier(providers []config.WorkloadIdentityProvider, audience string, transport http.RoundTripper) *Verifier {
	if len(providers) == 0 {
		return nil
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	v := &Verifier{
		// CI actions strip the trailing slash of the URL they request as audience.
		audience: strings.TrimRight(audience, "/"),
		client: &http.Client{
			Timeout:       fetchTimeout,
			Transport:     httpsOnly{transport},
			CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
		},
	}
	for _, p := range providers {
		v.providers = append(v.providers, &provider{WorkloadIdentityProvider: p})
	}
	return v
}

func (v *Verifier) Providers() []Provider {
	out := []Provider{}
	if v == nil {
		return out
	}
	for _, p := range v.providers {
		out = append(out, Provider{Name: p.Name, Issuer: p.Issuer})
	}
	return out
}

func (v *Verifier) Has(name string) bool {
	return v.provider(name) != nil
}

func (v *Verifier) provider(name string) *provider {
	if v == nil {
		return nil
	}
	for _, p := range v.providers {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Verify checks issuer, audience, signature and expiry at now and that the
// token names a subject.
func (v *Verifier) Verify(ctx context.Context, name, raw string, now time.Time) (*oidc.IDToken, error) {
	p := v.provider(name)
	if p == nil {
		return nil, ErrUnknownProvider
	}
	keys, err := v.keySet(ctx, p)
	if err != nil {
		return nil, err
	}
	verifier := oidc.NewVerifier(p.Issuer, keys, &oidc.Config{
		ClientID:             v.audience,
		SupportedSigningAlgs: signingAlgs,
		Now:                  func() time.Time { return now },
	})
	tok, err := verifier.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if tok.Subject == "" {
		return nil, errNoSubject
	}
	return tok, nil
}

// keySet keeps a failed discovery out of the cache, so the next token tries
// again.
func (v *Verifier) keySet(ctx context.Context, p *provider) (oidc.KeySet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.keys != nil {
		return p.keys, nil
	}
	jwksURL := p.JWKSURL
	if jwksURL == "" {
		discovered, err := oidc.NewProvider(oidc.ClientContext(ctx, v.client), p.Issuer)
		if err != nil {
			return nil, fmt.Errorf("oidc discovery: %w", err)
		}
		var meta struct {
			JWKSURL string `json:"jwks_uri"`
		}
		if err := discovered.Claims(&meta); err != nil {
			return nil, fmt.Errorf("oidc discovery: %w", err)
		}
		if meta.JWKSURL == "" {
			return nil, errors.New("oidc discovery: no jwks_uri")
		}
		jwksURL = meta.JWKSURL
	}
	p.keys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), v.client), jwksURL)
	return p.keys, nil
}

type httpsOnly struct {
	next http.RoundTripper
}

func (t httpsOnly) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return nil, fmt.Errorf("refusing %s: only https", req.URL.Redacted())
	}
	return t.next.RoundTrip(req)
}
