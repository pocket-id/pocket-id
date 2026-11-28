package appconfig

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/italypaleale/francis/actor"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

// The AppConfig singleton actor maintains the dynamic configuration for the Pocket ID cluster
// Its state is a map of the saved properties keyed by their field name, so during a rolling upgrade a replica of either version keeps the properties only the other one knows
// Only the newest version that started drops the properties it does not know, since for it they can only be ones that were removed
// Every replica fills the properties that are empty or missing with the defaults of its own version when it reads the config

// AppConfigActorType is the actor type for the AppConfig actor
const AppConfigActorType = "AppConfig"

// appConfigActor is a singleton actor that manages the dynamic app configuration
type appConfigActor struct {
	client actor.Client[map[string]string]
	db     *gorm.DB
}

// newAppConfigActor allocates a new AppConfig actor
func newAppConfigActor(actorID string, service *actor.Service, db *gorm.DB) actor.Actor {
	slog.Info("AppConfig actor created", slog.String("scope", "actor"), slog.String("actorType", AppConfigActorType), slog.String("actorID", actorID))

	return &appConfigActor{
		client: actor.NewActorClient[map[string]string](AppConfigActorType, actorID, service),
		db:     db,
	}
}

func (a *appConfigActor) Peek(parentCtx context.Context, method string, data actor.Envelope) (any, error) {
	// Only supported method is "get"
	if method != "get" {
		return nil, common.ErrUnsupportedActorMethod{Method: method}
	}

	// Load the actor state
	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	state, err := a.client.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("error retrieving actor state: %w", err)
	}

	return decryptedState(state)
}

func (a *appConfigActor) Invoke(parentCtx context.Context, method string, data actor.Envelope) (any, error) {
	// Only supported method is "update", which takes a map of the properties to change
	if method != "update" {
		return nil, common.ErrUnsupportedActorMethod{Method: method}
	}
	if data == nil {
		return nil, errors.New("request body is empty for method 'update'")
	}
	payload := map[string]string{}
	err := data.Decode(&payload)
	if err != nil {
		return nil, fmt.Errorf("request body is not valid for method 'update': %w", err)
	}

	// Load the actor state
	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	stored, err := a.client.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("error retrieving actor state: %w", err)
	}

	// Apply the update to the properties this version knows
	cfg, err := configFromMap(stored).decryptSecrets()
	if err != nil {
		return nil, fmt.Errorf("error decrypting actor state: %w", err)
	}
	err = cfg.Update(payload)
	if err != nil {
		return nil, fmt.Errorf("request body is not valid for method 'update': %w", err)
	}

	// Write them over the stored properties if a newer version started, which keeps the ones only that version knows
	// Otherwise the properties this version does not know were removed, so they are dropped
	// The client caches the stored map, so the update goes into a copy
	encrypted, err := cfg.encryptSecrets()
	if err != nil {
		return nil, fmt.Errorf("error encrypting actor state: %w", err)
	}
	state := encrypted.toMap()
	older, err := version.IsOlderThanNewest(ctx, a.db)
	if err != nil {
		return nil, fmt.Errorf("error loading the newest version: %w", err)
	}
	if older {
		state = withValues(stored, state)
	}

	// Save the updated state, which also updates the cached object
	ctx, cancel = context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	err = a.client.SetState(ctx, state, nil)
	if err != nil {
		return nil, fmt.Errorf("error saving actor state: %w", err)
	}

	return decryptedState(state)
}

// decryptedState returns a copy of the state with the secrets of this version decrypted
// The properties only a newer version knows are returned as they are stored, and that version decrypts its own secrets
func decryptedState(state map[string]string) (map[string]string, error) {
	cfg, err := configFromMap(state).decryptSecrets()
	if err != nil {
		return nil, fmt.Errorf("error decrypting actor state: %w", err)
	}

	return withValues(state, cfg.toMap()), nil
}

// withValues returns a copy of state with values written over it
func withValues(state map[string]string, values map[string]string) map[string]string {
	res := make(map[string]string, len(state)+len(values))
	maps.Copy(res, state)
	maps.Copy(res, values)
	return res
}
