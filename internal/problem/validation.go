package problem

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// FieldCode is a value of the FieldErrorCode enum in docs/openapi.yaml.
type FieldCode string

const (
	FieldRequired      FieldCode = "required"
	FieldInvalidFormat FieldCode = "invalid_format"
	FieldTooShort      FieldCode = "too_short"
	FieldTooLong       FieldCode = "too_long"
	FieldTooSmall      FieldCode = "too_small"
	FieldTooLarge      FieldCode = "too_large"
	FieldTooFewItems   FieldCode = "too_few_items"
	FieldTooManyItems  FieldCode = "too_many_items"
	FieldDuplicate     FieldCode = "duplicate"
	FieldNotAllowed    FieldCode = "not_allowed"
)

type FieldError struct {
	Field   string    `json:"field"`
	Code    FieldCode `json:"code"`
	Message string    `json:"message"`
}

// UseJSONFieldNames makes validation errors name a field by its json (or form
// or uri) name. The validator caches struct metadata on first use, so call it
// before the first request binds anything.
func UseJSONFieldNames() {
	validate, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}
	validate.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "form", "uri"} {
			if name, _, _ := strings.Cut(f.Tag.Get(tag), ","); name != "" && name != "-" {
				return name
			}
		}
		return ""
	})
}

func fieldErrors(errs validator.ValidationErrors) []FieldError {
	out := make([]FieldError, 0, len(errs))
	for _, fe := range errs {
		code := fieldCode(fe)
		out = append(out, FieldError{Field: fieldPath(fe), Code: code, Message: fieldMessage(fe, code)})
	}
	return out
}

// fieldPath is the namespace without the root struct, so a nested failure
// reads items[0].name instead of just name.
func fieldPath(fe validator.FieldError) string {
	if _, path, ok := strings.Cut(fe.Namespace(), "."); ok {
		return path
	}
	return fe.Field()
}

func fieldCode(fe validator.FieldError) FieldCode {
	var (
		text = fe.Kind() == reflect.String
		list = fe.Kind() == reflect.Slice || fe.Kind() == reflect.Array || fe.Kind() == reflect.Map
	)

	switch fe.Tag() {
	case "required", "required_if", "required_unless", "required_with", "required_with_all",
		"required_without", "required_without_all":
		return FieldRequired
	case "min", "gte":
		switch {
		case text:
			return FieldTooShort
		case list:
			return FieldTooFewItems
		}
		return FieldTooSmall
	case "max", "lte":
		switch {
		case text:
			return FieldTooLong
		case list:
			return FieldTooManyItems
		}
		return FieldTooLarge
	case "unique":
		return FieldDuplicate
	case "oneof", "eq", "ne":
		return FieldNotAllowed
	}
	return FieldInvalidFormat
}

func fieldMessage(fe validator.FieldError, code FieldCode) string {
	switch code {
	case FieldRequired:
		return "is required"
	case FieldTooShort:
		return fmt.Sprintf("must be at least %s characters long", fe.Param())
	case FieldTooLong:
		return fmt.Sprintf("must be at most %s characters long", fe.Param())
	case FieldTooSmall:
		return fmt.Sprintf("must be at least %s", fe.Param())
	case FieldTooLarge:
		return fmt.Sprintf("must be at most %s", fe.Param())
	case FieldTooFewItems:
		return fmt.Sprintf("must contain at least %s items", fe.Param())
	case FieldTooManyItems:
		return fmt.Sprintf("must contain at most %s items", fe.Param())
	case FieldDuplicate:
		return "must not contain duplicates"
	case FieldNotAllowed:
		return "is not an allowed value"
	}
	return "is not valid"
}
