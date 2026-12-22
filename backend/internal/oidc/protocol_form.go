package oidc

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/pocket-id/fosite"
)

// parseProtocolForm parses the form of a request like Fosite does, which reads the parameters of a GET request only from its URL
func parseProtocolForm(r *http.Request) error {
	if r.Method == http.MethodGet {
		// Fosite skips malformed parameters too
		_ = r.ParseForm()
		return nil
	}

	err := r.ParseMultipartForm(1 << 20)
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return fosite.ErrInvalidRequest.WithHint("Unable to parse HTTP body, make sure to send a properly formatted form request body.").WithWrap(err)
	}
	return nil
}

// parseStoredProtocolForm also bounds the parameters, since anyone can have them stored by naming a public client
func parseStoredProtocolForm(r *http.Request) error {
	err := parseProtocolForm(r)
	if err != nil {
		return err
	}

	return validateStoredForm(r.Form)
}

func validateStoredForm(form url.Values) error {
	// The stored JSON can be six times as large as the form, because it escapes some characters
	stored, err := json.Marshal(sanitizeStoredForm(form))
	if err != nil {
		return err
	}
	if len(stored) > maxRequestParametersSize {
		return fosite.ErrInvalidRequest.WithHint("The authorization request is too large.")
	}
	return nil
}
