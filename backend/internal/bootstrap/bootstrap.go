package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/components"
	francishost "github.com/italypaleale/francis/host"
	"github.com/italypaleale/go-kit/servicerunner"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appassets"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

// backgroundWorkTimeout bounds how long shutdown waits for the requests and the work they left running
// Together with the drain and the actor host's own grace period, shutdown stays within the 30 seconds Kubernetes allows by default
const backgroundWorkTimeout = 5 * time.Second

func Bootstrap(ctx context.Context) error {
	// List of services to run
	services := make([]servicerunner.Service, 0, 3)
	shutdowns := &shutdownManager{
		fns: make([]servicerunner.Service, 0, 4),
	}

	// Initialize the observability stack, including the logger, distributed tracing, and metrics
	shutdownFns, httpClient, err := initObservability(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize OpenTelemetry: %w", err)
	}
	shutdowns.Add(shutdownFns...)

	slog.InfoContext(ctx, "Pocket ID is starting", slog.String("version", version.Current))

	// Answer HTTP requests right away, so a liveness probe passes while the database is migrated
	server, err := startServer(ctx)
	if err != nil {
		return fmt.Errorf("failed to start the HTTP server: %w", err)
	}
	defer server.close()

	outboundClients, err := outbound.New(&common.EnvConfig)
	if err != nil {
		return fmt.Errorf("failed to initialize outbound HTTP clients: %w", err)
	}

	// Wait for Postgres instead of exiting while it's unreachable
	err = waitForDatabase(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	// Init database
	db, pg, err := NewDatabase(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	if pg != nil {
		defer func() {
			// Close the database connection pool only after the shutdown functions have run: some of them (e.g. the actor host deregistering itself from the cluster) still need to query the database.
			pg.Close()
		}()
	}

	// Load the instance ID
	// This is stored in the "kv" table, and generated on first startup
	instanceID, err := instanceid.Load(ctx, db)
	if err != nil {
		return fmt.Errorf("failed to initialize instance ID: %w", err)
	}

	// Init storage
	fileStorage, err := InitStorage(db)
	if err != nil {
		return fmt.Errorf("failed to initialize file storage (backend: %s): %w", common.EnvConfig.FileBackend, err)
	}

	// Close file storage after every service that depends on it has stopped
	defer func() {
		closeErr := fileStorage.Close()
		if closeErr != nil {
			slog.ErrorContext(ctx, "Failed to close file storage", slog.Any("error", closeErr))
		}
	}()

	// Open the cache folder, which only holds files that can be downloaded or rendered again and may be local to this replica
	cacheStorage, err := storage.NewFilesystemStorage(common.EnvConfig.CachePath)
	if err != nil {
		return fmt.Errorf("failed to initialize the cache folder: %w", err)
	}
	defer func() {
		closeErr := cacheStorage.Close()
		if closeErr != nil {
			slog.ErrorContext(ctx, "Failed to close the cache folder", slog.Any("error", closeErr))
		}
	}()

	// Init application assets like images and fonts
	appAssetsModule, err := appassets.New(ctx, db, fileStorage, outboundClients.Client(outbound.PurposeApplicationImage))
	if err != nil {
		return err
	}

	// Init the built-in claim mapping policy and the built-in API that lets OAuth clients call Pocket ID's own API
	err = bootstrapBuiltInData(ctx, db)
	if err != nil {
		return err
	}

	// Only one instance can run without high availability, so give the previous one time to go away
	if common.EnvConfig.HasEmbeddedFrancisRuntime() && !common.EnvConfig.HAEnabled {
		err = waitForPreviousInstance(ctx, pg)
		if err != nil {
			return fmt.Errorf("failed to wait for the previous instance: %w", err)
		}
	}

	// Init the actors
	// The actor host is created and started before the services, so services can depend on it once it's ready
	actorsOpts := NewActorsOpts{
		Postgres: pg,

		EnvConfig:   &common.EnvConfig,
		InstanceID:  instanceID,
		HttpClient:  httpClient,
		FileStorage: fileStorage,
	}
	actors, rateLimitServices, err := NewActors(actorsOpts)
	if err != nil {
		return fmt.Errorf("failed to initialize actors: %w", err)
	}

	// Run the actor host as a background service and get a "ready" signal that other services can wait on
	// It stops only after the router, which still serves requests while it drains
	routerStopped := make(chan struct{})
	actorsRun, actorsReady := actorsRunServiceFn(actors, routerStopped)
	services = append(services, actorsRun)

	// Create all services
	svc, err := initServices(ctx, db, instanceID, actors, httpClient, outboundClients, appAssetsModule, fileStorage, cacheStorage, rateLimitServices)
	if err != nil {
		return fmt.Errorf("failed to initialize services: %w", err)
	}

	// Only the GeoLite provider needs a background database refresher
	if !common.EnvConfig.AppEnv.IsTest() && svc.geoLiteModule != nil {
		// Refresh the GeoLite database (this is cached per each replica)
		services = append(services, svc.geoLiteModule.Run)
	}

	// Keep up with the names and icons of passkey authenticators that the cluster downloads
	services = append(services, svc.webauthnModule.Run)

	// Init the router
	// The rate-limit middleware invokes the actor host with each request's own context, so the setup context is intentionally not threaded through the router
	//nolint:contextcheck
	router, err := initRouter(svc, rateLimitServices, server)
	if err != nil {
		return fmt.Errorf("failed to initialize router: %w", err)
	}

	// The router must wait on the actor host being ready, since the rate-limit middleware invokes actors
	routerRun := actorsReady.Await(router)
	services = append(services, func(ctx context.Context) error {
		defer close(routerStopped)
		err := routerRun(ctx)

		// Let the requests and the work they left running finish before the actor host stops, such as sending an email the response already reported as sent
		waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backgroundWorkTimeout)
		defer cancel()
		if background.Wait(waitCtx) != nil {
			slog.WarnContext(ctx, "Stopping before the background work finished", slog.Duration("timeout", backgroundWorkTimeout))
		}
		return err
	})

	// Run all background services
	// This call blocks until the context is canceled
	err = servicerunner.NewServiceRunner(services...).Run(ctx)
	if errors.Is(err, components.ErrClusterFull) {
		return errors.New("it appears that there's already one instance of Pocket ID running - set HA_ENABLED=true to run multiple replicas")
	} else if err != nil {
		return fmt.Errorf("failed to run services: %w", err)
	}

	// Run all shutdown functions
	shutdowns.Run(ctx)

	return nil
}

// actorsRunServiceFn wraps the actor host's Run method in a background service and returns a "ready" signal that other services can wait on
// The host keeps running until stop is closed instead of stopping with the other services, so the requests served until then can still use it
func actorsRunServiceFn(actors francishost.Host, stop <-chan struct{}) (servicerunner.Service, *servicerunner.Ready) {
	actorsReady := servicerunner.NewReady()
	fn := func(parentCtx context.Context) error {
		ctx, cancel := context.WithCancel(context.WithoutCancel(parentCtx))
		defer cancel()
		go func() {
			select {
			case <-stop:
				cancel()
			case <-ctx.Done():
			}
		}()

		runErrCh := make(chan error, 1)
		go func() {
			runErrCh <- actors.Run(ctx)
		}()

		// Wait for the right signal
		select {
		case <-actors.Ready():
			// Actor host is ready, signal actorsReady
			actorsReady.Signal()
		case runErr := <-runErrCh:
			// Run returned with an error
			return runErr
		case <-ctx.Done():
			// Stopped before it became ready, which Run still has to wind down before the database closes
			err := <-runErrCh
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}

		// Now the actor host is running
		// This goroutine must stay up until the actor host returns
		// Here, a stop will surface through this channel too, as a cancellation that isn't an error
		err := <-runErrCh
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}

	return fn, actorsReady
}

func InitStorage(db *gorm.DB) (fileStorage storage.FileStorage, err error) {
	switch common.EnvConfig.FileBackend {
	case storage.TypeFileSystem, storage.SharedFileSystem:
		fileStorage, err = storage.NewFilesystemStorage(common.EnvConfig.UploadPath)
	case storage.TypeDatabase:
		fileStorage, err = storage.NewDatabaseStorage(db)
	case storage.TypeS3:
		s3Cfg := storage.S3Config{
			Bucket:                        common.EnvConfig.S3Bucket,
			Region:                        common.EnvConfig.S3Region,
			Endpoint:                      common.EnvConfig.S3Endpoint,
			AccessKeyID:                   common.EnvConfig.S3AccessKeyID,
			SecretAccessKey:               common.EnvConfig.S3SecretAccessKey,
			ForcePathStyle:                common.EnvConfig.S3ForcePathStyle,
			DisableDefaultIntegrityChecks: common.EnvConfig.S3DisableDefaultIntegrityChecks,
			Root:                          common.EnvConfig.UploadPath,
		}
		fileStorage = storage.NewS3Storage(s3Cfg)
	default:
		err = fmt.Errorf("unknown file storage backend: %s", common.EnvConfig.FileBackend)
	}
	if err != nil {
		return fileStorage, err
	}

	return fileStorage, nil
}

type shutdownManager struct {
	fns []servicerunner.Service
}

func (s *shutdownManager) Add(fns ...servicerunner.Service) {
	for _, fn := range fns {
		if fn == nil {
			continue
		}

		s.fns = append(s.fns, fn)
	}
}

func (s *shutdownManager) Run(ctx context.Context) {
	// Cleanup functions are one-shot and must each run to completion independently, so we set WaitAll to true
	sr := servicerunner.NewServiceRunner(s.fns...)
	sr.WaitAll = true

	shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer shutdownCancel()
	err := sr.Run(shutdownCtx)
	if err != nil {
		slog.ErrorContext(ctx, "Error shutting down services", slog.Any("error", err))
	}
}
