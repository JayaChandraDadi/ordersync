package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

const maximumRequestBodySize = 1 << 20 // 1 MB

func decodeJSON(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
) error {
	contentType := r.Header.Get("Content-Type")

	if contentType == "" {
		return errors.New(
			"Content-Type header must be application/json",
		)
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return errors.New(
			"Content-Type header is invalid",
		)
	}

	if mediaType != "application/json" {
		return fmt.Errorf(
			"Content-Type must be application/json, received %s",
			mediaType,
		)
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maximumRequestBodySize,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err = decoder.Decode(destination)

	if err != nil {
		var syntaxError *json.SyntaxError
		var typeError *json.UnmarshalTypeError
		var maximumBytesError *http.MaxBytesError

		switch {
		case errors.Is(err, io.EOF):
			return errors.New(
				"request body must not be empty",
			)

		case errors.As(err, &syntaxError):
			return fmt.Errorf(
				"request body contains malformed JSON near position %d",
				syntaxError.Offset,
			)

		case errors.As(err, &typeError):
			if typeError.Field != "" {
				return fmt.Errorf(
					"field %q has an invalid value type",
					typeError.Field,
				)
			}

			return errors.New(
				"request body contains an invalid value type",
			)

		case strings.HasPrefix(
			err.Error(),
			"json: unknown field ",
		):
			return err

		case errors.As(
			err,
			&maximumBytesError,
		):
			return fmt.Errorf(
				"request body must not exceed %d bytes",
				maximumBytesError.Limit,
			)

		default:
			return fmt.Errorf(
				"could not decode request body: %w",
				err,
			)
		}
	}

	err = decoder.Decode(&struct{}{})

	if !errors.Is(err, io.EOF) {
		return errors.New(
			"request body must contain only one JSON object",
		)
	}

	return nil
}

func writeJSON(
	w http.ResponseWriter,
	statusCode int,
	data any,
) error {
	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	w.WriteHeader(statusCode)

	return json.NewEncoder(w).Encode(data)
}

func writeAPIError(
	w http.ResponseWriter,
	r *http.Request,
	statusCode int,
	code string,
	message string,
	field string,
) {
	_ = writeJSON(
		w,
		statusCode,
		errorResponse{
			Error: apiError{
				Code:    code,
				Message: message,
				Field:   field,
				RequestID: requestIDFromContext(
					r.Context(),
				),
			},
		},
	)
}
