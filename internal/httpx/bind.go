package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
)

// FieldError names one invalid field and what is wrong with it.
type FieldError struct {
	Name   string   `json:"name"`
	Errors []string `json:"errors"`
}

// Validator adapts go-playground/validator to echo.Validator. Field names in
// errors come from the json/query/param tag, so clients see their own keys;
// embedded structs (e.g. PageQuery) add no path segment.
type Validator struct {
	v *validator.Validate
}

// NewValidator returns a Validator ready to register on Echo.
func NewValidator() *Validator {
	v := validator.New(validator.WithRequiredStructEnabled(), validator.WithTagNameFuncBlankOmit())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "query", "param", "form"} {
			name, _, _ := strings.Cut(f.Tag.Get(tag), ",")
			if name != "" && name != "-" {
				return name
			}
		}
		if f.Anonymous {
			return ""
		}
		return f.Name
	})
	return &Validator{v: v}
}

// Validate implements echo.Validator.
func (cv *Validator) Validate(i any) error {
	if err := cv.v.Struct(i); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	return nil
}

// Bind decodes the request (path, query, body) into T and validates it.
// Decode failures are 400 BAD_REQUEST; rule failures are 400 VALIDATION_ERROR
// with one FieldError per field.
func Bind[T any](c *echo.Context) (T, error) {
	var req T
	if err := c.Bind(&req); err != nil {
		return req, BadRequest("Malformed request").WithCause(err)
	}
	if err := c.Validate(&req); err != nil {
		if verrs, ok := errors.AsType[validator.ValidationErrors](err); ok {
			return req, NewError(http.StatusBadRequest, CodeValidation, "Validation failed").WithDetails(fieldErrors(verrs)).WithCause(err)
		}
		return req, fmt.Errorf("bind: %w", err)
	}
	return req, nil
}

func fieldErrors(verrs validator.ValidationErrors) []FieldError {
	out := make([]FieldError, 0, len(verrs))
	index := map[string]int{}
	for _, fe := range verrs {
		name := fe.Namespace()
		if _, rest, ok := strings.Cut(name, "."); ok {
			name = rest // Drop the root struct name.
		}
		msg := ruleMessage(fe)
		if i, ok := index[name]; ok {
			out[i].Errors = append(out[i].Errors, msg)
			continue
		}
		index[name] = len(out)
		out = append(out, FieldError{Name: name, Errors: []string{msg}})
	}
	return out
}

func ruleMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email"
	case "uuid", "uuid4", "uuid7":
		return "must be a valid UUID"
	case "min":
		return "must be at least " + fe.Param()
	case "max":
		return "must be at most " + fe.Param()
	case "len":
		return "must have length " + fe.Param()
	case "oneof":
		return "must be one of: " + fe.Param()
	default:
		if fe.Param() != "" {
			return fmt.Sprintf("failed %s=%s", fe.Tag(), fe.Param())
		}
		return "failed " + fe.Tag()
	}
}
