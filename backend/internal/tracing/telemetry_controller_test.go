package tracing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithServiceVersion(t *testing.T) {
	// One batch claims another version, the other has no resource
	payload := `{"resourceSpans":[` +
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id-frontend"}},{"key":"service.version","value":{"stringValue":"9.9.9"}}]},"scopeSpans":[{"spans":[{"traceId":"5b8efff798038103d269b633813fc60c","startTimeUnixNano":"1764432000000000001"}]}]},` +
		`{"scopeSpans":[]}` +
		`]}`

	res, err := withServiceVersion([]byte(payload), "3.2.0")
	require.NoError(t, err)

	assert.JSONEq(t, `{"resourceSpans":[`+
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"pocket-id-frontend"}},{"key":"service.version","value":{"stringValue":"3.2.0"}}]},"scopeSpans":[{"spans":[{"traceId":"5b8efff798038103d269b633813fc60c","startTimeUnixNano":"1764432000000000001"}]}]},`+
		`{"resource":{"attributes":[{"key":"service.version","value":{"stringValue":"3.2.0"}}]},"scopeSpans":[]}`+
		`]}`, string(res))
}

func TestWithServiceVersionRejectsTooManyBatches(t *testing.T) {
	payload := `{"resourceSpans":[` + strings.Repeat("{},", maxTelemetryBatches) + `{}]}`

	_, err := withServiceVersion([]byte(payload), "3.2.0")
	require.Error(t, err)
}
