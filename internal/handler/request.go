package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

func pathID(c *gin.Context, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(param))
	if err != nil {
		return uuid.Nil, problem.New(problem.MalformedRequest, "invalid "+param)
	}
	return id, nil
}

// bindJSON leaves the errors problem.Resolve knows to it; anything else, like
// a malformed uuid, is the client's fault and no 500.
func bindJSON(c *gin.Context, v any) error {
	err := c.ShouldBindJSON(v)
	var (
		validation validator.ValidationErrors
		syntax     *json.SyntaxError
		wrongType  *json.UnmarshalTypeError
		tooLarge   *http.MaxBytesError
	)
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.As(err, &validation) || errors.As(err, &syntax) || errors.As(err, &wrongType) || errors.As(err, &tooLarge) {
		return err
	}
	return problem.Wrap(problem.MalformedRequest, "the request body has an invalid value", err)
}

func currentUser(c *gin.Context) (uuid.UUID, error) {
	id, ok := middleware.CurrentUserID(c)
	if !ok {
		return uuid.Nil, problem.New(problem.Unauthorized, "not authenticated")
	}
	return id, nil
}

// lookup turns the error of a repository lookup into 404 or 500.
func lookup(err error, notFound string) error {
	if errors.Is(err, repository.ErrNotFound) {
		return problem.New(problem.NotFound, notFound)
	}
	if err != nil {
		return internal(err)
	}
	return nil
}

func internal(err error) error {
	return problem.Wrap(problem.InternalError, "internal error", err)
}
