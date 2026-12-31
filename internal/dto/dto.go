package dto

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

type ToModel[M any] interface {
	ToModel() *M
}

// Validatable marks DTOs that need cross-field validation, e.g. protocol-dependent required fields.
type Validatable interface {
	Validate() error
}

type ValidationError struct {
	MissingFields []string `json:"missing_fields"`
	Message       string   `json:"-"`
}

func (e ValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("missing required fields: %s", strings.Join(e.MissingFields, ", "))
}

var ErrUnsupportedMediaType = errors.New("Content-Type must be application/json")

func BindAndMap[D ToModel[M], M any](ctx *gin.Context) (*M, error) {
	if mediaType, _, err := mime.ParseMediaType(ctx.GetHeader("Content-Type")); err != nil || mediaType != "application/json" {
		return nil, ErrUnsupportedMediaType
	}

	var dto D
	if ctx.Request.Body == nil {
		return nil, ValidationError{Message: "JSON request body is required"}
	}
	decoder := jsontext.NewDecoder(ctx.Request.Body, jsonv1.DefaultOptionsV1())
	if err := jsonv2.UnmarshalDecode(decoder, &dto); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ValidationError{Message: "JSON request body is required"}
		}
		return nil, ValidationError{Message: "invalid JSON request"}
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, ValidationError{Message: "invalid JSON request"}
	}
	if err := binding.Validator.ValidateStruct(&dto); err != nil {
		return nil, validationError(err)
	}

	if v, ok := any(&dto).(Validatable); ok {
		if err := v.Validate(); err != nil {
			return nil, err
		}
	}

	return dto.ToModel(), nil
}

func validationError(err error) ValidationError {
	fields, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok || len(fields) == 0 {
		return ValidationError{Message: "invalid request fields"}
	}
	missingFields := make([]string, 0, len(fields))
	for _, field := range fields {
		if field.Tag() == "required" {
			missingFields = append(missingFields, field.Field())
		}
	}
	if len(missingFields) > 0 {
		return ValidationError{MissingFields: missingFields}
	}
	return ValidationError{Message: "invalid value for " + fields[0].Field()}
}
