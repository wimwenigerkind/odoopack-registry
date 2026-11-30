package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// Credentials authenticate a fetch over https with basic auth.
type Credentials struct {
	Username string
	Password string
}

func (c *Credentials) authMethod() transport.AuthMethod {
	if c == nil {
		return nil
	}
	return &githttp.BasicAuth{Username: c.Username, Password: c.Password}
}

// A remote that sends less than lowSpeedLimit bytes per second for
// lowSpeedTime aborts the transfer, so a trickling server cannot hold a build
// until the context deadline. Over ssh only the context applies.
const (
	lowSpeedLimit = 1000
	lowSpeedTime  = 60 * time.Second
)

var errTooSlow = fmt.Errorf("remote sent less than %d bytes per second for %s", lowSpeedLimit, lowSpeedTime)

// baseTransport carries the requests; tests swap it to trust their servers.
var baseTransport http.RoundTripper = http.DefaultTransport.(*http.Transport).Clone()

// go-git keeps one transport per scheme for the whole process. Only https and
// ssh stay registered: file:// would start a local git-upload-pack, and plain
// http and git:// have no transport security. A redirect would send the
// request to a host that never passed checkRemote.
func init() {
	httpClient := &http.Client{Transport: &lowSpeedTransport{minBytes: lowSpeedLimit * int64(lowSpeedTime/time.Second), window: lowSpeedTime}}
	client.InstallProtocol("https", githttp.NewClientWithOptions(httpClient, &githttp.ClientOptions{RedirectPolicy: githttp.NoFollowRedirects}))
	for _, scheme := range []string{"http", "git", "file"} {
		client.InstallProtocol(scheme, nil)
	}
}

// lowSpeedTransport cancels a request that receives less than minBytes
// within any window, counted from the request until its body is closed.
type lowSpeedTransport struct {
	minBytes int64
	window   time.Duration
}

func (t *lowSpeedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	var received atomic.Int64
	stop := make(chan struct{})
	var once sync.Once
	done := func() { once.Do(func() { close(stop); cancel(nil) }) }

	go func() {
		tick := time.NewTicker(t.window)
		defer tick.Stop()
		var last int64
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				now := received.Load()
				if now-last < t.minBytes {
					cancel(errTooSlow)
					return
				}
				last = now
			}
		}
	}()

	res, err := baseTransport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		done()
		return nil, causeOf(ctx, err)
	}
	res.Body = &countingBody{ReadCloser: res.Body, ctx: ctx, received: &received, done: done}
	return res, nil
}

type countingBody struct {
	io.ReadCloser
	ctx      context.Context
	received *atomic.Int64
	done     func()
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.received.Add(int64(n))
	// A cancelled transfer can still end in a plain EOF.
	if errors.Is(err, io.EOF) && errors.Is(context.Cause(b.ctx), errTooSlow) {
		err = io.ErrUnexpectedEOF
	}
	if err != nil && !errors.Is(err, io.EOF) {
		err = causeOf(b.ctx, err)
	}
	return n, err
}

func (b *countingBody) Close() error {
	defer b.done()
	return b.ReadCloser.Close()
}

// causeOf names errTooSlow instead of a bare "context canceled".
func causeOf(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); errors.Is(cause, errTooSlow) {
		return fmt.Errorf("%w: %w", cause, err)
	}
	return err
}
