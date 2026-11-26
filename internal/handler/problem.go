package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
)

const (
	codeMalformedRequest = problem.MalformedRequest
	codeNotFound         = problem.NotFound
	codeConflict         = problem.Conflict
	codeInternalError    = problem.InternalError
)

// writeProblem is the only error format of the /registry/v1 routes; the
// /api/v1 routes of the frontend still send {"error": ...}.
func writeProblem(c *gin.Context, status int, code, detail string) {
	problem.Write(c, status, code, detail)
}
