package scimsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestServiceProviderOperationsReturnSpecificNotFoundErrors(t *testing.T) {
	service := newService(testutils.NewDatabaseForTest(t), nil, nil, appconfig.StaticResolver{})

	_, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{
		Endpoint: "https://scim.example.com",
		ClientID: "missing-client",
	})
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))

	_, err = service.GetServiceProvider(t.Context(), "missing-provider")
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))

	err = service.DeleteServiceProvider(t.Context(), "missing-provider")
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
}

func TestServiceProviderCreateAndUpdate(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})

	// Create two clients so provider creation and reassignment both satisfy the foreign key
	require.NoError(t, db.Create(&[]model.Client{
		{Base: model.Base{ID: "client-1"}, Name: "Client 1"},
		{Base: model.Base{ID: "client-2"}, Name: "Client 2"},
	}).Error)

	// Create the provider with its initial client in one transaction
	provider, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{
		Endpoint: "https://scim.example.com/v1",
		ClientID: "client-1",
	})
	require.NoError(t, err)
	require.NotEmpty(t, provider.ID)

	// Move the provider to the second client in one transaction
	provider, err = service.UpdateServiceProvider(t.Context(), provider.ID, dto.Replace(ScimServiceProviderCreateDTO{
		Endpoint: "https://scim.example.com/v2",
		ClientID: "client-2",
	}))
	require.NoError(t, err)
	require.Equal(t, "https://scim.example.com/v2", provider.Endpoint)
	require.Equal(t, "client-2", provider.ClientID)

	// Verify the committed provider retains both updated values
	persisted, err := service.GetServiceProvider(t.Context(), provider.ID)
	require.NoError(t, err)
	require.Equal(t, provider.Endpoint, persisted.Endpoint)
	require.Equal(t, provider.ClientID, persisted.ClientID)

	// Verify SQLite accepts the read-only snapshot used by synchronization
	snapshot, err := service.loadSyncSnapshot(t.Context(), provider.ID)
	require.NoError(t, err)
	require.Equal(t, provider.ID, snapshot.provider.ID)
}

// Only one provider of a client is ever shown, so another one would keep receiving the directory unnoticed
func TestClientHasASingleServiceProvider(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&[]model.Client{
		{Base: model.Base{ID: "client-1"}, Name: "Client 1"},
		{Base: model.Base{ID: "client-2"}, Name: "Client 2"},
	}).Error)
	_, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://one.example.com", ClientID: "client-1"})
	require.NoError(t, err)
	other, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://two.example.com", ClientID: "client-2"})
	require.NoError(t, err)

	_, err = service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://three.example.com", ClientID: "client-1"})
	require.True(t, apperror.IsCode(err, apperror.CodeAlreadyInUse), "got %v", err)
	_, err = service.UpdateServiceProvider(t.Context(), other.ID, dto.MergePatch[ScimServiceProviderCreateDTO](map[string]any{"clientId": "client-1"}))
	require.True(t, apperror.IsCode(err, apperror.CodeAlreadyInUse), "got %v", err)
}

func TestDisabledServiceProviderIsNotSynced(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&[]model.Client{
		{Base: model.Base{ID: "client-1"}, Name: "Client 1"},
		{Base: model.Base{ID: "client-2"}, Name: "Client 2"},
	}).Error)

	enabled, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://one.example.com", ClientID: "client-1"})
	require.NoError(t, err)
	disabled, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://two.example.com", ClientID: "client-2"})
	require.NoError(t, err)

	// Disabling keeps the endpoint, so the provider can be enabled again without entering it anew
	disabled, err = service.UpdateServiceProvider(t.Context(), disabled.ID, dto.MergePatch[ScimServiceProviderCreateDTO](map[string]any{"disabled": true}))
	require.NoError(t, err)
	require.True(t, disabled.Disabled)
	require.Equal(t, "https://two.example.com", disabled.Endpoint)

	// Scheduled synchronizations only reach the enabled provider
	providers, err := service.ListEnabledServiceProviders(t.Context())
	require.NoError(t, err)
	require.Len(t, providers, 1)
	require.Equal(t, enabled.ID, providers[0].ID)
}

func TestLoadSyncSnapshotWithMoreUsersThanSQLVariables(t *testing.T) {
	// One more user than SQLite allows variables in a statement
	const userCount = 32767

	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&model.Client{Base: model.Base{ID: "client"}, Name: "Client"}).Error)
	provider := ServiceProvider{Endpoint: "https://scim.example.com/v2", ClientID: "client"}
	require.NoError(t, db.Create(&provider).Error)
	group := model.UserGroup{Name: "everyone", FriendlyName: "Everyone"}
	require.NoError(t, db.Create(&group).Error)

	users := make([]model.User, userCount)
	memberships := make([]map[string]any, userCount)
	for i := range users {
		users[i] = model.User{Base: model.Base{ID: fmt.Sprintf("user-%d", i)}, Username: fmt.Sprintf("user-%d", i)}
		memberships[i] = map[string]any{"user_group_id": group.ID, "user_id": users[i].ID}
	}
	require.NoError(t, db.CreateInBatches(&users, 1000).Error)
	require.NoError(t, db.Table("user_groups_users").CreateInBatches(memberships, 1000).Error)

	snapshot, err := service.loadSyncSnapshot(t.Context(), provider.ID)
	require.NoError(t, err)
	require.Len(t, snapshot.users, userCount)
	require.Len(t, snapshot.groupMembers[group.ID], userCount)
}

func TestUpdateServiceProviderToken(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&model.Client{Base: model.Base{ID: "client"}, Name: "Client"}).Error)

	provider, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{
		Endpoint: "https://scim.example.com",
		Token:    new("stored-token"),
		ClientID: "client",
	})
	require.NoError(t, err)

	updateWith := func(endpoint string, token *string, skipCertVerify bool) error {
		_, err := service.UpdateServiceProvider(t.Context(), provider.ID, dto.Replace(ScimServiceProviderCreateDTO{
			Endpoint:       endpoint,
			Token:          token,
			ClientID:       "client",
			SkipCertVerify: skipCertVerify,
		}))
		return err
	}
	update := func(endpoint string, token *string) error {
		return updateWith(endpoint, token, false)
	}
	requireToken := func(expected string) {
		t.Helper()
		persisted, err := service.GetServiceProvider(t.Context(), provider.ID)
		require.NoError(t, err)
		require.Equal(t, datatype.EncryptedString(expected), persisted.Token)
	}

	require.NoError(t, update("https://scim.example.com", nil))
	requireToken("stored-token")

	err = update("https://attacker.example.com", nil)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), "expected a validation error, got %v", err)
	requireToken("stored-token")

	// Without certificate checks anyone on the network path could read the stored token
	err = updateWith("https://scim.example.com", nil, true)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), "expected a validation error, got %v", err)
	require.NoError(t, updateWith("https://scim.example.com", new("stored-token"), true))
	require.NoError(t, updateWith("https://scim.example.com", nil, true))
	require.NoError(t, update("https://scim.example.com", nil))
	requireToken("stored-token")

	require.NoError(t, update("https://scim2.example.com", new("new-token")))
	requireToken("new-token")

	require.NoError(t, update("https://scim2.example.com", new("")))
	requireToken("")
}

func TestSyncSnapshotTxOptions(t *testing.T) {
	require.Equal(t, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, syncSnapshotTxOptions("postgres"))
	require.Equal(t, &sql.TxOptions{ReadOnly: true}, syncSnapshotTxOptions("sqlite"))
}

func TestSyncServiceProvidersLimitsConcurrencyAndJoinsErrors(t *testing.T) {
	providers := make([]ServiceProvider, 8)
	for i := range providers {
		providers[i].ID = fmt.Sprintf("provider-%d", i)
	}

	started := make(chan string, len(providers))
	release := make(chan struct{})
	done := make(chan error, 1)
	var active atomic.Int32
	var maximum atomic.Int32

	go func() {
		done <- syncServiceProviders(t.Context(), providers, func(_ context.Context, providerID string) error {
			current := active.Add(1)
			for {
				previous := maximum.Load()
				if current <= previous || maximum.CompareAndSwap(previous, current) {
					break
				}
			}
			started <- providerID
			<-release
			active.Add(-1)

			if providerID == "provider-0" || providerID == "provider-7" {
				return errors.New(providerID + " failed")
			}
			return nil
		})
	}()

	// Keep the first batch blocked so a fifth provider would expose a broken concurrency limit
	firstBatch := make([]string, 0, syncProviderConcurrency)

firstBatchLoop:
	for range syncProviderConcurrency {
		select {
		case providerID := <-started:
			firstBatch = append(firstBatch, providerID)
		case <-time.After(2 * time.Second):
			break firstBatchLoop
		}
	}

	var unexpectedProvider string
	select {
	case unexpectedProvider = <-started:
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	err := <-done
	require.Len(t, firstBatch, syncProviderConcurrency)
	require.Empty(t, unexpectedProvider)
	require.EqualValues(t, syncProviderConcurrency, maximum.Load())
	require.ErrorContains(t, err, "provider-0 failed")
	require.ErrorContains(t, err, "provider-7 failed")
}
