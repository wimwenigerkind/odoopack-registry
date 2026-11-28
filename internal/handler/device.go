package handler

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
)

const (
	deviceClientID     = "odoopack-cli"
	deviceGrantType    = "urn:ietf:params:oauth:grant-type:device_code"
	deviceCodeLifetime = 10 * time.Minute
	devicePollInterval = 5 * time.Second
	// deviceSlowDown is what RFC 8628 section 3.5 adds to the interval.
	deviceSlowDown  = 5 * time.Second
	deviceRetention = 24 * time.Hour
	deviceLoginName = "odoopack login"
	maxOAuthForm    = 4 << 10
)

// userCodeAlphabet leaves out vowels and look-alike characters, as RFC 8628
// section 6.1 suggests.
const (
	userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
	userCodeLength   = 8
)

var errDeviceNotFound = problem.New(problem.NotFound, "device code not found")

// DeviceHandler serves the device authorization grant: the CLI asks for codes
// and polls for its token on /oauth, the signed in browser approves on
// /api/v1.
type DeviceHandler struct {
	devices *repository.DeviceAuthorizationRepository
	issuer  *tokenissuer.Issuer
	baseURL string
	now     func() time.Time
}

func NewDeviceHandler(devices *repository.DeviceAuthorizationRepository, tokens *repository.APITokenRepository, baseURL string, now func() time.Time) *DeviceHandler {
	return &DeviceHandler{devices: devices, issuer: tokenissuer.New(tokens, now), baseURL: baseURL, now: now}
}

type deviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type deviceTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

// oauthErrorResponse is the error shape of RFC 6749 section 5.2, which OAuth
// clients expect instead of problem+json.
type oauthErrorResponse struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func oauthError(c *gin.Context, code, description string) {
	c.JSON(http.StatusBadRequest, oauthErrorResponse{Error: code, Description: description})
}

// oauthForm caps the form-encoded body; one that is too large reads as empty.
func oauthForm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxOAuthForm)
}

func (h *DeviceHandler) Code(c *gin.Context) {
	oauthForm(c)
	if c.PostForm("client_id") != deviceClientID {
		oauthError(c, "invalid_client", "unknown client")
		return
	}
	scopes, ok := parseScopes(c.PostForm("scope"))
	if !ok {
		oauthError(c, "invalid_scope", "the scope is unknown")
		return
	}
	now := h.now()
	if err := h.devices.DeleteExpired(now.Add(-deviceRetention)); err != nil {
		c.Error(internal(err))
		return
	}
	deviceCode, auth, err := h.create(scopes, now)
	if err != nil {
		c.Error(internal(err))
		return
	}
	uri := strings.TrimRight(h.baseURL, "/") + "/login/device"
	userCode := formatUserCode(auth.UserCode)
	c.JSON(http.StatusOK, deviceCodeResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         uri,
		VerificationURIComplete: uri + "?user_code=" + url.QueryEscape(userCode),
		ExpiresIn:               int(deviceCodeLifetime.Seconds()),
		Interval:                auth.IntervalSeconds,
	})
}

// create retries a user code that is taken; with 20^8 codes a second clash
// in a row is all but impossible.
func (h *DeviceHandler) create(scopes []string, now time.Time) (string, *models.DeviceAuthorization, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	deviceCode := base64.RawURLEncoding.EncodeToString(b)
	var err error
	for range 3 {
		var userCode string
		userCode, err = newUserCode()
		if err != nil {
			return "", nil, err
		}
		auth := &models.DeviceAuthorization{
			DeviceCodeHash:  apitoken.Hash(deviceCode),
			UserCode:        userCode,
			Scopes:          scopes,
			ExpiresAt:       now.Add(deviceCodeLifetime),
			IntervalSeconds: int(devicePollInterval.Seconds()),
			State:           models.DevicePending,
		}
		err = h.devices.Create(auth)
		if err == nil {
			return deviceCode, auth, nil
		}
		if !errors.Is(err, repository.ErrConflict) {
			return "", nil, err
		}
	}
	return "", nil, err
}

// parseScopes defaults to addons:read and rejects any scope apitoken does not
// know.
func parseScopes(raw string) ([]string, bool) {
	scopes := strings.Fields(raw)
	if len(scopes) == 0 {
		return []string{apitoken.ScopeAddonsRead}, true
	}
	for _, s := range scopes {
		if !slices.Contains(apitoken.Scopes, s) {
			return nil, false
		}
	}
	slices.Sort(scopes)
	return slices.Compact(scopes), true
}

func (h *DeviceHandler) Token(c *gin.Context) {
	oauthForm(c)
	switch grant := c.PostForm("grant_type"); grant {
	case deviceGrantType:
	case "":
		oauthError(c, "invalid_request", "grant_type is missing")
		return
	default:
		oauthError(c, "unsupported_grant_type", "only the device code grant is supported")
		return
	}
	if c.PostForm("client_id") != deviceClientID {
		oauthError(c, "invalid_client", "unknown client")
		return
	}
	deviceCode := c.PostForm("device_code")
	if deviceCode == "" {
		oauthError(c, "invalid_request", "device_code is missing")
		return
	}

	auth, err := h.devices.GetByDeviceCodeHash(apitoken.Hash(deviceCode))
	if errors.Is(err, repository.ErrNotFound) {
		oauthError(c, "invalid_grant", "the device code is unknown")
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	now := h.now()
	switch {
	case auth.State == models.DeviceRedeemed:
		oauthError(c, "invalid_grant", "the device code was used already")
	case !now.Before(auth.ExpiresAt):
		oauthError(c, "expired_token", "the device code expired, start over")
	case auth.State == models.DeviceDenied:
		oauthError(c, "access_denied", "the sign in was denied")
	case auth.State == models.DeviceApproved:
		h.redeem(c, auth, now)
	default:
		h.poll(c, auth, now)
	}
}

func (h *DeviceHandler) poll(c *gin.Context, auth *models.DeviceAuthorization, now time.Time) {
	slowDown, err := h.devices.Poll(auth.ID, now, deviceSlowDown)
	if err != nil {
		c.Error(internal(err))
		return
	}
	if slowDown {
		oauthError(c, "slow_down", "polled too often, add 5 seconds to the interval")
		return
	}
	oauthError(c, "authorization_pending", "the sign in is not approved yet")
}

func (h *DeviceHandler) redeem(c *gin.Context, auth *models.DeviceAuthorization, now time.Time) {
	if auth.UserID == nil {
		c.Error(internal(errors.New("approved device authorization without a user")))
		return
	}
	err := h.devices.Redeem(auth.ID, now)
	if errors.Is(err, repository.ErrConflict) {
		oauthError(c, "invalid_grant", "the device code was used already")
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	plain, tok, err := h.issuer.Issue(tokenissuer.Request{Owner: tokenissuer.User(*auth.UserID), Name: deviceLoginName, Scopes: auth.Scopes})
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, deviceTokenResponse{
		AccessToken: plain,
		TokenType:   "Bearer",
		ExpiresIn:   int(tok.ExpiresAt.Sub(now).Seconds()),
		Scope:       strings.Join(tok.Scopes, " "),
	})
}

// byUserCode loads the authorization the path names; an expired one is as
// missing as an unknown one.
func (h *DeviceHandler) byUserCode(c *gin.Context) (*models.DeviceAuthorization, error) {
	code, ok := normalizeUserCode(c.Param("user_code"))
	if !ok {
		return nil, errDeviceNotFound
	}
	auth, err := h.devices.GetByUserCode(code)
	if err := lookup(err, errDeviceNotFound.Detail); err != nil {
		return nil, err
	}
	if !h.now().Before(auth.ExpiresAt) {
		return nil, errDeviceNotFound
	}
	return auth, nil
}

func (h *DeviceHandler) Get(c *gin.Context) {
	auth, err := h.byUserCode(c)
	if err != nil {
		c.Error(err)
		return
	}
	auth.UserCode = formatUserCode(auth.UserCode)
	c.JSON(http.StatusOK, auth)
}

type decideDeviceRequest struct {
	Approve *bool `json:"approve" binding:"required"`
}

func (h *DeviceHandler) Decide(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	var req decideDeviceRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	auth, err := h.byUserCode(c)
	if err != nil {
		c.Error(err)
		return
	}
	err = h.devices.Decide(auth.ID, *req.Approve, userID, h.now())
	if errors.Is(err, repository.ErrConflict) {
		c.Error(problem.New(problem.Conflict, "the device code is no longer pending"))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func newUserCode() (string, error) {
	b := make([]byte, userCodeLength)
	limit := big.NewInt(int64(len(userCodeAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		b[i] = userCodeAlphabet[n.Int64()]
	}
	return string(b), nil
}

// normalizeUserCode accepts the code in any case, with or without the dash,
// and returns it as stored.
func normalizeUserCode(s string) (string, bool) {
	code := strings.ToUpper(strings.Replace(s, "-", "", 1))
	if len(code) != userCodeLength {
		return "", false
	}
	for _, r := range code {
		if !strings.ContainsRune(userCodeAlphabet, r) {
			return "", false
		}
	}
	return code, true
}

func formatUserCode(code string) string {
	return code[:userCodeLength/2] + "-" + code[userCodeLength/2:]
}
