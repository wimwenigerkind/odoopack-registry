package problem

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// The ErrorCode values of docs/openapi.yaml; both lists change together.
const (
	MalformedRequest = "malformed_request"
	NotFound         = "not_found"
	Conflict         = "conflict"
	InternalError    = "internal_error"
	Unauthorized     = "unauthorized"
	Unavailable      = "unavailable"
	// InsufficientScope is RFC 6750's name, which WWW-Authenticate repeats.
	InsufficientScope = "insufficient_scope"
)

// details is the Problem schema of docs/openapi.yaml. The type stays
// about:blank because no page documents the codes yet, so title is the
// status phrase as the RFC asks and code carries the meaning.
type details struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	Code   string `json:"code"`
}

// Write answers with application/problem+json.
func Write(c *gin.Context, status int, code, detail string) {
	// gin keeps a Content-Type that is already set instead of its JSON default.
	c.Header("Content-Type", "application/problem+json")
	c.JSON(status, details{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   code,
	})
}

// Abort writes the problem and stops the handler chain.
func Abort(c *gin.Context, status int, code, detail string) {
	Write(c, status, code, detail)
	c.Abort()
}
