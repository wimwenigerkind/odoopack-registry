package problem

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// HeaderRequestID carries the id of a request on its response.
const HeaderRequestID = "X-Request-ID"

// Code is a value of the ErrorCode enum in docs/openapi.yaml; both lists
// change together.
type Code string

const (
	MalformedRequest Code = "malformed_request"
	ValidationFailed Code = "validation_failed"
	NotFound         Code = "not_found"
	MethodNotAllowed Code = "method_not_allowed"
	Forbidden        Code = "forbidden"
	Conflict         Code = "conflict"
	PayloadTooLarge  Code = "payload_too_large"
	TooManyRequests  Code = "too_many_requests"
	InternalError    Code = "internal_error"
	Unauthorized     Code = "unauthorized"
	Unavailable      Code = "unavailable"
	// InsufficientScope is RFC 6750's name, which WWW-Authenticate repeats.
	InsufficientScope Code = "insufficient_scope"
)

var statuses = map[Code]int{
	MalformedRequest:  http.StatusBadRequest,
	ValidationFailed:  http.StatusUnprocessableEntity,
	NotFound:          http.StatusNotFound,
	MethodNotAllowed:  http.StatusMethodNotAllowed,
	Forbidden:         http.StatusForbidden,
	Conflict:          http.StatusConflict,
	PayloadTooLarge:   http.StatusRequestEntityTooLarge,
	TooManyRequests:   http.StatusTooManyRequests,
	InternalError:     http.StatusInternalServerError,
	Unauthorized:      http.StatusUnauthorized,
	Unavailable:       http.StatusServiceUnavailable,
	InsufficientScope: http.StatusForbidden,
}

// known falls back to internal_error, so a typo never puts a code on the wire
// that the contract does not list.
func (c Code) known() Code {
	if _, ok := statuses[c]; ok {
		return c
	}
	return InternalError
}

func (c Code) Status() int { return statuses[c.known()] }

// details is the Problem schema of docs/openapi.yaml. The type stays
// about:blank because no page documents the codes yet, so title is the
// status phrase as the RFC asks and code carries the meaning.
type details struct {
	Type     string       `json:"type"`
	Title    string       `json:"title"`
	Status   int          `json:"status"`
	Detail   string       `json:"detail,omitempty"`
	Instance string       `json:"instance,omitempty"`
	Code     Code         `json:"code"`
	Errors   []FieldError `json:"errors,omitempty"`
}

// Error is what a handler hands to c.Error.
type Error struct {
	Code   Code
	Detail string
	Errors []FieldError
	// Err is the cause. It is logged for a 5xx and never sent.
	Err error
}

func New(code Code, detail string) *Error {
	return &Error{Code: code, Detail: detail}
}

func Wrap(code Code, detail string, err error) *Error {
	return &Error{Code: code, Detail: detail, Err: err}
}

func (e *Error) Error() string {
	if e.Err != nil {
		return string(e.Code) + ": " + e.Err.Error()
	}
	return string(e.Code) + ": " + e.Detail
}

func (e *Error) Unwrap() error { return e.Err }

// Abort answers with the problem and stops the handler chain.
func Abort(c *gin.Context, code Code, detail string) {
	AbortError(c, New(code, detail))
}

func AbortError(c *gin.Context, e *Error) {
	code := e.Code.known()
	status := code.Status()
	// gin keeps a Content-Type that is already set instead of its JSON default.
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, details{
		Type:     "about:blank",
		Title:    http.StatusText(status),
		Status:   status,
		Detail:   e.Detail,
		Instance: c.Writer.Header().Get(HeaderRequestID),
		Code:     code,
		Errors:   e.Errors,
	})
}

// Handler answers with a problem for the last error a handler collected with
// c.Error, unless the response is already on its way.
func Handler(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		if c.Writer.Written() {
			log.WarnContext(c.Request.Context(), "error after the response was written", "errors", c.Errors.Errors())
			return
		}
		AbortError(c, Resolve(c.Request.Context(), log, c.Errors.Last().Err))
	}
}

const redirectKey = "problem.redirect"

// SetRedirect records where a browser flow returns to if it fails.
func SetRedirect(c *gin.Context, target string) {
	c.Set(redirectKey, target)
}

// RedirectHandler answers the last error of a browser flow with a redirect to
// the frontend that carries the code, since a problem body would end up in
// the tab. The detail stays in the log.
func RedirectHandler(log *slog.Logger, fallback string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		if c.Writer.Written() {
			log.WarnContext(c.Request.Context(), "error after the response was written", "errors", c.Errors.Errors())
			return
		}
		e := Resolve(c.Request.Context(), log, c.Errors.Last().Err)
		target := c.GetString(redirectKey)
		if target == "" {
			target = fallback
		}
		u, err := url.Parse(target)
		if err != nil {
			u = &url.URL{Path: fallback}
		}
		q := u.Query()
		q.Set("error", string(e.Code.known()))
		u.RawQuery = q.Encode()
		c.Redirect(http.StatusFound, u.String())
	}
}

// Resolve turns any error into the problem to answer with and logs the cause
// of a 5xx.
func Resolve(ctx context.Context, log *slog.Logger, err error) *Error {
	var (
		domain     *Error
		validation validator.ValidationErrors
		syntax     *json.SyntaxError
		wrongType  *json.UnmarshalTypeError
		tooLarge   *http.MaxBytesError
	)
	switch {
	case errors.As(err, &domain):
		if domain.Code.Status() >= http.StatusInternalServerError && domain.Err != nil {
			log.ErrorContext(ctx, "request failed", "code", domain.Code, "error", domain.Err)
		}
		return domain
	case errors.As(err, &validation):
		return &Error{Code: ValidationFailed, Detail: "the request has invalid fields", Errors: fieldErrors(validation)}
	case errors.As(err, &tooLarge):
		return New(PayloadTooLarge, "the request body is too large")
	case errors.As(err, &syntax), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return New(MalformedRequest, "the request body is not valid JSON")
	case errors.As(err, &wrongType):
		return New(MalformedRequest, "the field "+wrongType.Field+" has the wrong type")
	}
	// The cause may carry hostnames, queries or credentials.
	log.ErrorContext(ctx, "unhandled error", "error", err)
	return New(InternalError, "the server could not process the request")
}

// Recovery answers a panic with internal_error and logs it with its stack.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// The server's own way to abort a response; it must reach net/http.
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec)
			}
			log.ErrorContext(c.Request.Context(), "panic", "panic", rec, "stack", string(debug.Stack()))
			if !c.Writer.Written() {
				Abort(c, InternalError, "the server could not process the request")
			}
		}()
		c.Next()
	}
}

func NoRoute(c *gin.Context) { Abort(c, NotFound, "no route matches this path") }

func NoMethod(c *gin.Context) { Abort(c, MethodNotAllowed, "the route does not allow this method") }
