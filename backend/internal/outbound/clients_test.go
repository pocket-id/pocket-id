package outbound

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

func TestPurposeEnvVarsMatchEnvConfig(t *testing.T) {
	// Collect every env tag so a renamed field or purpose can't silently drop its allowlist
	tags := map[string]bool{}
	schema := reflect.TypeFor[common.EnvConfigSchema]()
	for field := range schema.Fields() {
		tags[strings.Split(field.Tag.Get("env"), ",")[0]] = true
	}

	for _, purpose := range AllPurposes {
		assert.True(t, tags[purpose.EnvVar()], "missing env field for %s", purpose.EnvVar())

		// Every purpose must read its own field
		config := &common.EnvConfigSchema{}
		reflect.ValueOf(config).Elem().FieldByIndex(fieldIndexForTag(t, schema, purpose.EnvVar())).SetString("marker")
		assert.Equal(t, "marker", purpose.allowlist(config))
	}
}

func fieldIndexForTag(t *testing.T, schema reflect.Type, tag string) []int {
	t.Helper()

	for field := range schema.Fields() {
		if strings.Split(field.Tag.Get("env"), ",")[0] == tag {
			return field.Index
		}
	}
	t.Fatalf("no field with env tag %s", tag)
	return nil
}

func TestNewKeepsPurposeAllowlistsSeparate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	clients, err := New(&common.EnvConfigSchema{OutboundAllowedHostsSCIM: "loopback"})
	require.NoError(t, err)

	// Opening the loopback range for SCIM must not open it for any other purpose
	for _, purpose := range AllPurposes {
		err := get(t, clients.Client(purpose), server.URL)
		_, blocked := errors.AsType[*BlockedError](err)
		if purpose == PurposeSCIM {
			require.NoError(t, err)
		} else {
			assert.True(t, blocked, "%s should be blocked, got %v", purpose, err)
		}
	}
}

func TestIconLibraryOnlyOpensItsOwnOrigin(t *testing.T) {
	iconLibrary := newTestServer(t)
	otherService := newTestServer(t)

	clients, err := New(&common.EnvConfigSchema{IconLibraryURL: iconLibrary.URL + "/icons"})
	require.NoError(t, err)

	require.NoError(t, get(t, clients.Client(PurposeClientLogo), iconLibrary.URL+"/icons/svg/app.svg"))
	_, blocked := errors.AsType[*BlockedError](get(t, clients.Client(PurposeClientLogo), otherService.URL))
	assert.True(t, blocked)
}

func TestSCIMSkipCertVerifyClient(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	clients, err := New(&common.EnvConfigSchema{OutboundAllowedHostsSCIM: "loopback"})
	require.NoError(t, err)

	// The regular client rejects the self-signed certificate, while the opt-out client accepts it
	_, isCertError := errors.AsType[*tls.CertificateVerificationError](get(t, clients.Client(PurposeSCIM), server.URL))
	assert.True(t, isCertError)
	require.NoError(t, get(t, clients.SCIMSkipCertVerifyClient(), server.URL))

	// Skipping certificate verification must keep the address check
	clients, err = New(&common.EnvConfigSchema{})
	require.NoError(t, err)
	_, blocked := errors.AsType[*BlockedError](get(t, clients.SCIMSkipCertVerifyClient(), server.URL))
	assert.True(t, blocked)
}

func TestSCIMClientsDontFollowRedirects(t *testing.T) {
	followed := false
	mux := http.NewServeMux()
	mux.HandleFunc("/Users", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/internal", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/internal", func(http.ResponseWriter, *http.Request) {
		followed = true
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	clients, err := New(&common.EnvConfigSchema{OutboundAllowedHostsSCIM: "loopback"})
	require.NoError(t, err)

	for _, client := range []*http.Client{clients.Client(PurposeSCIM), clients.SCIMSkipCertVerifyClient()} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, server.URL+"/Users", nil)
		require.NoError(t, err)
		resp, err := client.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusTemporaryRedirect, resp.StatusCode)
	}
	assert.False(t, followed)
}

func TestNewNamesTheInvalidVariable(t *testing.T) {
	_, err := New(&common.EnvConfigSchema{OutboundAllowedHostsBackchannelLogout: "10.0.0.0/99"})
	require.ErrorContains(t, err, "OUTBOUND_ALLOWED_HOSTS_BACKCHANNEL_LOGOUT")
}
