package webauthn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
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
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

const (
	currentDomain  = "example.com"
	previousDomain = "previous.example.org"
)

func TestSignInWithPasskeyOfThePreviousDomain(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := createMoveUser(t, db, "mover")
	passkey := createTestPasskey(t, db, user.ID, previousDomain)
	moving := newMoveService(t, db, previousDomain, nil)

	// The browser is asked for a passkey of the previous domain, and the server asks the user to replace it
	login, err := moving.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, true)
	require.NoError(t, err)
	assert.Equal(t, previousDomain, login.Response.RelyingPartyID)
	outdatedID, err := finishTestLogin(t, moving, login, passkey, previousDomain, "https://"+currentDomain)
	require.NoError(t, err)
	assert.Equal(t, passkey.stored.ID, outdatedID)

	// It only counts at the current address, so a page on the previous domain can't collect a usable response
	login, err = moving.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, true)
	require.NoError(t, err)
	_, err = finishTestLogin(t, moving, login, passkey, previousDomain, "https://"+previousDomain)
	require.True(t, apperror.IsCode(err, apperror.CodeWebAuthnAuthenticationFailed), err)

	// A replaced passkey still signs in, without asking again
	require.NoError(t, db.Model(&passkey.stored).Update("replaced", true).Error)
	login, err = moving.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, true)
	require.NoError(t, err)
	outdatedID, err = finishTestLogin(t, moving, login, passkey, previousDomain, "https://"+currentDomain)
	require.NoError(t, err)
	assert.Empty(t, outdatedID)

	// Once the move is finished, the server neither asks for it nor accepts it
	moved := newMoveService(t, db, "", nil)
	_, err = moved.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, true)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	login, err = moved.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, false)
	require.NoError(t, err)
	_, err = finishTestLogin(t, moved, login, passkey, previousDomain, "https://"+currentDomain)
	require.True(t, apperror.IsCode(err, apperror.CodeWebAuthnAuthenticationFailed), err)
}

func TestSignInOnlyMatchesPasskeysOfTheSignedDomain(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := createMoveUser(t, db, "mover")
	service := newMoveService(t, db, previousDomain, nil)

	for stored, signed := range map[string]string{currentDomain: previousDomain, previousDomain: currentDomain} {
		passkey := createTestPasskey(t, db, user.ID, stored)
		login, err := service.BeginLogin(t.Context(), &appconfig.AppConfigModel{}, signed == previousDomain)
		require.NoError(t, err)

		_, err = finishTestLogin(t, service, login, passkey, signed, "https://"+currentDomain)
		require.True(t, apperror.IsCode(err, apperror.CodeWebAuthnAuthenticationFailed), err)
	}
}

func TestRegistrationReplacesOnlyOwnPasskeyOfThePreviousDomain(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := createMoveUser(t, db, "mover")
	other := createMoveUser(t, db, "other")
	service := newMoveService(t, db, previousDomain, nil)
	authenticator := newTestAuthenticator(t)
	dbConfig := &appconfig.AppConfigModel{
		AppName:                         "Pocket ID",
		WebauthnUserVerification:        "required",
		WebauthnAllowSyncedPasskeys:     "true",
		WebauthnAuthenticatorAttachment: "any",
		WebauthnAttestation:             "none",
	}

	tests := []struct {
		name         string
		passkey      testPasskey
		wantReplaced bool
	}{
		{name: "own passkey of the previous domain", passkey: createTestPasskey(t, db, user.ID, previousDomain), wantReplaced: true},
		{name: "own passkey of the current domain", passkey: createTestPasskey(t, db, user.ID, currentDomain)},
		{name: "passkey of another user", passkey: createTestPasskey(t, db, other.ID, previousDomain)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			registration, err := service.BeginRegistration(t.Context(), dbConfig, authz.Principal{UserID: user.ID})
			require.NoError(t, err)
			assert.Equal(t, currentDomain, registration.Response.RelyingParty.ID)

			response := authenticator.registrationResponse(t, registration.Response.Challenge, "none")
			created, err := service.VerifyRegistration(t.Context(), dbConfig, registration.SessionID, authz.Principal{UserID: user.ID}, response, tc.passkey.stored.ID, "127.0.0.1", "")
			require.NoError(t, err)
			assert.Equal(t, currentDomain, created.RPID)

			var stored WebauthnCredential
			require.NoError(t, db.First(&stored, "id = ?", tc.passkey.stored.ID).Error)
			assert.Equal(t, tc.wantReplaced, stored.Replaced)
		})
	}
}

func TestDeletingTheLastNewPasskeyAsksToReplaceTheOldOneAgain(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		user := createMoveUser(t, db, "mover")
		old := createTestPasskey(t, db, user.ID, previousDomain)
		require.NoError(t, db.Model(&old.stored).Update("replaced", true).Error)
		first := createTestPasskey(t, db, user.ID, currentDomain)
		second := createTestPasskey(t, db, user.ID, currentDomain)
		service := newMoveService(t, db, previousDomain, nil)

		replaced := func() bool {
			var stored WebauthnCredential
			require.NoError(t, db.First(&stored, "id = ?", old.stored.ID).Error)
			return stored.Replaced
		}

		// Another passkey of the current domain is left
		require.NoError(t, service.DeleteCredential(t.Context(), user.ID, first.stored.ID, auditlogs.Origin{}))
		assert.True(t, replaced())

		require.NoError(t, service.DeleteCredential(t.Context(), user.ID, second.stored.ID, auditlogs.Origin{}))
		assert.False(t, replaced())
	})
}

func TestListCredentialsHidesPasskeysThatCannotSignIn(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := createMoveUser(t, db, "mover")
	current := createTestPasskey(t, db, user.ID, currentDomain)
	previous := createTestPasskey(t, db, user.ID, previousDomain)

	outdated := func(service *Service) map[string]bool {
		credentials, err := service.ListCredentials(t.Context(), user.ID)
		require.NoError(t, err)
		result := make(map[string]bool, len(credentials))
		for _, credential := range credentials {
			result[credential.ID] = credential.Outdated
		}
		return result
	}

	assert.Equal(t, map[string]bool{current.stored.ID: false, previous.stored.ID: true}, outdated(newMoveService(t, db, previousDomain, nil)))
	assert.Equal(t, map[string]bool{current.stored.ID: false}, outdated(newMoveService(t, db, "", nil)))
}

func TestDomainMoveProgressAndCleanup(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	remaining := createMoveUser(t, db, "remaining")
	createTestPasskey(t, db, remaining.ID, previousDomain)
	createTestPasskey(t, db, remaining.ID, previousDomain)
	moved := createMoveUser(t, db, "moved")
	createTestPasskey(t, db, moved.ID, previousDomain)
	kept := createTestPasskey(t, db, moved.ID, currentDomain)
	disabled := createMoveUser(t, db, "disabled")
	require.NoError(t, db.Model(&disabled).Update("disabled", true).Error)
	createTestPasskey(t, db, disabled.ID, previousDomain)
	createMoveUser(t, db, "without-passkeys")
	// An older replica stores this one during a rolling upgrade
	unassigned := createTestPasskey(t, db, remaining.ID, "")

	audit := &moveAuditLogger{}
	moving := newMoveService(t, db, previousDomain, audit)
	progress, err := moving.GetDomainMove(t.Context())
	require.NoError(t, err)
	assert.Equal(t, domainMoveDto{PreviousDomain: previousDomain, UsersAffected: 2, UsersRemaining: 1, OutdatedPasskeys: 4}, progress)

	// The passkeys are still in use while the move is going on
	err = moving.DeleteOutdatedPasskeys(t.Context(), auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	finished := newMoveService(t, db, "", audit)
	require.NoError(t, finished.DeleteOutdatedPasskeys(t.Context(), auditlogs.Origin{}))
	assert.ElementsMatch(t, []string{remaining.ID, remaining.ID, moved.ID, disabled.ID}, audit.removedFrom)

	var left []string
	require.NoError(t, db.Model(&WebauthnCredential{}).Pluck("id", &left).Error)
	assert.ElementsMatch(t, []string{kept.stored.ID, unassigned.stored.ID}, left)
}

func TestListRemainingUsersPutsThoseWithoutEmailFirst(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		service := newMoveService(t, db, previousDomain, nil)
		for _, name := range []string{"anna", "Ben", "carla"} {
			user := model.User{Username: name, DisplayName: name}
			if name != "carla" {
				user.Email = new(name + "@example.com")
			}
			require.NoError(t, db.Create(&user).Error)
			createTestPasskey(t, db, user.ID, previousDomain)
		}

		list := func(search string) []string {
			users, _, err := service.ListRemainingUsers(t.Context(), search, utils.ListRequestOptions{})
			require.NoError(t, err)
			names := make([]string, len(users))
			for i, user := range users {
				names[i] = user.DisplayName
			}
			return names
		}
		assert.Equal(t, []string{"carla", "anna", "Ben"}, list(""))
		assert.Equal(t, []string{"Ben"}, list("ben@"))
		// A wildcard is searched for like any other character
		assert.Empty(t, list("b_n"))
	})
}

func TestRemindRemainingUsers(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newMoveService(t, db, previousDomain, nil)
	emails := &moveEmailSender{}
	service.emailSender = emails
	dbConfig := &appconfig.AppConfigModel{}

	addUser := func(username, email string, rpIDs ...string) {
		user := createMoveUser(t, db, username)
		if email != "" {
			require.NoError(t, db.Model(&user).Update("email", email).Error)
		}
		for _, rpID := range rpIDs {
			createTestPasskey(t, db, user.ID, rpID)
		}
	}
	addUser("moved", "moved@example.com", previousDomain, currentDomain)
	addUser("without-email", "", previousDomain)

	// Nobody who is left can be reached
	err := service.RemindRemainingUsers(t.Context(), dbConfig)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	// A mail server that refuses everything is reported and leaves no reminder behind
	addUser("first", "first@example.com", previousDomain)
	addUser("second", "second@example.com", previousDomain)
	emails.failFor = []string{"first@example.com", "second@example.com"}
	require.Error(t, service.RemindRemainingUsers(t.Context(), dbConfig))
	progress, err := service.GetDomainMove(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(2), progress.UsersRemindable)
	assert.Nil(t, progress.RemindedAt)

	// A single refused address doesn't keep the others from being reminded
	// The second one may be a stranger's, so the email to it leaves out the name that the user chose
	emails.failFor = []string{"first@example.com"}
	require.NoError(t, db.Model(&model.User{}).Where("username = ?", "second").Update("email_unconfirmed", true).Error)
	require.NoError(t, service.RemindRemainingUsers(t.Context(), dbConfig))
	require.NoError(t, background.Wait(t.Context()))
	assert.Equal(t, []string{"second@example.com"}, emails.sentTo)
	assert.Equal(t, []string{""}, emails.names)
	progress, err = service.GetDomainMove(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, progress.RemindedAt)

	// A second click doesn't email everyone again
	err = service.RemindRemainingUsers(t.Context(), dbConfig)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	require.NoError(t, background.Wait(t.Context()))
	assert.Equal(t, []string{"second@example.com"}, emails.sentTo)
}

func TestDomainMoveStateBelongsToOneMove(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	appsUpdated := func(service *Service) bool {
		progress, err := service.GetDomainMove(t.Context())
		require.NoError(t, err)
		return progress.AppsUpdated
	}

	first := newMoveService(t, db, previousDomain, nil)
	require.NoError(t, first.SetAppsUpdated(t.Context(), true))
	assert.True(t, appsUpdated(first))

	// The next move starts over
	second := newMoveService(t, db, "another.example.net", nil)
	assert.False(t, appsUpdated(second))
	require.NoError(t, second.SetAppsUpdated(t.Context(), true))
	assert.True(t, appsUpdated(second))

	// Deleting the old passkeys ends it, so a later move from the same domain starts over too
	finished := newMoveService(t, db, "", nil)
	require.NoError(t, finished.DeleteOutdatedPasskeys(t.Context(), auditlogs.Origin{}))
	assert.False(t, appsUpdated(second))
}

func TestStartupAssignsTheDomainOfExistingPasskeys(t *testing.T) {
	for previous, want := range map[string]string{"": currentDomain, previousDomain: previousDomain} {
		t.Run(want, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			user := createMoveUser(t, db, "existing")
			existing := createTestPasskey(t, db, user.ID, "")
			known := createTestPasskey(t, db, user.ID, "known.example.net")

			_, err := New(Dependencies{DB: db, AppURL: "https://" + currentDomain, PreviousRPID: previous, CronJobsDisabled: true})
			require.NoError(t, err)

			var rpIDs []string
			require.NoError(t, db.Model(&WebauthnCredential{}).Where("id IN ?", []string{existing.stored.ID, known.stored.ID}).Order("rp_id = 'known.example.net'").Pluck("rp_id", &rpIDs).Error)
			assert.Equal(t, []string{want, "known.example.net"}, rpIDs)
		})
	}
}

type testPasskey struct {
	stored WebauthnCredential
	key    *ecdsa.PrivateKey
}

type moveSessionStore struct{ SessionStore }

func (moveSessionStore) Create(context.Context, string, string, string, string, time.Duration, bool, bool) (string, error) {
	return "session-token", nil
}

// moveAuditLogger implements the audit events of a sign-in and remembers whose passkeys were removed
type moveAuditLogger struct {
	noopAuditLogger
	removedFrom []string
}

func (*moveAuditLogger) CreateSignIn(context.Context, auditlogs.Event, string, string, string, string, *gorm.DB) auditlogs.SignInResult {
	return auditlogs.SignInResult{Created: true}
}

func (*moveAuditLogger) SendSignInNotification(context.Context, auditlogs.SignInResult) {}

func (l *moveAuditLogger) Record(_ context.Context, _ auditlogs.Event, _ auditlogs.Origin, userID string, _ auditlogs.Data, _ *gorm.DB) {
	l.removedFrom = append(l.removedFrom, userID)
}

// moveEmailSender remembers who was reminded, and fails for the listed addresses
type moveEmailSender struct {
	failFor []string
	sentTo  []string
	names   []string
}

func (s *moveEmailSender) SendPasskeyMoveReminder(_ context.Context, _ *appconfig.AppConfigModel, fullName, userEmail string, _ *string, _, _ string) error {
	if slices.Contains(s.failFor, userEmail) {
		return errors.New("the mail server refused the email")
	}
	s.sentTo = append(s.sentTo, userEmail)
	s.names = append(s.names, fullName)
	return nil
}

func newMoveService(t *testing.T, db *gorm.DB, previousRPID string, audit AuditLogger) *Service {
	t.Helper()
	if audit == nil {
		audit = &moveAuditLogger{}
	}
	service, err := newService(Dependencies{DB: db, AppURL: "https://" + currentDomain, PreviousRPID: previousRPID, Sessions: moveSessionStore{}, AuditLog: audit})
	require.NoError(t, err)
	return service
}

func createMoveUser(t *testing.T, db *gorm.DB, username string) model.User {
	t.Helper()
	user := model.User{Username: username}
	require.NoError(t, db.Create(&user).Error)
	return user
}

func createTestPasskey(t *testing.T, db *gorm.DB, userID, rpID string) testPasskey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	publicKey, err := key.PublicKey.ECDH()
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

	credentialID := uuid.New()
	credential := WebauthnCredential{Name: "Passkey", CredentialID: credentialID[:], PublicKey: coseKey, UserID: userID, RPID: rpID}
	require.NoError(t, db.Create(&credential).Error)
	return testPasskey{stored: credential, key: key}
}

// finishTestLogin answers the login with a passkey response that signs rpID and was collected on origin
// It claims an appid that wasn't requested, which must neither fail the sign-in nor make another RP ID acceptable
func finishTestLogin(t *testing.T, service *Service, login *PublicKeyCredentialRequestOptions, passkey testPasskey, rpID, origin string) (string, error) {
	t.Helper()
	clientDataJSON, err := json.Marshal(map[string]string{
		"type":      "webauthn.get",
		"challenge": base64.RawURLEncoding.EncodeToString(login.Response.Challenge),
		"origin":    origin,
	})
	require.NoError(t, err)

	// User presence and user verification are set
	rpIDHash := sha256.Sum256([]byte(rpID))
	authenticatorData := slices.Concat(rpIDHash[:], []byte{0x05, 0, 0, 0, 0})
	clientDataHash := sha256.Sum256(clientDataJSON)
	digest := sha256.Sum256(slices.Concat(authenticatorData, clientDataHash[:]))
	signature, err := ecdsa.SignASN1(rand.Reader, passkey.key, digest[:])
	require.NoError(t, err)

	encode := base64.RawURLEncoding.EncodeToString
	body, err := json.Marshal(map[string]any{
		"id":                     encode(passkey.stored.CredentialID),
		"rawId":                  encode(passkey.stored.CredentialID),
		"type":                   "public-key",
		"clientExtensionResults": map[string]any{"appid": true},
		"response": map[string]any{
			"clientDataJSON":    encode(clientDataJSON),
			"authenticatorData": encode(authenticatorData),
			"signature":         encode(signature),
			"userHandle":        encode([]byte(passkey.stored.UserID)),
		},
	})
	require.NoError(t, err)
	response, err := protocol.ParseCredentialRequestResponseBytes(body)
	require.NoError(t, err)

	_, _, outdatedPasskeyID, err := service.VerifyLogin(t.Context(), &appconfig.AppConfigModel{SessionDuration: "60"}, login.SessionID, response, "127.0.0.1", "", "", false)
	return outdatedPasskeyID, err
}
