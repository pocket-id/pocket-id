package cmds

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/clusteradmin"
	"github.com/italypaleale/francis/components"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pocket-id/pocket-id/backend/internal/bootstrap"
	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// withExclusiveAccess runs fn while it holds an exclusive-access lease on the cluster, which it cannot take while a Pocket ID replica is running
// fn's context is canceled if the lease is lost partway through, for example because it can no longer be renewed
// The lease lives in the actor host's own tables, so it only exists when the runtime is embedded: with a standalone runtime fn runs right away, and the operator has to stop the replicas instead
func withExclusiveAccess(ctx context.Context, pg *pgxpool.Pool, force bool, fn func(ctx context.Context) error) error {
	if !common.EnvConfig.HasEmbeddedFrancisRuntime() {
		return fn(ctx)
	}

	// The cluster admin talks to the same database as the actor host, so build its provider options the same way the host does
	// New initializes the provider, applying the actor host's schema migrations, so this also works against a brand-new (empty) database
	admin, err := clusteradmin.New(ctx, bootstrap.ActorsProviderOptions(pg), clusteradmin.Options{
		// Match the actor host so the admin waits the right amount of time for hosts to drain
		HostHealthCheckDeadline: bootstrap.ActorsHostHealthCheckDeadline(common.EnvConfig.HAEnabled),
		Logger:                  slog.Default(),
	})
	if err != nil {
		return fmt.Errorf("failed to create cluster admin: %w", err)
	}
	defer admin.Close()

	// Take the lease
	lost, err := admin.AcquireExclusive(ctx, clusteradmin.AcquireOptions{Force: force})
	switch {
	case errors.Is(err, components.ErrHostsConnected):
		//nolint:staticcheck
		return errors.New("Pocket ID must be stopped first - please stop every running instance or run with --forcefully-acquire-lock to terminate them")
	case errors.Is(err, components.ErrExclusiveHeld):
		return errors.New("another exclusive operation, such as an import or a key rotation, is already in progress; please wait for it to complete and try again")
	case err != nil:
		return fmt.Errorf("failed to acquire exclusive access: %w", err)
	}

	// Release the lease explicitly, since the import preserves the actor host's tables and with them the lease row
	// The release is detached from ctx so it still runs when the operation was canceled
	defer func() {
		releaseCtx, cancelRelease := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancelRelease()
		err := admin.ReleaseExclusive(releaseCtx)
		if err != nil {
			slog.WarnContext(ctx, "Failed to release exclusive access", slog.Any("error", err))
		}
	}()

	// Run fn, canceling it if the lease is lost
	fnCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-lost:
			cancel()
		case <-fnCtx.Done():
		}
	}()
	return fn(fnCtx)
}
