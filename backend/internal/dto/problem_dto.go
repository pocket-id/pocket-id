package dto

import "github.com/pocket-id/pocket-id/backend/internal/apperror"

// ProblemDto is the RFC 9457 problem details body returned for every failed request
// Its type is always about:blank, so the member is left out and code identifies the problem instead
type ProblemDto struct {
	Title     string                `json:"title"`
	Status    int                   `json:"status"`
	Detail    string                `json:"detail"`
	Code      apperror.Code         `json:"code"`
	Errors    []apperror.FieldError `json:"errors,omitempty"`
	Details   map[string]string     `json:"details,omitempty"`
	RequestID string                `json:"request_id"`
}
