package tracing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithFrontendResource(t *testing.T) {
	// One batch claims to come from the backend, the other has no resource
	payload := `{"resourceSpans":[` +
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id"}},{"key":"service.version","value":{"stringValue":"9.9.9"}},{"key":"host.name","value":{"stringValue":"db"}}]},"scopeSpans":[{"spans":[{"traceId":"5b8efff798038103d269b633813fc60c","startTimeUnixNano":"1764432000000000001"}]}]},` +
		`{"scopeSpans":[]}` +
		`]}`

	res, err := withFrontendResource([]byte(payload), "3.2.0")
	require.NoError(t, err)

	assert.JSONEq(t, `{"resourceSpans":[`+
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id-frontend"}},{"key":"service.version","value":{"stringValue":"3.2.0"}}]},"scopeSpans":[{"spans":[{"traceId":"5b8efff798038103d269b633813fc60c","startTimeUnixNano":"1764432000000000001"}]}]},`+
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id-frontend"}},{"key":"service.version","value":{"stringValue":"3.2.0"}}]},"scopeSpans":[]}`+
		`]}`, string(res))
}

// Collectors accept the field names of the protobuf definition as well
func TestWithFrontendResourceDropsOtherSpellings(t *testing.T) {
	res, err := withFrontendResource([]byte(`{"resource_spans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id"}}]}}],"resourceSpans":[null,{"instrumentation_library_spans":[]}]}`), "3.2.0")
	require.NoError(t, err)

	assert.JSONEq(t, `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id-frontend"}},{"key":"service.version","value":{"stringValue":"3.2.0"}}]}}]}`, string(res))
}

func TestWithFrontendResourceRejectsTooManyBatches(t *testing.T) {
	payload := `{"resourceSpans":[` + strings.Repeat("{},", maxTelemetryBatches) + `{}]}`

	_, err := withFrontendResource([]byte(payload), "3.2.0")
	require.Error(t, err)
}
