package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestListAuthorizedClientsRejectsMissingUser(t *testing.T) {
	service := &clientService{db: testutils.NewDatabaseForTest(t), auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	_, _, err := service.ListAuthorizedClients(t.Context(), "missing-user", "", utils.ListRequestOptions{})

	require.True(t, apperror.IsCode(err, apperror.CodeUserNotFound))
}

func TestClientService_DeleteClientDeletesOAuth2Sessions(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)

	client := model.Client{Base: model.Base{ID: "deleted-client"}, Name: "Deleted Client"}
	otherClient := model.Client{Base: model.Base{ID: "other-client"}, Name: "Other Client"}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, db.Create(&otherClient).Error)

	for i, kind := range []string{"authorize_code", "access_token", "refresh_token", "par", "device_code"} {
		session := OAuth2Session{
			Base:        model.Base{ID: "deleted-client-session-" + strconv.Itoa(i)},
			Kind:        kind,
			Key:         "deleted-client-key-" + strconv.Itoa(i),
			RequestID:   "deleted-client-request",
			ClientID:    client.ID,
			Active:      true,
			RequestData: `{"client_id":"deleted-client","session":{"subject":"test-user","id_token_claims":{"jti":"test-jti"}}}`,
		}
		require.NoError(t, db.Create(&session).Error)
	}
	require.NoError(t, db.Create(&OAuth2Session{
		Base:        model.Base{ID: "other-client-session"},
		Kind:        "refresh_token",
		Key:         "other-client-key",
		RequestID:   "other-client-request",
		ClientID:    otherClient.ID,
		Active:      true,
		RequestData: `{"client_id":"other-client","session":{"subject":"test-user"}}`,
	}).Error)

	service := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
	require.NoError(t, service.DeleteClient(t.Context(), client.ID, auditlogs.Origin{}))

	var deletedClientSessionCount int64
	require.NoError(t, db.Model(&OAuth2Session{}).Where("client_id = ?", client.ID).Count(&deletedClientSessionCount).Error)
	assert.Zero(t, deletedClientSessionCount)

	var otherClientSessionCount int64
	require.NoError(t, db.Model(&OAuth2Session{}).Where("client_id = ?", otherClient.ID).Count(&otherClientSessionCount).Error)
	assert.Equal(t, int64(1), otherClientSessionCount)
}

func TestClientService_RevokeAuthorizedClientRevokesAccessTokenWithoutRefreshToken(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	const clientID = "client-without-refresh-token"
	require.NoError(t, db.Create(&model.Client{Base: model.Base{ID: clientID}, Name: "Client"}).Error)
	for _, userID := range []string{"revoking-user", "other-user"} {
		require.NoError(t, db.Create(&model.User{Base: model.Base{ID: userID}, Username: userID}).Error)
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
	}
	store := NewStore(db, nil)
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "revoked-access", newTestRequester("revoked-request", clientID, "revoking-user", "")))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "other-access", newTestRequester("other-request", clientID, "other-user", "")))

	service := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
	require.NoError(t, service.RevokeAuthorizedClient(t.Context(), "revoking-user", clientID, auditlogs.Origin{}))

	_, err := store.GetAccessTokenSession(t.Context(), "revoked-access", nil)
	require.ErrorIs(t, err, fosite.ErrNotFound)
	_, err = store.GetAccessTokenSession(t.Context(), "other-access", nil)
	require.NoError(t, err, "another user's access token must stay valid")
}

func TestClientService_RefreshClientMetadataReturnsNotFoundForMissingClient(t *testing.T) {
	s := newMetadataStore(t, nil)
	service := &clientService{db: s.db, cimdResolver: s.resolver, apiAccess: fakeAPIAccess{}}

	_, err := service.RefreshClientMetadata(t.Context(), "https://8.8.8.8/oauth/missing-client", authz.Principal{})
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound), err)
}

func TestClientService_updateClientLogoType(t *testing.T) {
	// Create a test database
	db := testutils.NewDatabaseForTest(t)

	// Create database storage
	dbStorage, err := storage.NewDatabaseStorage(db)
	require.NoError(t, err)

	// Init the OidcService
	s := &clientService{
		db:          db,
		fileStorage: dbStorage,
	}

	// Create a test client
	client := model.Client{
		Name:         "Test Client",
		CallbackURLs: datatype.StringList{"https://example.com/callback"},
	}
	err = db.Create(&client).Error
	require.NoError(t, err)

	// Helper function to check if a file exists in storage
	fileExists := func(t *testing.T, path string) bool {
		t.Helper()
		_, _, err := dbStorage.Open(t.Context(), path)
		return err == nil
	}

	// Helper function to create a dummy file in storage
	createDummyFile := func(t *testing.T, path string) {
		t.Helper()
		err := dbStorage.Save(t.Context(), path, strings.NewReader("dummy content"))
		require.NoError(t, err)
	}

	t.Run("Updates light logo type for client without previous logo", func(t *testing.T) {
		// Update the logo type
		err := s.updateClientLogoType(t.Context(), client.ID, "png", true)
		require.NoError(t, err)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.ImageType)
		assert.Equal(t, "png", *updatedClient.ImageType)
	})

	t.Run("Updates dark logo type for client without previous dark logo", func(t *testing.T) {
		// Update the dark logo type
		err := s.updateClientLogoType(t.Context(), client.ID, "jpg", false)
		require.NoError(t, err)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.DarkImageType)
		assert.Equal(t, "jpg", *updatedClient.DarkImageType)
	})

	t.Run("Updates light logo type and deletes old file when type changes", func(t *testing.T) {
		// Create the old PNG file in storage
		oldPath := ClientImagePath(client.ID, "", "png")
		createDummyFile(t, oldPath)
		require.True(t, fileExists(t, oldPath), "Old file should exist before update")

		// Client currently has a PNG logo, update to WEBP
		err := s.updateClientLogoType(t.Context(), client.ID, "webp", true)
		require.NoError(t, err)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.ImageType)
		assert.Equal(t, "webp", *updatedClient.ImageType)

		// Old PNG file should be deleted
		assert.False(t, fileExists(t, oldPath), "Old PNG file should have been deleted")
	})

	t.Run("Updates dark logo type and deletes old file when type changes", func(t *testing.T) {
		// Create the old JPG dark file in storage
		oldPath := ClientImagePath(client.ID, "-dark", "jpg")
		createDummyFile(t, oldPath)
		require.True(t, fileExists(t, oldPath), "Old dark file should exist before update")

		// Client currently has a JPG dark logo, update to WEBP
		err := s.updateClientLogoType(t.Context(), client.ID, "webp", false)
		require.NoError(t, err)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.DarkImageType)
		assert.Equal(t, "webp", *updatedClient.DarkImageType)

		// Old JPG dark file should be deleted
		assert.False(t, fileExists(t, oldPath), "Old JPG dark file should have been deleted")
	})

	t.Run("Does not delete file when type remains the same", func(t *testing.T) {
		// Create the WEBP file in storage
		webpPath := ClientImagePath(client.ID, "", "webp")
		createDummyFile(t, webpPath)
		require.True(t, fileExists(t, webpPath), "WEBP file should exist before update")

		// Update to the same type (WEBP)
		err := s.updateClientLogoType(t.Context(), client.ID, "webp", true)
		require.NoError(t, err)

		// Verify the client still has WEBP
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.ImageType)
		assert.Equal(t, "webp", *updatedClient.ImageType)

		// WEBP file should still exist since type didn't change
		assert.True(t, fileExists(t, webpPath), "WEBP file should still exist")
	})

	t.Run("Returns error for non-existent client", func(t *testing.T) {
		err := s.updateClientLogoType(t.Context(), "non-existent-client-id", "png", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
	})

	t.Run("Stores no file for non-existent client", func(t *testing.T) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", "logo.png")
		require.NoError(t, err)
		_, err = part.Write([]byte("image"))
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(1 << 20)
		require.NoError(t, err)

		err = s.UpdateClientLogo(t.Context(), "non-existent-client-id", form.File["file"][0], true)
		require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
		assert.False(t, fileExists(t, ClientImagePath("non-existent-client-id", "", "png")))
	})
}

func TestClientService_downloadAndSaveLogoFromURL(t *testing.T) {
	const publicLogoHost = "https://8.8.8.8"

	// Create a test database
	db := testutils.NewDatabaseForTest(t)

	// Create database storage
	dbStorage, err := storage.NewDatabaseStorage(db)
	require.NoError(t, err)

	// Create a test client
	client := model.Client{
		Name:         "Test Client",
		CallbackURLs: datatype.StringList{"https://example.com/callback"},
	}
	err = db.Create(&client).Error
	require.NoError(t, err)

	// Helper function to check if a file exists in storage
	fileExists := func(t *testing.T, path string) bool {
		t.Helper()
		_, _, err := dbStorage.Open(t.Context(), path)
		return err == nil
	}

	// Helper function to get file content from storage
	getFileContent := func(t *testing.T, path string) []byte {
		t.Helper()
		reader, _, err := dbStorage.Open(t.Context(), path)
		require.NoError(t, err)
		defer reader.Close()
		content, err := io.ReadAll(reader)
		require.NoError(t, err)
		return content
	}

	t.Run("Successfully downloads and saves PNG logo from URL", func(t *testing.T) {
		// Create mock PNG content
		pngContent := []byte("\x89PNG\r\n\x1a\n")

		// Create a mock HTTP response with headers
		//nolint:bodyclose
		pngResponse := testutils.NewMockResponse(http.StatusOK, string(pngContent))
		pngResponse.Header.Set("Content-Type", "image/png")

		// Create a mock HTTP client with responses
		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/logo.png": pngResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		// Init the OidcService with mock HTTP client
		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		// Download and save the logo
		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/logo.png", true)
		require.NoError(t, err)

		// Verify the file was saved
		logoPath := ClientImagePath(client.ID, "", "png")
		require.True(t, fileExists(t, logoPath), "Logo file should exist in storage")

		// Verify the content
		savedContent := getFileContent(t, logoPath)
		assert.Equal(t, pngContent, savedContent)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.ImageType)
		assert.Equal(t, "png", *updatedClient.ImageType)
	})

	t.Run("Successfully downloads and saves dark logo", func(t *testing.T) {
		// Create mock WEBP content
		webpContent := []byte("RIFF\x0c\x00\x00\x00WEBPVP8 \x00\x00\x00\x00")

		//nolint:bodyclose
		webpResponse := testutils.NewMockResponse(http.StatusOK, string(webpContent))
		webpResponse.Header.Set("Content-Type", "image/webp")

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/dark-logo.webp": webpResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		// Download and save the dark logo
		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/dark-logo.webp", false)
		require.NoError(t, err)

		// Verify the dark logo file was saved
		darkLogoPath := ClientImagePath(client.ID, "-dark", "webp")
		require.True(t, fileExists(t, darkLogoPath), "Dark logo file should exist in storage")

		// Verify the content
		savedContent := getFileContent(t, darkLogoPath)
		assert.Equal(t, webpContent, savedContent)

		// Verify the client was updated
		var updatedClient model.Client
		err = db.First(&updatedClient, "id = ?", client.ID).Error
		require.NoError(t, err)
		require.NotNil(t, updatedClient.DarkImageType)
		assert.Equal(t, "webp", *updatedClient.DarkImageType)
	})

	t.Run("Detects an SVG sent without a content type", func(t *testing.T) {
		svgContent := []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/icon.svg": testutils.NewMockResponse(http.StatusOK, string(svgContent)),
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/icon.svg", true)
		require.NoError(t, err)

		// Verify SVG file was saved
		logoPath := ClientImagePath(client.ID, "", "svg")
		require.True(t, fileExists(t, logoPath), "SVG logo should exist")
	})

	t.Run("Detects extension when path has no extension", func(t *testing.T) {
		jpgContent := []byte("\xff\xd8\xff\xd9")

		//nolint:bodyclose
		jpgResponse := testutils.NewMockResponse(http.StatusOK, string(jpgContent))
		jpgResponse.Header.Set("Content-Type", "image/jpeg")

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/logo": jpgResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/logo", true)
		require.NoError(t, err)

		// Verify JPG file was saved (jpeg extension is normalized to jpg)
		logoPath := ClientImagePath(client.ID, "", "jpg")
		require.True(t, fileExists(t, logoPath), "JPG logo should exist")
	})

	t.Run("Returns error for invalid URL", func(t *testing.T) {
		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  &http.Client{},
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, "://invalid-url", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	})

	t.Run("Allows the private icon library host only", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
		}))
		t.Cleanup(server.Close)

		iconLibraryURL := server.URL + "/icons"
		originalIconLibraryURL := common.EnvConfig.IconLibraryURL
		common.EnvConfig.IconLibraryURL = iconLibraryURL
		t.Cleanup(func() {
			common.EnvConfig.IconLibraryURL = originalIconLibraryURL
		})

		clients, err := outbound.New(&common.EnvConfig)
		require.NoError(t, err)
		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  clients.Client(outbound.PurposeClientLogo),
		}

		// The operator configured the library, so its loopback address is trusted
		err = s.downloadAndSaveLogoFromURL(t.Context(), client.ID, iconLibraryURL+"/svg/nextcloud.svg", true)
		require.NoError(t, err)
		require.True(t, fileExists(t, ClientImagePath(client.ID, "", "svg")))

		// Other private hosts are still blocked, even when they resolve to the same address
		err = s.downloadAndSaveLogoFromURL(t.Context(), client.ID, strings.Replace(server.URL, "127.0.0.1", "localhost", 1)+"/icons/svg/nextcloud.svg", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	})

	t.Run("Returns error for non-200 status code", func(t *testing.T) {
		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/not-found.png": testutils.NewMockResponse(http.StatusNotFound, "Not Found"),
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/not-found.png", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeLogoDownloadFailed))
	})

	t.Run("Returns error for too large content", func(t *testing.T) {
		// Create content larger than 2MB (maxLogoSize)
		largeContent := strings.Repeat("x", 2<<20+100) // 2.1MB

		//nolint:bodyclose
		largeResponse := testutils.NewMockResponse(http.StatusOK, largeContent)
		largeResponse.Header.Set("Content-Type", "image/png")
		largeResponse.Header.Set("Content-Length", strconv.Itoa(len(largeContent)))

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/large.png": largeResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/large.png", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeLogoTooLarge))
	})

	t.Run("Returns error for unsupported file type", func(t *testing.T) {
		//nolint:bodyclose
		textResponse := testutils.NewMockResponse(http.StatusOK, "text content")
		textResponse.Header.Set("Content-Type", "text/plain")

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/file.txt": textResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), client.ID, publicLogoHost+"/file.txt", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeLogoTypeNotSupported))
	})

	t.Run("Returns error for non-existent client", func(t *testing.T) {
		//nolint:bodyclose
		pngResponse := testutils.NewMockResponse(http.StatusOK, "\x89PNG\r\n\x1a\n")
		pngResponse.Header.Set("Content-Type", "image/png")

		mockResponses := map[string]*http.Response{
			//nolint:bodyclose
			publicLogoHost + "/logo.png": pngResponse,
		}
		httpClient := &http.Client{
			Transport: &testutils.MockRoundTripper{
				Responses: mockResponses,
			},
		}

		s := &clientService{
			db:          db,
			fileStorage: dbStorage,
			httpClient:  httpClient,
		}

		err := s.downloadAndSaveLogoFromURL(t.Context(), "non-existent-client-id", publicLogoHost+"/logo.png", true)
		require.Error(t, err)
		require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
	})
}

func TestClientService_CreateClient_byClientActingForItself(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	input := dto.ClientCreateDto{ClientUpdateDto: dto.ClientUpdateDto{Name: "Provisioned Client"}}
	client, _, err := s.CreateClient(t.Context(), input, auditlogs.Origin{}, true)
	require.NoError(t, err)

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	assert.Nil(t, fetched.CreatedByID)
}

// A client's login tokens carry its ID as their audience, so the ID must not name an API
func TestClientService_CreateClient_rejectsAPIResourceAsID(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: userAccess(map[string][]string{"api://orders": nil})}

	for _, id := range []string{"api://orders", "api://orders/"} {
		_, _, err := s.CreateClient(t.Context(), dto.ClientCreateDto{ID: id, ClientUpdateDto: dto.ClientUpdateDto{Name: "Orders"}}, auditlogs.Origin{}, false)
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), "client ID %q: %v", id, err)
	}

	_, _, err := s.CreateClient(t.Context(), dto.ClientCreateDto{ID: "api://photos", ClientUpdateDto: dto.ClientUpdateDto{Name: "Photos"}}, auditlogs.Origin{}, false)
	require.NoError(t, err)
}

func TestClientService_CreateClient_initialSecret(t *testing.T) {
	for _, test := range []struct {
		name             string
		isPublic         bool
		autoCreateSecret bool
		wantSecret       bool
	}{
		{name: "confidential client gets a secret", autoCreateSecret: true, wantSecret: true},
		{name: "automatic creation disabled", autoCreateSecret: false},
		{name: "public client never gets a secret", isPublic: true, autoCreateSecret: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
			input := dto.ClientCreateDto{
				ClientUpdateDto: dto.ClientUpdateDto{
					Name:     "Test Client",
					IsPublic: test.isPublic,
				},
			}

			client, value, err := s.CreateClient(t.Context(), input, auditlogs.Origin{Principal: authz.Principal{UserID: "user-id"}}, test.autoCreateSecret)
			require.NoError(t, err)

			var fetched model.Client
			require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
			if !test.wantSecret {
				assert.Empty(t, value)
				assert.Empty(t, fetched.Credentials.Secrets)
				return
			}

			require.Len(t, fetched.Credentials.Secrets, 1)
			require.Len(t, client.Credentials.Secrets, 1)
			assert.Len(t, value, len(clientSecretTokenPrefix)+32)
			assert.Equal(t, utils.CreateSha256Hash(value), fetched.Credentials.Secrets[0].Hash)
			assert.Equal(t, value[:len(clientSecretTokenPrefix)+model.ClientSecretPrefixLength], fetched.Credentials.Secrets[0].Prefix)
			assert.Nil(t, fetched.Credentials.Secrets[0].ExpiresAt)
		})
	}
}

func TestClientService_CreateClient_tokenLifetimes(t *testing.T) {
	for _, test := range []struct {
		name        string
		access      int64
		refresh     int64
		wantAccess  int64
		wantRefresh int64
	}{
		{
			name:        "omitted lifetimes fall back to the defaults",
			wantAccess:  model.DefaultAccessTokenDurationMinutes,
			wantRefresh: model.DefaultRefreshTokenDurationMinutes,
		},
		{
			name:        "only one lifetime provided",
			access:      2 * 60,
			wantAccess:  2 * 60,
			wantRefresh: model.DefaultRefreshTokenDurationMinutes,
		},
		{
			name:        "both lifetimes provided",
			access:      2 * 60,
			refresh:     7 * 24 * 60,
			wantAccess:  2 * 60,
			wantRefresh: 7 * 24 * 60,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)

			s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

			input := dto.ClientCreateDto{
				ClientUpdateDto: dto.ClientUpdateDto{
					Name:                        "Test Client",
					CallbackURLs:                []string{"https://example.com/callback"},
					AccessTokenDurationMinutes:  test.access,
					RefreshTokenDurationMinutes: test.refresh,
				},
			}

			client, _, err := s.CreateClient(t.Context(), input, auditlogs.Origin{Principal: authz.Principal{UserID: "user-id"}}, true)
			require.NoError(t, err)

			var fetched model.Client
			err = db.First(&fetched, "id = ?", client.ID).Error
			require.NoError(t, err)
			assert.Equal(t, test.wantAccess, fetched.AccessTokenDurationMinutes)
			assert.Equal(t, test.wantRefresh, fetched.RefreshTokenDurationMinutes)
		})
	}
}

// removedAPIAccess records the clients whose own API access was removed
type removedAPIAccess struct {
	fakeAPIAccess
	clientIDs *[]string
}

func (r removedAPIAccess) RemoveClientSubjectAccess(_ context.Context, _ *gorm.DB, clientID string) error {
	*r.clientIDs = append(*r.clientIDs, clientID)
	return nil
}

func TestClientService_UpdateClient_removesOwnAPIAccessWhenBecomingPublic(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	var removed []string
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: removedAPIAccess{clientIDs: &removed}}

	client := model.Client{Name: "Test Client", CallbackURLs: datatype.StringList{"https://example.com/callback"}}
	require.NoError(t, db.Create(&client).Error)

	// A client that stays confidential keeps the access it holds as itself
	input := dto.ClientUpdateDto{Name: "Test Client", CallbackURLs: []string{"https://example.com/callback"}}
	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Empty(t, removed)

	input.IsPublic = true
	_, err = s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{client.ID}, removed)

	// A client that already is public has nothing left to remove
	_, err = s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Len(t, removed, 1)
}

func TestClientService_UpdateClient_tokenLifetimes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{
		Name:                        "Test Client",
		CallbackURLs:                datatype.StringList{"https://example.com/callback"},
		AccessTokenDurationMinutes:  2 * 60,
		RefreshTokenDurationMinutes: 7 * 24 * 60,
	}
	require.NoError(t, db.Create(&client).Error)

	// A request that predates the token lifetime fields must be accepted, and resets them to the defaults
	input := dto.ClientUpdateDto{
		Name:         "Test Client",
		CallbackURLs: []string{"https://example.com/callback"},
	}
	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	assert.Equal(t, model.DefaultAccessTokenDurationMinutes, fetched.AccessTokenDurationMinutes)
	assert.Equal(t, model.DefaultRefreshTokenDurationMinutes, fetched.RefreshTokenDurationMinutes)

	// Providing only one of them leaves the other at its default
	input.AccessTokenDurationMinutes = 3 * 60
	_, err = s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)

	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	assert.Equal(t, int64(3*60), fetched.AccessTokenDurationMinutes)
	assert.Equal(t, model.DefaultRefreshTokenDurationMinutes, fetched.RefreshTokenDurationMinutes)
}

func TestClientService_UpdateClient_deviceCodeEnabled(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	// A client created without the setting may use the device authorization grant
	created, _, err := s.CreateClient(t.Context(), dto.ClientCreateDto{ClientUpdateDto: dto.ClientUpdateDto{
		Name:         "Test Client",
		CallbackURLs: []string{"https://example.com/callback"},
	}}, auditlogs.Origin{}, false)
	require.NoError(t, err)
	assert.Contains(t, Client{Client: created}.GetGrantTypes(), string(fosite.GrantTypeDeviceCode))

	// Turning it off removes the grant
	updated, err := s.UpdateClient(t.Context(), created.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"deviceCodeEnabled": false}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.NotContains(t, Client{Client: updated}.GetGrantTypes(), string(fosite.GrantTypeDeviceCode))

	// Updates that leave the setting out keep it off
	_, err = s.UpdateClient(t.Context(), created.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"notes": "changed"}), auditlogs.Origin{})
	require.NoError(t, err)
	updated, err = s.UpdateClient(t.Context(), created.ID, dto.Replace(dto.ClientUpdateDto{
		Name:         "Test Client",
		CallbackURLs: []string{"https://example.com/callback"},
	}), auditlogs.Origin{})
	require.NoError(t, err)

	var clientDto dto.ClientDto
	require.NoError(t, dto.MapStruct(updated, &clientDto))
	assert.False(t, clientDto.DeviceCodeEnabled)
}

func TestClientService_UpdateClient_tokenSigningAlg(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	created, _, err := s.CreateClient(t.Context(), dto.ClientCreateDto{ClientUpdateDto: dto.ClientUpdateDto{
		Name:            "Test Client",
		CallbackURLs:    []string{"https://example.com/callback"},
		TokenSigningAlg: "ML-DSA-65",
	}}, auditlogs.Origin{}, false)
	require.NoError(t, err)
	assert.Equal(t, "ML-DSA-65", created.TokenSigningAlg)

	// Updates that leave the algorithm out keep it
	updated, err := s.UpdateClient(t.Context(), created.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"notes": "changed"}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, "ML-DSA-65", updated.TokenSigningAlg)

	// An empty algorithm returns the client to the default key
	updated, err = s.UpdateClient(t.Context(), created.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"tokenSigningAlg": ""}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Empty(t, updated.TokenSigningAlg)
}

// Every PATCH merges onto the client it locked, so concurrent PATCHes of different fields keep each other's changes
func TestClientService_UpdateClient_concurrentPatches(t *testing.T) {
	forEachTestDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
		client := model.Client{Name: "Test Client", CallbackURLs: datatype.StringList{"https://example.com/callback"}}
		require.NoError(t, db.Create(&client).Error)

		patches := []string{
			`{"notes":"changed"}`,
			`{"skipConsent":true}`,
			`{"launchURL":"https://example.com"}`,
			`{"pkceEnabled":true}`,
			`{"requiresReauthentication":true}`,
		}
		var wg sync.WaitGroup
		for _, body := range patches {
			wg.Go(func() {
				var patch any
				err := dto.DecodeJSON(strings.NewReader(body), &patch)
				if err == nil {
					_, err = s.UpdateClient(t.Context(), client.ID, dto.MergePatch[dto.ClientUpdateDto](patch), auditlogs.Origin{})
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()

		var fetched model.Client
		require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
		assert.Equal(t, "changed", fetched.Notes)
		assert.True(t, fetched.SkipConsent)
		require.NotNil(t, fetched.LaunchURL)
		assert.Equal(t, "https://example.com", *fetched.LaunchURL)
		assert.True(t, fetched.PkceEnabled)
		assert.True(t, fetched.RequiresReauthentication)
	})
}

func TestClientService_CreateClientSecret_withCustomSecret(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{Name: "Test Client"}
	err := db.Create(&client).Error
	require.NoError(t, err)

	customSecret := "custom-client-secret-with-a-minimum-length"
	input := dto.ClientSecretCreateDto{Secret: customSecret}

	created, secret, err := s.CreateClientSecret(t.Context(), client.ID, input, auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, customSecret, secret)
	assert.Equal(t, "cust", created.Prefix)
	assert.Nil(t, created.ExpiresAt)
	assert.True(t, created.IsActive())

	var fetched model.Client
	err = db.First(&fetched, "id = ?", client.ID).Error
	require.NoError(t, err)
	require.Len(t, fetched.Credentials.Secrets, 1)
	assert.Equal(t, created.ID, fetched.Credentials.Secrets[0].ID)
	assert.Equal(t, model.ClientSecretHashSHA256, fetched.Credentials.Secrets[0].Algorithm)
	assert.Equal(t, utils.CreateSha256Hash(customSecret), fetched.Credentials.Secrets[0].Hash)
}

func TestClientService_CreateClientSecret_multipleSecrets(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{Name: "Test Client"}
	err := db.Create(&client).Error
	require.NoError(t, err)

	// Adding a second secret leaves the first one in place
	first, _, err := s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{}, auditlogs.Origin{})
	require.NoError(t, err)
	expiresAt := datatype.DateTime(time.Now().Add(24 * time.Hour))
	second, _, err := s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{ExpiresAt: &expiresAt}, auditlogs.Origin{})
	require.NoError(t, err)

	secrets, err := s.ListClientSecrets(t.Context(), client.ID)
	require.NoError(t, err)
	require.Len(t, secrets, 2)
	assert.Equal(t, first.ID, secrets[0].ID)
	assert.Equal(t, second.ID, secrets[1].ID)
	assert.Equal(t, expiresAt.ToTime().Unix(), secrets[1].ExpiresAt.ToTime().Unix())

	// Deleting one secret keeps the other usable
	err = s.DeleteClientSecret(t.Context(), client.ID, first.ID, auditlogs.Origin{})
	require.NoError(t, err)

	secrets, err = s.ListClientSecrets(t.Context(), client.ID)
	require.NoError(t, err)
	require.Len(t, secrets, 1)
	assert.Equal(t, second.ID, secrets[0].ID)

	// Deleting an unknown secret is reported as not found
	err = s.DeleteClientSecret(t.Context(), client.ID, first.ID, auditlogs.Origin{})
	require.Error(t, err)
}

func TestClientService_CreateClientSecret_expirationInThePast(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{Name: "Test Client"}
	err := db.Create(&client).Error
	require.NoError(t, err)

	expiresAt := datatype.DateTime(time.Now().Add(-time.Minute))
	_, _, err = s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{ExpiresAt: &expiresAt}, auditlogs.Origin{})
	require.Error(t, err)
}

func TestClientService_CreateClientSecret_limit(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{Name: "Test Client"}
	err := db.Create(&client).Error
	require.NoError(t, err)

	for range model.MaxClientSecrets {
		_, _, err = s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{}, auditlogs.Origin{})
		require.NoError(t, err)
	}

	_, _, err = s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{}, auditlogs.Origin{})
	require.Error(t, err)
}

func TestClientService_CreateClientSecret_preservesFederatedIdentities(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{
		Name:         "Test Client",
		CallbackURLs: datatype.StringList{"https://example.com/callback"},
		Credentials: model.ClientCredentials{
			FederatedIdentities: []model.ClientFederatedIdentity{{Issuer: "https://issuer.example.com"}},
		},
	}
	err := db.Create(&client).Error
	require.NoError(t, err)

	_, _, err = s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{}, auditlogs.Origin{})
	require.NoError(t, err)

	// Updating the client must not drop the secrets managed by the dedicated endpoints
	_, err = s.UpdateClient(t.Context(), client.ID, dto.Replace(dto.ClientUpdateDto{
		Name:         "Test Client",
		CallbackURLs: []string{"https://example.com/callback"},
		Credentials: dto.ClientCredentialsDto{
			FederatedIdentities: []dto.ClientFederatedIdentityDto{{Issuer: "https://other.example.com"}},
		},
	}), auditlogs.Origin{})

	require.NoError(t, err)

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	require.Len(t, fetched.Credentials.Secrets, 1)
	require.Len(t, fetched.Credentials.FederatedIdentities, 1)
	assert.Equal(t, "https://other.example.com", fetched.Credentials.FederatedIdentities[0].Issuer)
}

// A metadata document can give a client a name or redirect URI that the update rules refuse, and the admin must still be able to change the settings they own
func TestClientService_UpdateClient_CIMDWithValuesTheRulesRefuse(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{
		Name:         strings.Repeat("n", 51),
		CallbackURLs: datatype.StringList{"myapp:callback"},
		IsPublic:     true,
		ClientType:   model.ClientTypeCIMD,
	}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	updated, err := s.UpdateClient(t.Context(), client.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"disabled": true}), auditlogs.Origin{})
	require.NoError(t, err)
	require.True(t, updated.Disabled)
	require.Equal(t, client.Name, updated.Name)
	require.Equal(t, client.CallbackURLs, updated.CallbackURLs)
}

func TestClientService_UpdateClient_CIMDPreservesMetadataFields(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{
		Name:               "Metadata Client",
		CallbackURLs:       datatype.StringList{"https://metadata.example.com/callback"},
		LogoutCallbackURLs: datatype.StringList{"https://metadata.example.com/logout"},
		IsPublic:           true,
		PkceEnabled:        true,
		Credentials: model.ClientCredentials{
			FederatedIdentities: []model.ClientFederatedIdentity{{
				Issuer:  "https://metadata.example.com/client.json",
				Subject: "https://metadata.example.com/client.json",
				JWKS:    "https://metadata.example.com/jwks.json",
			}},
		},
		ClientType: model.ClientTypeCIMD,
	}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	launchURL := "https://app.example.com"
	accessDuration := int64(2 * 60)
	refreshDuration := int64(7 * 24 * 60)
	input := dto.ClientUpdateDto{
		Name:                                "Overridden Client",
		Notes:                               "Locally managed notes",
		CallbackURLs:                        []string{"https://override.example.com/callback"},
		LogoutCallbackURLs:                  []string{"https://override.example.com/logout"},
		IsPublic:                            false,
		PkceEnabled:                         false,
		RequiresReauthentication:            true,
		RequiresPushedAuthorizationRequests: true,
		SkipConsent:                         true,
		LaunchURL:                           &launchURL,
		IsGroupRestricted:                   true,
		AccessTokenDurationMinutes:          accessDuration,
		RefreshTokenDurationMinutes:         refreshDuration,
		ClaimMappingPolicyId:                claimmappingpolicy.BuiltInClaimMappingPolicyID,
		Disabled:                            true,
		Credentials: dto.ClientCredentialsDto{
			FederatedIdentities: []dto.ClientFederatedIdentityDto{{
				Issuer: "https://override.example.com",
				JWKS:   "https://override.example.com/jwks.json",
			}},
		},
	}

	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	assert.Equal(t, client.Name, fetched.Name)
	assert.Equal(t, client.CallbackURLs, fetched.CallbackURLs)
	assert.Equal(t, client.LogoutCallbackURLs, fetched.LogoutCallbackURLs)
	assert.Equal(t, client.IsPublic, fetched.IsPublic)
	assert.Equal(t, client.PkceEnabled, fetched.PkceEnabled)
	assert.Equal(t, client.Credentials, fetched.Credentials)
	assert.Equal(t, input.Notes, fetched.Notes)
	assert.Equal(t, input.RequiresReauthentication, fetched.RequiresReauthentication)
	assert.Equal(t, input.RequiresPushedAuthorizationRequests, fetched.RequiresPushedAuthorizationRequests)
	assert.Equal(t, input.SkipConsent, fetched.SkipConsent)
	assert.Equal(t, input.LaunchURL, fetched.LaunchURL)
	assert.Equal(t, input.IsGroupRestricted, fetched.IsGroupRestricted)
	assert.Equal(t, accessDuration, fetched.AccessTokenDurationMinutes)
	assert.Equal(t, refreshDuration, fetched.RefreshTokenDurationMinutes)
	assert.Equal(t, new(claimmappingpolicy.BuiltInClaimMappingPolicyID), fetched.ClaimMappingPolicyId)
	assert.True(t, fetched.Disabled)
}

func TestClientService_UpdateClient_CIMDDoesNotOverwriteConcurrentMetadataRefresh(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{
		Name:         "Original metadata name",
		CallbackURLs: datatype.StringList{"https://metadata.example.com/callback"},
		ClientType:   model.ClientTypeCIMD,
	}
	require.NoError(t, db.Create(&client).Error)

	// Simulate metadata refresh changing a document-owned column after the admin request read its snapshot
	require.NoError(t, db.Exec(`
		CREATE TRIGGER refresh_metadata_before_admin_update
		BEFORE UPDATE OF notes ON clients
		BEGIN
			UPDATE clients SET name = 'Refreshed metadata name' WHERE id = OLD.id;
		END;
	`).Error)

	input := dto.ClientUpdateDto{
		Notes: "Locally managed notes",
	}
	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(input), auditlogs.Origin{})
	require.NoError(t, err)

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	assert.Equal(t, "Refreshed metadata name", fetched.Name)
	assert.Equal(t, input.Notes, fetched.Notes)
}

func TestClientService_ListAccessibleClients_requiresExplicitGroupPermission(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	allowedGroup := model.UserGroup{Name: "allowed", FriendlyName: "Allowed"}
	otherGroup := model.UserGroup{Name: "other", FriendlyName: "Other"}
	require.NoError(t, db.Create(&allowedGroup).Error)
	require.NoError(t, db.Create(&otherGroup).Error)

	userWithGroup := model.User{Username: "with-group", UserGroups: []model.UserGroup{allowedGroup}}
	userWithoutGroup := model.User{Username: "without-group"}
	require.NoError(t, db.Create(&userWithGroup).Error)
	require.NoError(t, db.Create(&userWithoutGroup).Error)

	clients := []model.Client{
		{Name: "Unrestricted", CallbackURLs: datatype.StringList{"https://unrestricted.example.com/callback"}},
		{Name: "Restricted without groups", CallbackURLs: datatype.StringList{"https://empty.example.com/callback"}, IsGroupRestricted: true},
		{Name: "Restricted to user group", CallbackURLs: datatype.StringList{"https://allowed.example.com/callback"}, IsGroupRestricted: true, AllowedUserGroups: []model.UserGroup{allowedGroup}},
		{Name: "Restricted to other group", CallbackURLs: datatype.StringList{"https://other.example.com/callback"}, IsGroupRestricted: true, AllowedUserGroups: []model.UserGroup{otherGroup}},
		{Name: "Disabled", CallbackURLs: datatype.StringList{"https://disabled.example.com/callback"}, Disabled: true},
		{Name: "Disabled restricted to user group", CallbackURLs: datatype.StringList{"https://disabled-allowed.example.com/callback"}, Disabled: true, IsGroupRestricted: true, AllowedUserGroups: []model.UserGroup{allowedGroup}},
	}
	for i := range clients {
		require.NoError(t, db.Create(&clients[i]).Error)
	}

	groupClients, _, err := s.ListAccessibleClients(t.Context(), userWithGroup.ID, "", utils.ListRequestOptions{})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Unrestricted", "Restricted to user group"}, accessibleClientNames(groupClients))

	noGroupClients, _, err := s.ListAccessibleClients(t.Context(), userWithoutGroup.ID, "", utils.ListRequestOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{"Unrestricted"}, accessibleClientNames(noGroupClients))
}

func TestClientService_ListClientViewsFilterByLaunchURLPresence(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	user := model.User{Username: "launch-url-filter"}
	require.NoError(t, db.Create(&user).Error)

	launchURL := "https://launchable.example.com"
	emptyLaunchURL := ""
	clients := []model.Client{
		{Name: "Launchable", LaunchURL: &launchURL},
		{Name: "Missing launch URL"},
		{Name: "Empty launch URL", LaunchURL: &emptyLaunchURL},
	}
	for i := range clients {
		require.NoError(t, db.Create(&clients[i]).Error)
		require.NoError(t, db.Create(&model.UserAuthorizedClient{
			UserID:   user.ID,
			ClientID: clients[i].ID,
		}).Error)
	}

	withLaunchURL := utils.ListRequestOptions{
		Filters: map[string][]any{"hasLaunchURL": {true}},
	}
	withoutLaunchURL := utils.ListRequestOptions{
		Filters: map[string][]any{"hasLaunchURL": {false}},
	}

	allClients, allClientsPagination, err := s.ListAccessibleClients(t.Context(), user.ID, "", utils.ListRequestOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(3), allClientsPagination.TotalItems)
	assert.ElementsMatch(t, []string{"Launchable", "Missing launch URL", "Empty launch URL"}, accessibleClientNames(allClients))

	launchableClients, launchablePagination, err := s.ListAccessibleClients(t.Context(), user.ID, "", withLaunchURL)
	require.NoError(t, err)
	assert.Equal(t, int64(1), launchablePagination.TotalItems)
	assert.Equal(t, []string{"Launchable"}, accessibleClientNames(launchableClients))

	allAuthorizations, allAuthorizationsPagination, err := s.ListAuthorizedClients(t.Context(), user.ID, "", utils.ListRequestOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(3), allAuthorizationsPagination.TotalItems)
	assert.Len(t, allAuthorizations, 3)

	hiddenAuthorizations, hiddenPagination, err := s.ListAuthorizedClients(t.Context(), user.ID, "", withoutLaunchURL)
	require.NoError(t, err)
	assert.Equal(t, int64(2), hiddenPagination.TotalItems)
	assert.ElementsMatch(t, []string{"Missing launch URL", "Empty launch URL"}, []string{
		hiddenAuthorizations[0].Client.Name,
		hiddenAuthorizations[1].Client.Name,
	})
}

func TestClientService_ListAccessibleClients_searchAndSort(t *testing.T) {
	forEachTestDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

		user := model.User{Username: "search-and-sort"}
		require.NoError(t, db.Create(&user).Error)

		clients := []model.Client{
			{Name: "alpha"},
			{Name: "Bravo"},
			{Name: "charlie Cloud"},
			{Name: "Delta"},
		}
		for i := range clients {
			require.NoError(t, db.Create(&clients[i]).Error)
		}

		// Only Bravo and Delta have been used, so the other two have no last used timestamp
		now := time.Now()
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: user.ID, ClientID: clients[1].ID, LastUsedAt: datatype.DateTime(now.Add(-time.Hour))}).Error)
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: user.ID, ClientID: clients[3].ID, LastUsedAt: datatype.DateTime(now)}).Error)

		list := func(search string, column string, direction string) []string {
			options := utils.ListRequestOptions{}
			options.Sort.Column = column
			options.Sort.Direction = direction
			result, _, err := s.ListAccessibleClients(t.Context(), user.ID, search, options)
			require.NoError(t, err)
			return accessibleClientNames(result)
		}

		t.Run("sorts by last used with never used clients last in name order", func(t *testing.T) {
			assert.Equal(t, []string{"Delta", "Bravo", "alpha", "charlie Cloud"}, list("", "lastUsedAt", "DESC"))
		})

		t.Run("sorts by name case-insensitively", func(t *testing.T) {
			assert.Equal(t, []string{"alpha", "Bravo", "charlie Cloud", "Delta"}, list("", "name", "asc"))
			assert.Equal(t, []string{"Delta", "charlie Cloud", "Bravo", "alpha"}, list("", "name", "desc"))
		})

		t.Run("searches the name case-insensitively", func(t *testing.T) {
			assert.Equal(t, []string{"charlie Cloud"}, list("CLOUD", "name", "asc"))
			assert.Equal(t, []string{"Delta"}, list("lTa", "name", "asc"))
			assert.Empty(t, list("missing", "name", "asc"))
		})

		t.Run("combines search and sort", func(t *testing.T) {
			assert.Equal(t, []string{"Bravo", "charlie Cloud"}, list("r", "lastUsedAt", "desc"))
		})
	})
}

func TestClientService_ListAuthorizedClients_searchAndSort(t *testing.T) {
	forEachTestDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

		user := model.User{Username: "authorized-search-and-sort"}
		require.NoError(t, db.Create(&user).Error)

		launchURL := "https://launchable.example.com"
		clients := []model.Client{
			{Name: "alpha"},
			{Name: "Bravo"},
			{Name: "charlie Cloud"},
			{Name: "Launchable", LaunchURL: &launchURL},
		}
		lastUsedOffsets := []time.Duration{-3 * time.Hour, -time.Hour, -2 * time.Hour, 0}
		now := time.Now()
		for i := range clients {
			require.NoError(t, db.Create(&clients[i]).Error)
			require.NoError(t, db.Create(&model.UserAuthorizedClient{
				UserID:     user.ID,
				ClientID:   clients[i].ID,
				LastUsedAt: datatype.DateTime(now.Add(lastUsedOffsets[i])),
			}).Error)
		}

		list := func(search string, hasLaunchURL *bool, column string, direction string) []string {
			options := utils.ListRequestOptions{}
			options.Sort.Column = column
			options.Sort.Direction = direction
			if hasLaunchURL != nil {
				options.Filters = map[string][]any{"hasLaunchURL": {*hasLaunchURL}}
			}
			result, _, err := s.ListAuthorizedClients(t.Context(), user.ID, search, options)
			require.NoError(t, err)
			names := make([]string, len(result))
			for i := range result {
				names[i] = result[i].Client.Name
			}
			return names
		}
		hidden := false

		t.Run("sorts hidden clients by name case-insensitively", func(t *testing.T) {
			assert.Equal(t, []string{"alpha", "Bravo", "charlie Cloud"}, list("", &hidden, "name", "asc"))
			assert.Equal(t, []string{"charlie Cloud", "Bravo", "alpha"}, list("", &hidden, "name", "desc"))
		})

		t.Run("sorts hidden clients by last used", func(t *testing.T) {
			assert.Equal(t, []string{"Bravo", "charlie Cloud", "alpha"}, list("", &hidden, "lastUsedAt", "desc"))
		})

		t.Run("searches the client name case-insensitively", func(t *testing.T) {
			assert.Equal(t, []string{"charlie Cloud"}, list("cloud", &hidden, "name", "asc"))
			assert.Equal(t, []string{"Launchable"}, list("LAUNCH", nil, "name", "asc"))
			assert.Empty(t, list("launch", &hidden, "name", "asc"))
		})
	})
}

// forEachTestDatabase runs the test on SQLite and Postgres because LIKE and NULL ordering behave differently on them
func forEachTestDatabase(t *testing.T, test func(t *testing.T, db *gorm.DB)) {
	t.Run("sqlite", func(t *testing.T) {
		test(t, testutils.NewDatabaseForTest(t))
	})
	t.Run("postgres", func(t *testing.T) {
		db := testutils.NewPostgresDatabaseForTest(t)

		// Column types such as DateTime pick their encoding from the configured provider
		previousProvider := common.EnvConfig.DbProvider
		common.EnvConfig.DbProvider = common.DbProviderPostgres
		t.Cleanup(func() {
			common.EnvConfig.DbProvider = previousProvider
		})

		test(t, db)
	})
}

func accessibleClientNames(clients []dto.AccessibleClientDto) []string {
	names := make([]string, len(clients))
	for i := range clients {
		names[i] = clients[i].Name
	}
	return names
}

func TestClientService_GetClientLogo(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	dbStorage, err := storage.NewDatabaseStorage(db)
	require.NoError(t, err)
	s := &clientService{db: db, fileStorage: dbStorage}

	// createClient stores the given variants with their name as content, so the test can tell which one was served
	createClient := func(t *testing.T, light, dark bool) string {
		t.Helper()

		client := model.Client{Name: "Logo Client", CallbackURLs: datatype.StringList{"https://example.com/callback"}}
		if light {
			client.ImageType = new("png")
		}
		if dark {
			client.DarkImageType = new("png")
		}
		require.NoError(t, db.Create(&client).Error)

		if light {
			require.NoError(t, dbStorage.Save(t.Context(), ClientImagePath(client.ID, "", "png"), strings.NewReader("light")))
		}
		if dark {
			require.NoError(t, dbStorage.Save(t.Context(), ClientImagePath(client.ID, "-dark", "png"), strings.NewReader("dark")))
		}
		return client.ID
	}

	tests := []struct {
		name      string
		light     bool
		dark      bool
		wantLight string
		wantDark  string
	}{
		{name: "serves each variant when both exist", light: true, dark: true, wantLight: "light", wantDark: "dark"},
		{name: "dark mode falls back to the light logo", light: true, wantLight: "light", wantDark: "light"},
		{name: "light mode falls back to the dark logo", dark: true, wantLight: "dark", wantDark: "dark"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientID := createClient(t, tt.light, tt.dark)

			for requestLight, want := range map[bool]string{true: tt.wantLight, false: tt.wantDark} {
				reader, _, mimeType, err := s.GetClientLogo(t.Context(), clientID, requestLight)
				require.NoError(t, err)
				content, err := io.ReadAll(reader)
				reader.Close()
				require.NoError(t, err)
				assert.Equal(t, want, string(content), "light=%t", requestLight)
				assert.Equal(t, "image/png", mimeType)
			}
		})
	}

	t.Run("returns not found without any logo", func(t *testing.T) {
		clientID := createClient(t, false, false)

		for _, requestLight := range []bool{true, false} {
			_, _, _, err := s.GetClientLogo(t.Context(), clientID, requestLight)
			require.True(t, apperror.IsCode(err, apperror.CodeImageNotFound), "light=%t", requestLight)
		}
	})
}

func TestClientService_UpdateClient_unknownClaimMappingPolicy(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)

	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	client := model.Client{Name: "Test Client", CallbackURLs: datatype.StringList{"https://example.com/callback"}}
	require.NoError(t, db.Create(&client).Error)

	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(dto.ClientUpdateDto{
		Name:                 "Test Client",
		CallbackURLs:         []string{"https://example.com/callback"},
		ClaimMappingPolicyId: "00000000-0000-0000-0000-000000000099",
	}), auditlogs.Origin{})

	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, http.StatusNotFound, appErr.HTTPStatus())
}

func TestClientService_UpdateClient_recordsChangedSettings(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLog := &fakeAuditLogger{}
	s := &clientService{db: db, auditLog: auditLog, apiAccess: fakeAPIAccess{}}
	client := model.Client{Name: "Photos", CallbackURLs: datatype.StringList{"https://photos.example.com/callback"}}
	require.NoError(t, db.Create(&client).Error)

	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(dto.ClientUpdateDto{
		Name:         "Photos",
		CallbackURLs: []string{"https://attacker.example.com/callback"},
		PkceEnabled:  true,
	}), auditlogs.Origin{})
	require.NoError(t, err)

	assert.Equal(t, []auditlogs.Event{auditlogs.EventClientUpdated}, auditLog.events)
	assert.Equal(t, auditlogs.Data{"clientID": client.ID, "clientName": "Photos", "changes": "callbackURLs, pkceEnabled"}, auditLog.data[0])
}

// Removing the last pinned key must not silently switch the credential to the issuer's own keys
func TestClientService_UpdateClient_refusesEmptyPublicKeyList(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}

	pinnedKey := json.RawMessage(`{"kty":"OKP","crv":"Ed25519","kid":"pinned","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`)
	client := model.Client{
		Name: "Pinned Client",
		Credentials: model.ClientCredentials{
			FederatedIdentities: []model.ClientFederatedIdentity{{Issuer: "https://issuer.example.com", PublicKeys: []json.RawMessage{pinnedKey}}},
		},
	}
	require.NoError(t, db.Create(&client).Error)

	_, err := s.UpdateClient(t.Context(), client.ID, dto.Replace(dto.ClientUpdateDto{
		Name:                 client.Name,
		ClaimMappingPolicyId: claimmappingpolicy.BuiltInClaimMappingPolicyID,
		Credentials: dto.ClientCredentialsDto{
			FederatedIdentities: []dto.ClientFederatedIdentityDto{{Issuer: "https://issuer.example.com", PublicKeys: []json.RawMessage{}}},
		},
	}), auditlogs.Origin{})
	require.ErrorContains(t, err, "needs at least one public key")

	var fetched model.Client
	require.NoError(t, db.First(&fetched, "id = ?", client.ID).Error)
	require.Len(t, fetched.Credentials.FederatedIdentities[0].PublicKeys, 1)
}

func TestClientService_SavesWriteOnlyReferences(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	creator := model.User{Username: "creator"}
	require.NoError(t, db.Create(&creator).Error)
	group := model.UserGroup{Name: "family", FriendlyName: "Family"}
	require.NoError(t, db.Create(&group).Error)
	client := model.Client{Name: "Photos", CallbackURLs: datatype.StringList{"https://photos.example.com/callback"}, CreatedByID: &creator.ID}
	require.NoError(t, db.Create(&client).Error)

	writes := testutils.RecordWrites(t, db)
	_, err := s.UpdateAllowedUserGroups(t.Context(), client.ID, dto.ClientUpdateAllowedUserGroupsDto{UserGroupIDs: []string{group.ID}}, auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"create clients_allowed_user_groups"}, *writes)

	// The client is loaded with its creator and allowed groups, which a save of its own fields leaves alone
	*writes = nil
	_, err = s.UpdateClient(t.Context(), client.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"name": "Pictures"}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"update clients"}, *writes)
}

func TestClientService_ChecksAdminAccessInTheTransactionOfAChange(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: deniedAdminAccess{}}
	client := model.Client{Name: "Automation", Credentials: testClientCredentials("secret")}
	require.NoError(t, db.Create(&client).Error)

	_, err := s.UpdateClient(t.Context(), client.ID, dto.MergePatch[dto.ClientUpdateDto](map[string]any{"name": "Changed"}), auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	_, _, err = s.CreateClientSecret(t.Context(), client.ID, dto.ClientSecretCreateDto{Secret: "planted"}, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	err = s.DeleteClientSecret(t.Context(), client.ID, client.Credentials.Secrets[0].ID, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	_, err = s.UpdateAllowedUserGroups(t.Context(), client.ID, dto.ClientUpdateAllowedUserGroupsDto{}, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	err = s.DeleteClient(t.Context(), client.ID, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)

	stored, err := s.GetClient(t.Context(), client.ID)
	require.NoError(t, err)
	require.Equal(t, "Automation", stored.Name)
	require.Len(t, stored.Credentials.Secrets, 1)
}
