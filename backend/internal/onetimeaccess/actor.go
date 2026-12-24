package onetimeaccess

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/italypaleale/francis/actor"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// One-time access tokens are stored entirely in the actor state store.
// Each token is its own actor, whose actor ID is the SHA-256 hash of the token, so the state store never holds a usable token
// The state is persisted with a TTL equal to the token's lifetime, so it's purged automatically when the token expires (there's no separate cleanup job).

// TokenActorType is the actor type for the one-time access token actor
const TokenActorType = "OneTimeAccessToken"

// Methods exposed by the one-time access token actor
// Because we cannot invoke an actor while a DB transaction is open (that would deadlock on SQLite), consuming a token is done by invoking the actor first (which atomically validates and deletes the token), and only afterwards performing the remaining work.
// On failure, the caller compensates by restoring the token via the "restore" method as best-effort.
const (
	// TokenMethodRestore stores a token's state, and is also how a consumed token is put back
	TokenMethodRestore = "restore"

	tokenMethodConsume = "consume"
	tokenMethodDelete  = "delete"
)

// tokenConsumeStatus is the outcome of a "consume" invocation.
type tokenConsumeStatus string

const (
	// tokenConsumeOK indicates the token was valid and has been consumed
	tokenConsumeOK tokenConsumeStatus = "ok"
	// tokenConsumeNotFound indicates the token doesn't exist, has expired or requires a different device token
	tokenConsumeNotFound tokenConsumeStatus = "not_found"
)

// TokenState is the persisted state of a one-time access token actor.
// The hash of the token is the actor's ID, so it isn't repeated here.
type TokenState struct {
	UserID string
	// DeviceToken is the SHA-256 hash of the device token the token is bound to
	DeviceToken *string
	ExpiresAt   time.Time
	ForbidAdmin bool
	// Email is the address the token was mailed to, and empty for a token that wasn't mailed
	Email string
	// MayEnrollPasskey lets an admin add a passkey right after signing in with the token
	// It must stay off for a token the user requested by email, because anyone who can read an admin's mailbox could request one
	MayEnrollPasskey bool
}

// tokenConsumeRequest is the payload for the "consume" method
type tokenConsumeRequest struct {
	// DeviceToken is the SHA-256 hash of the device token the caller holds
	DeviceToken string
}

// tokenConsumeResponse is the response of the "consume" method
type tokenConsumeResponse struct {
	Status tokenConsumeStatus
	// State is included only when Status is "ok", so the caller can restore it if a later step fails
	State TokenState
}

// tokenActor is the actor that manages a single one-time access token
type tokenActor struct {
	client actor.Client[TokenState]
}

// NewTokenActor allocates a new one-time access token actor
// It satisfies actor.Factory
func NewTokenActor(actorID string, service *actor.Service) actor.Actor {
	return &tokenActor{
		client: actor.NewActorClient[TokenState](TokenActorType, actorID, service),
	}
}

// Invoke implements actor.ActorInvoke
func (a *tokenActor) Invoke(parentCtx context.Context, method string, data actor.Envelope) (any, error) {
	switch method {
	case tokenMethodConsume:
		return a.consume(parentCtx, data)
	case TokenMethodRestore:
		return nil, a.restore(parentCtx, data)
	case tokenMethodDelete:
		// A code that was used in the meantime is gone already
		err := a.client.DeleteState(parentCtx)
		if errors.Is(err, actor.ErrStateNotFound) {
			err = nil
		}
		return nil, err
	default:
		return nil, common.ErrUnsupportedActorMethod{Method: method}
	}
}

// consume atomically validates the token and, if valid, deletes it.
func (a *tokenActor) consume(parentCtx context.Context, data actor.Envelope) (tokenConsumeResponse, error) {
	var req tokenConsumeRequest
	if data != nil {
		err := data.Decode(&req)
		if err != nil {
			return tokenConsumeResponse{}, fmt.Errorf("request body is not valid for method '%s': %w", tokenMethodConsume, err)
		}
	}

	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	state, err := a.client.GetState(ctx)
	if err != nil {
		return tokenConsumeResponse{}, fmt.Errorf("error retrieving actor state: %w", err)
	}

	// An empty UserID means there's no state: the token doesn't exist (or its state already expired and was purged)
	if state.UserID == "" || state.ExpiresAt.Before(time.Now()) {
		return tokenConsumeResponse{
			Status: tokenConsumeNotFound,
		}, nil
	}

	// If the token requires a device token, it must match
	// A mismatch leaves the token untouched and is reported like an unknown token
	// A distinct answer would confirm a guessed code to callers that don't hold its device token, letting them guess against many requested codes at once
	if state.DeviceToken != nil && req.DeviceToken != *state.DeviceToken {
		return tokenConsumeResponse{
			Status: tokenConsumeNotFound,
		}, nil
	}

	// The token is valid: delete the state (one-time use)
	ctx, cancel = context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	err = a.client.DeleteState(ctx)
	if err != nil {
		return tokenConsumeResponse{}, fmt.Errorf("error deleting actor state: %w", err)
	}

	return tokenConsumeResponse{
		Status: tokenConsumeOK,
		State:  state,
	}, nil
}

// restore re-creates the token state, used to compensate when a step after consuming the token fails.
func (a *tokenActor) restore(parentCtx context.Context, data actor.Envelope) error {
	if data == nil {
		return fmt.Errorf("request body is empty for method '%s'", TokenMethodRestore)
	}

	var state TokenState
	err := data.Decode(&state)
	if err != nil {
		return fmt.Errorf("request body is not valid for method '%s': %w", TokenMethodRestore, err)
	}

	// If the token has meanwhile expired, there's nothing to restore
	ttl := time.Until(state.ExpiresAt)
	if ttl <= 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()
	err = a.client.SetState(ctx, state, &actor.SetStateOpts{
		TTL: ttl,
	})
	if err != nil {
		return fmt.Errorf("error saving actor state: %w", err)
	}

	return nil
}
