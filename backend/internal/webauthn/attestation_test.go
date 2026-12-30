package webauthn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/go-webauthn/webauthn/metadata/providers/memory"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestVerifyRegistrationAttestation(t *testing.T) {
	authenticator := newTestAuthenticator(t)
	certifiedL1 := []metadata.StatusReport{{Status: metadata.FidoCertifiedL1}}
	tomorrow := time.Now().Add(24 * time.Hour)

	tests := []struct {
		name         string
		attestation  appconfig.AppConfigValue
		format       string
		listedAAGUID uuid.UUID
		// listedRoot defaults to the test authenticator's root
		listedRoot *x509.Certificate
		reports    []metadata.StatusReport
		wantCode   apperror.Code
		// wantVerified is only checked when the registration succeeds
		wantVerified bool
	}{
		{
			name:         "not required accepts a passkey without attestation",
			attestation:  "none",
			format:       "none",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
		},
		{
			name:         "accepts a listed authenticator at the required level",
			attestation:  "l1",
			format:       "packed",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
			wantVerified: true,
		},
		{
			name:         "rejects a U2F attestation because it doesn't sign the model",
			attestation:  "l1",
			format:       "fido-u2f",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects a compound attestation because it can consist of U2F ones",
			attestation:  "l1",
			format:       "compound",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects a passkey without attestation",
			attestation:  "verified",
			format:       "none",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
			wantCode:     apperror.CodePasskeyAttestationRequired,
		},
		{
			name:         "rejects an authenticator the metadata doesn't list",
			attestation:  "verified",
			format:       "packed",
			listedAAGUID: uuid.New(),
			reports:      certifiedL1,
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects an authenticator below the required level",
			attestation:  "l2",
			format:       "packed",
			listedAAGUID: authenticator.aaguid,
			reports:      certifiedL1,
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects a listed AAGUID whose certificate doesn't chain to the listed roots",
			attestation:  "verified",
			format:       "packed",
			listedAAGUID: authenticator.aaguid,
			listedRoot:   newTestAuthenticator(t).root,
			reports:      certifiedL1,
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects a revoked authenticator",
			attestation:  "verified",
			format:       "packed",
			listedAAGUID: authenticator.aaguid,
			reports:      []metadata.StatusReport{{Status: metadata.FidoCertifiedL2}, {Status: metadata.Revoked}},
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
		{
			name:         "rejects a certification that only takes effect later",
			attestation:  "l2",
			format:       "packed",
			listedAAGUID: authenticator.aaguid,
			reports:      []metadata.StatusReport{{Status: metadata.FidoCertifiedL1}, {Status: metadata.FidoCertifiedL2, EffectiveDate: &tomorrow}},
			wantCode:     apperror.CodeAuthenticatorNotCertified,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			waitForBackgroundWork(t)
			user := model.User{ID: "attested-user", Username: "attested-user"}
			require.NoError(t, db.Create(&user).Error)

			service, err := newService(Dependencies{DB: db, AppURL: "https://example.com", AuditLog: noopAuditLogger{}})
			require.NoError(t, err)

			// The metadata lists one authenticator model, by default with the test authenticator's root
			listedRoot := authenticator.root
			if tc.listedRoot != nil {
				listedRoot = tc.listedRoot
			}
			provider, err := memory.New(memory.WithMetadata(map[uuid.UUID]*metadata.Entry{
				tc.listedAAGUID: {
					AaGUID: tc.listedAAGUID,
					MetadataStatement: metadata.Statement{
						AttestationTypes:            metadata.AuthenticatorAttestationTypes{metadata.BasicFull},
						AttestationRootCertificates: []*x509.Certificate{listedRoot},
					},
					StatusReports: tc.reports,
				},
			}))
			require.NoError(t, err)
			service.attestationMetadata = &attestationMetadata{db: db, loaded: provider}

			dbConfig := &appconfig.AppConfigModel{
				AppName:                         "Pocket ID",
				WebauthnUserVerification:        "required",
				WebauthnAllowSyncedPasskeys:     "true",
				WebauthnAuthenticatorAttachment: "any",
				WebauthnAttestation:             tc.attestation,
			}
			registration, err := service.BeginRegistration(t.Context(), dbConfig, authz.Principal{UserID: user.ID})
			require.NoError(t, err)

			response := authenticator.registrationResponse(t, registration.Response.Challenge, tc.format)
			credential, err := service.VerifyRegistration(t.Context(), dbConfig, registration.SessionID, authz.Principal{UserID: user.ID}, response, "", "127.0.0.1", "")

			if tc.wantCode != "" {
				require.Error(t, err)
				assert.True(t, apperror.IsCode(err, tc.wantCode), "unexpected error: %v", err)

				var count int64
				require.NoError(t, db.Model(&WebauthnCredential{}).Count(&count).Error)
				assert.Zero(t, count)
				return
			}
			require.NoError(t, err)

			var stored WebauthnCredential
			require.NoError(t, db.First(&stored, "id = ?", credential.ID).Error)
			assert.Equal(t, tc.wantVerified, stored.AttestationVerified)
		})
	}
}

func TestVerifyAttestationAcceptsUnlistedHardwareRootedFormats(t *testing.T) {
	service, err := newService(Dependencies{AppURL: "https://example.com"})
	require.NoError(t, err)
	provider, err := memory.New(memory.WithMetadata(map[uuid.UUID]*metadata.Entry{}))
	require.NoError(t, err)

	// go-webauthn has already chained this attestation to Google's hardware roots, which a test can't sign for
	credential := &gowebauthn.Credential{
		AttestationType:   string(metadata.BasicFull),
		AttestationFormat: string(protocol.AttestationFormatAndroidKey),
		Authenticator:     gowebauthn.Authenticator{AAGUID: slices.Repeat([]byte{0xab}, 16)},
	}

	require.NoError(t, service.verifyAttestation(t.Context(), provider, credential, ""))

	err = service.verifyAttestation(t.Context(), provider, credential, metadata.FidoCertifiedL1)
	assert.True(t, apperror.IsCode(err, apperror.CodeAuthenticatorNotCertified), "a certification level needs a metadata entry: %v", err)
}

// noopAuditLogger only implements the audit event a registration writes
type noopAuditLogger struct{ AuditLogger }

func (noopAuditLogger) Create(context.Context, auditlogs.Event, string, string, string, auditlogs.Data, *gorm.DB) (auditlogs.AuditLog, bool) {
	return auditlogs.AuditLog{}, true
}

// waitForBackgroundWork makes the test wait for the FIDO metadata preload that BeginRegistration starts, because the preload queries the test database and logs to a test that may have ended
// Call it after creating the test database, so the wait runs before the database's own cleanup
func waitForBackgroundWork(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		// The test's context is already canceled when cleanups run
		assert.NoError(t, background.Wait(context.Background()))
	})
}

// testAuthenticator fabricates registration responses with a packed attestation, signed by an attestation certificate from its own root
type testAuthenticator struct {
	aaguid  uuid.UUID
	root    *x509.Certificate
	attCert []byte
	attKey  *ecdsa.PrivateKey
}

func newTestAuthenticator(t *testing.T) testAuthenticator {
	t.Helper()

	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test Attestation Root"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey)
	require.NoError(t, err)
	root, err := x509.ParseCertificate(rootDER)
	require.NoError(t, err)

	// Packed attestation requires these subject fields on the attestation certificate
	attKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	attTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject: pkix.Name{
			Country:            []string{"DE"},
			Organization:       []string{"Pocket ID"},
			OrganizationalUnit: []string{"Authenticator Attestation"},
			CommonName:         "Test Authenticator",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
	}
	attCert, err := x509.CreateCertificate(rand.Reader, attTemplate, root, &attKey.PublicKey, rootKey)
	require.NoError(t, err)

	return testAuthenticator{aaguid: uuid.New(), root: root, attCert: attCert, attKey: attKey}
}

// registrationResponse answers the challenge with a new credential, attested in the given format
// It includes the unrequested hmacCreateSecret output that Firefox on Windows adds for security keys
func (a testAuthenticator) registrationResponse(t *testing.T, challenge protocol.URLEncodedBase64, format string) *protocol.ParsedCredentialCreationData {
	t.Helper()

	// Build the authenticator data with a new ES256 credential, user presence and user verification
	credentialKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	publicKey, err := credentialKey.PublicKey.ECDH()
	require.NoError(t, err)
	point := publicKey.Bytes()
	coseKey, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		KeyType:   int64(webauthncose.EllipticKey),
		Algorithm: int64(webauthncose.AlgES256),
		Curve:     int64(webauthncose.P256),
		XCoord:    point[1:33],
		YCoord:    point[33:],
	})
	require.NoError(t, err)
	credentialUUID := uuid.New()
	credentialID := credentialUUID[:]
	rpIDHash := sha256.Sum256([]byte("example.com"))
	authData := slices.Concat(rpIDHash[:], []byte{0x45, 0, 0, 0, 0}, a.aaguid[:], []byte{0, 16}, credentialID, coseKey)

	clientDataJSON, err := json.Marshal(map[string]string{
		"type":      "webauthn.create",
		"challenge": base64.RawURLEncoding.EncodeToString(challenge),
		"origin":    "https://example.com",
	})
	require.NoError(t, err)

	// Sign what the format covers with the attestation key, which in U2F leaves out the AAGUID
	clientDataHash := sha256.Sum256(clientDataJSON)
	var attStmt any = map[string]any{}
	switch format {
	case "packed":
		digest := sha256.Sum256(slices.Concat(authData, clientDataHash[:]))
		sig, err := ecdsa.SignASN1(rand.Reader, a.attKey, digest[:])
		require.NoError(t, err)
		attStmt = map[string]any{"alg": int64(webauthncose.AlgES256), "sig": sig, "x5c": [][]byte{a.attCert}}
	case "fido-u2f", "compound":
		digest := sha256.Sum256(slices.Concat([]byte{0}, rpIDHash[:], clientDataHash[:], credentialID, point))
		sig, err := ecdsa.SignASN1(rand.Reader, a.attKey, digest[:])
		require.NoError(t, err)
		attStmt = map[string]any{"sig": sig, "x5c": [][]byte{a.attCert}}
		if format == "compound" {
			statement := map[string]any{"fmt": "fido-u2f", "attStmt": attStmt}
			attStmt = []any{statement, statement}
		}
	}
	attestationObject, err := webauthncbor.Marshal(map[string]any{"fmt": format, "attStmt": attStmt, "authData": authData})
	require.NoError(t, err)

	encode := base64.RawURLEncoding.EncodeToString
	body, err := json.Marshal(map[string]any{
		"id":                      encode(credentialID),
		"rawId":                   encode(credentialID),
		"type":                    "public-key",
		"authenticatorAttachment": "cross-platform",
		"clientExtensionResults":  map[string]any{"hmacCreateSecret": true},
		"response": map[string]any{
			"clientDataJSON":    encode(clientDataJSON),
			"attestationObject": encode(attestationObject),
			"transports":        []string{"usb"},
		},
	})
	require.NoError(t, err)

	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	require.NoError(t, err)
	return parsed
}
