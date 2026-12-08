// Package apierr defines the standard response envelopes and the errors that are safe to show
// to clients.
//
//	Success: {"data": ...}
//	Error:   {"error": {"code", "message", "details", "request_id"}}
package apierr

import (
	"encoding/json"
	"net/http"
)

// Envelope is the success body.
type Envelope[T any] struct {
	Data T `json:"data"`
}

// ErrorBody is the inside of an error envelope. details and request_id are always present (null when unset).
type ErrorBody struct {
	Code      string  `json:"code"`
	Message   string  `json:"message"`
	Details   any     `json:"details"`
	RequestID *string `json:"request_id"`
}

// Error is both a Go error and the error envelope written to the client.
type Error struct {
	Body   ErrorBody `json:"error"`
	status int
}

func (e *Error) Error() string  { return e.Body.Message }
func (e *Error) GetStatus() int { return e.status }
func (e *Error) Code() string   { return e.Body.Code }

// WithRequestID returns a copy carrying the request id; the original is left unchanged.
func (e *Error) WithRequestID(id string) *Error {
	c := *e
	if id != "" {
		c.Body.RequestID = &id
	}
	return &c
}

// New builds an error. details may be nil.
func New(status int, code, message string, details any) *Error {
	return &Error{status: status, Body: ErrorBody{Code: code, Message: message, Details: details}}
}

func NotFound(message string) *Error {
	if message == "" {
		message = "The requested resource was not found."
	}
	return New(http.StatusNotFound, "not_found", message, nil)
}

func ServiceUnavailable(message string, details any) *Error {
	if message == "" {
		message = "The service is temporarily unavailable."
	}
	return New(http.StatusServiceUnavailable, "service_unavailable", message, details)
}

func DatabaseNotConfigured() *Error {
	return New(http.StatusServiceUnavailable, "database_not_configured", "The database is not configured.", nil)
}

func DatabaseUnavailable() *Error {
	return New(http.StatusServiceUnavailable, "database_unavailable", "The database is unavailable.", nil)
}

func Internal() *Error {
	return New(http.StatusInternalServerError, "internal_error", "An unexpected error occurred.", nil)
}

// HTTPCodes maps plain HTTP failures to error codes.
var HTTPCodes = map[int]string{
	400: "bad_request",
	401: "unauthorized",
	403: "forbidden",
	404: "not_found",
	405: "method_not_allowed",
	406: "not_acceptable",
	409: "conflict",
	413: "payload_too_large",
	415: "unsupported_media_type",
	422: "validation_error",
	429: "rate_limited",
	500: "internal_error",
	503: "service_unavailable",
}

// CodeFor returns the error code for an HTTP status.
func CodeFor(status int) string {
	if code, ok := HTTPCodes[status]; ok {
		return code
	}
	return "http_error"
}

// Write sends e as JSON with the given request id.
func Write(w http.ResponseWriter, e *Error, requestID string) {
	body, err := json.Marshal(e.WithRequestID(requestID))
	if err != nil {
		body = []byte(`{"error":{"code":"internal_error","message":"An unexpected error occurred.","details":null,"request_id":null}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.status)
	_, _ = w.Write(body)
}
