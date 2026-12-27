package bootstrap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/italypaleale/francis/builtin/ratelimit"
	"github.com/italypaleale/francis/components"
	"github.com/italypaleale/francis/components/postgres"
	"github.com/italypaleale/francis/components/sqlite"
	francishost "github.com/italypaleale/francis/host"
	"github.com/italypaleale/francis/host/local"
	"github.com/italypaleale/francis/host/remote"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pocket-id/pocket-id/backend/internal/analytics"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/middleware"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils/crypto"
)

// ErrRemoteFrancisRuntime is returned by the helpers that reach the actor data through Pocket ID's own database when FRANCIS_RUNTIME_ADDRESS points to a standalone Francis runtime
// That runtime owns the actor data instead, so it can only be reached through the runtime itself
var ErrRemoteFrancisRuntime = errors.New("the actor data is owned by the standalone Francis runtime configured in FRANCIS_RUNTIME_ADDRESS, and is not stored in Pocket ID's database")

// ErrEmbeddedFrancisRuntime is returned by the helpers that reach the actor data through a standalone Francis runtime when Pocket ID runs an embedded one
// There is no runtime to connect to in that case, and the actor data is in Pocket ID's own database
var ErrEmbeddedFrancisRuntime = errors.New("the actor runtime is embedded in Pocket ID, so there is no standalone Francis runtime to connect to")

// StandaloneRuntimePort is the UDP port a runtime configured by StandaloneRuntimeConfig listens on, which is the default of Francis
const StandaloneRuntimePort = "7400"

type NewActorsOpts struct {
	Postgres *pgxpool.Pool

	EnvConfig   *common.EnvConfigSchema
	InstanceID  string
	HttpClient  *http.Client
	FileStorage storage.FileStorage
}

func NewActors(o NewActorsOpts) (h francishost.Host, rateLimitServices map[string]*ratelimit.RateLimitService, err error) {
	log := slog.Default().With("scope", "actor-host")

	// Create the actor host for the configured topology
	// The embedded runtime keeps the actor data in Pocket ID's own database, while a standalone Francis runtime owns it instead and coordinates every host that connects to it
	if o.EnvConfig.HasEmbeddedFrancisRuntime() {
		log.Debug("Starting the embedded Francis runtime")
		h, err = o.newEmbeddedHost(log)
	} else {
		log.Info("Connecting to a standalone Francis runtime", slog.Any("addresses", o.EnvConfig.FrancisAddresses))
		h, err = o.newRemoteHost(log)
	}
	if err != nil {
		return nil, nil, err
	}

	// Add all cron jobs
	err = o.registerCronJobs(h)
	if err != nil {
		return nil, nil, err
	}

	// Add the rate limiters
	rateLimiters, err := o.registerRateLimiters(h)
	if err != nil {
		return nil, nil, err
	}

	// Bind a service for each rate limiter so the middleware can invoke them
	rateLimitServices = make(map[string]*ratelimit.RateLimitService, len(rateLimiters))
	for name, rl := range rateLimiters {
		rateLimitServices[name] = rl.Service(h.Service())
	}

	return h, rateLimitServices, nil
}

// newEmbeddedHost creates the actor host that runs the Francis runtime inside the Pocket ID process
func (o *NewActorsOpts) newEmbeddedHost(log *slog.Logger) (*local.Host, error) {
	// Derive a PSK from the global encryption key
	// The runtime PSK derives the cluster CA used for host-to-host mTLS
	psk, err := o.getPSK()
	if err != nil {
		return nil, fmt.Errorf("failed to derive PSK: %w", err)
	}

	// Derive the cluster host limit from the HA setting
	// With HA disabled the cluster is capped at a single replica
	maxHosts := 1
	if o.EnvConfig.HAEnabled {
		// 0 = no cap
		maxHosts = 0
	}

	// Options for the host
	opts := []local.HostOption{
		local.WithAddress(net.JoinHostPort(o.EnvConfig.ClusterAddress, o.EnvConfig.ClusterPort)),
		local.WithLogger(log),
		local.WithRuntimePSKs(psk),
		local.WithShutdownGracePeriod(10 * time.Second),
		local.WithMaxHosts(maxHosts),
		local.WithHostHealthCheckDeadline(ActorsHostHealthCheckDeadline(o.EnvConfig.HAEnabled)),
	}

	// With a single active host the relaxed alarm intervals reduce database load
	// The longer lease duration also means fewer lease renewals, since Francis renews a lease 10s before it expires (no other host can claim the alarm anyways)
	// When HA is enabled these are dropped so Francis uses its tighter defaults, which distribute alarm work and fail over faster across multiple hosts
	if !o.EnvConfig.HAEnabled {
		opts = append(opts,
			local.WithAlarmsPollInterval(5*time.Minute),
			local.WithAlarmsFetchAheadInterval(5*time.Minute),
			local.WithAlarmsLeaseDuration(180*time.Second),
		)
	}

	// Add the database connection
	providerOpt, err := o.getProviderOption()
	if err != nil {
		return nil, err
	}
	opts = append(opts, providerOpt)

	h, err := local.NewHost(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create actor host: %w", err)
	}

	return h, nil
}

// newRemoteHost creates the actor host that connects to a standalone Francis runtime
func (o *NewActorsOpts) newRemoteHost(log *slog.Logger) (*remote.Host, error) {
	opts := append(
		remoteConnectionOptions(o.EnvConfig, log),
		remote.WithAddress(net.JoinHostPort(o.EnvConfig.ClusterAddress, o.EnvConfig.ClusterPort)),
		remote.WithShutdownGracePeriod(10*time.Second),
	)

	h, err := remote.NewHost(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create remote actor host: %w", err)
	}

	return h, nil
}

// remoteConnectionOptions builds the options that address and authenticate Pocket ID to a standalone Francis runtime
// Both the actor host and the short-lived client the CLI commands use go through here, so they always present the same identity to the same cluster
func remoteConnectionOptions(envConfig *common.EnvConfigSchema, log *slog.Logger) []remote.HostOption {
	opts := []remote.HostOption{
		remote.WithLogger(log),
		remote.WithRuntimeAddresses(envConfig.FrancisAddresses()...),
	}

	// The configuration is validated to carry exactly one bootstrap method, so the first match is the one the operator chose
	switch {
	case len(envConfig.FrancisHostPSK) > 0:
		opts = append(opts, remote.WithHostBootstrapPSK(envConfig.FrancisHostPSK))
	case envConfig.FrancisHostJWTFile != "":
		// Francis re-reads the file on every connection, so a rotated token is picked up without restarting Pocket ID
		opts = append(opts, remote.WithHostBootstrapJWTFile(envConfig.FrancisHostJWTFile))
	}

	// Pinning the cluster CA lets Pocket ID verify the runtime on its very first connection
	if len(envConfig.FrancisCA) > 0 {
		opts = append(opts, remote.WithPinnedCA(envConfig.FrancisCA))
	} else {
		opts = append(opts, remote.WithUnsafeNoPinnedCA())
	}

	return opts
}

// Derive a PSK from the global encryption key
func (o *NewActorsOpts) getPSK() ([]byte, error) {
	// This is tied to the instance ID of the Pocket ID deployment/cluster
	// Note: changing the key derivation or the seed is a breaking change
	return crypto.DeriveKey(o.EnvConfig.EncryptionKey, "pocketid/actors-psk/"+o.InstanceID)
}

// StandaloneRuntimeConfig renders the configuration file of a standalone Francis runtime that takes over the actor cluster of the embedded one
// The runtime uses Pocket ID's database and the key the embedded runtime derives the cluster CA from, so it finds the actor state there and the replicas that still embed a runtime trust it while a rollout moves them over
func (o *NewActorsOpts) StandaloneRuntimeConfig() ([]byte, error) {
	// The embedded runtime of a SQLite deployment keeps its data in a file that only one process can own
	if o.EnvConfig.DbProvider != common.DbProviderPostgres {
		return nil, errors.New("a standalone Francis runtime can only share the database of Pocket ID on PostgreSQL")
	}

	psk, err := o.getPSK()
	if err != nil {
		return nil, fmt.Errorf("failed to derive PSK: %w", err)
	}

	hostPSK, err := o.EnvConfig.DerivedFrancisHostPSK()
	if err != nil {
		return nil, err
	}

	// A JSON string is also a YAML string, which escapes whatever a password can contain
	connString, err := json.Marshal(o.EnvConfig.DbConnectionString)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the connection string: %w", err)
	}

	// The cluster key is raw bytes, which YAML only carries as a binary scalar
	return fmt.Appendf(nil, `# Generated by "pocket-id francis-runtime-config", do not edit
bind: "0.0.0.0:%s"
runtimePSKs:
  - !!binary %s
bootstrap:
  method: psk
  hostPSK: %s
provider:
  connectionString: %s
log:
  level: %s
  json: %t
`, StandaloneRuntimePort, base64.StdEncoding.EncodeToString(psk), hostPSK, connString, o.EnvConfig.LogLevel, o.EnvConfig.LogJSON), nil
}

// NewActorStateStore creates a minimal actor host that can read and write actor state directly, without joining the cluster or binding a network port.
// It's meant for short-lived contexts such as CLI commands that need to persist actor state (for example, one-time access tokens) without running the full actor host.
// The returned host must NOT be Run(): only direct state operations (Get/Set/Delete on state) are supported, and they require the actor state tables to already exist, which is the case whenever the server has run at least once against this database.
// It only works with the embedded runtime, since the actor state then lives in Pocket ID's own database: with a standalone Francis runtime it returns ErrRemoteFrancisRuntime.
func NewActorStateStore(o NewActorsOpts) (*local.Host, error) {
	if !o.EnvConfig.HasEmbeddedFrancisRuntime() {
		return nil, ErrRemoteFrancisRuntime
	}

	providerOpt, err := o.getProviderOption()
	if err != nil {
		return nil, err
	}

	psk, err := o.getPSK()
	if err != nil {
		return nil, fmt.Errorf("failed to derive PSK: %w", err)
	}

	return local.NewHost(
		// The address is required by the host but never bound, since the host is not Run
		local.WithAddress("127.0.0.1:1"),
		local.WithLogger(slog.Default().With("scope", "actor-state-store")),
		// The health-check deadline only needs to exceed the provider's query timeout to pass validation
		local.WithHostHealthCheckDeadline(90*time.Second),
		local.WithRuntimePSKs(psk),
		providerOpt,
	)
}

// ActorsHostHealthCheckDeadline returns the health-check deadline the actor host uses for the given HA setting
// This is exported because the import method needs it too
func ActorsHostHealthCheckDeadline(haEnabled bool) time.Duration {
	if haEnabled {
		return components.DefaultHostHealthCheckDeadline
	}

	// A single active host does not need aggressive health checks, so a longer deadline reduces database load
	return 90 * time.Second
}

// ActorsProviderOptions builds the Francis provider options of the embedded runtime
// The actor host, the cluster admin, and NewActorsProvider must all use these so they address the same cluster
// On Postgres the provider shares Pocket ID's pool, while on SQLite it opens francis.db, a file of its own, and closes it with the provider
func ActorsProviderOptions(pg *pgxpool.Pool) components.ProviderOptions {
	// Log each provider operation, such as a lease renewal or an actor lookup, while debugging
	// The statements those operations run are logged separately, by the instrumentation of the connection
	operationLog := components.OperationLogConfig{
		Enabled: common.EnvConfig.LogLevel == "debug",
	}

	if pg != nil {
		return postgres.PostgresProviderOptions{
			DB:           pg,
			OperationLog: operationLog,
		}
	}

	// The provider opens the connection itself, so it gets the statement logging and tracing Pocket ID's own connection has
	queryLog := sqlInstrumentOptions()
	return local.SQLiteProviderOptions{
		ConnectionString: common.EnvConfig.SqliteConnString("francis.db"),
		QueryLog: components.QueryLogConfig{
			Enabled:           queryLog.QueryLog,
			IncludeParameters: queryLog.IncludeParameters,
			SlowThreshold:     queryLog.SlowThreshold,
		},
		OperationLog: operationLog,
	}
}

// NewActorsProvider creates a Francis provider that talks to the same cluster as the actor host, without registering a host or joining the cluster
// It's meant for backing up and restoring the actor host's own data, and for looking at the hosts of the cluster
// The caller owns the returned provider and must Close it, which closes the SQLite file the provider opened, while a Postgres pool stays owned by the caller
func NewActorsProvider(ctx context.Context, providerOpts components.ProviderOptions) (components.ActorProvider, error) {
	// The health check deadline must match the actor host's, since it decides when a host that stopped health-checking is considered gone, and a restore refuses to run while any host is still connected
	// The remaining values are irrelevant here, because this provider never registers a host nor processes alarms
	cfg := components.NewProviderConfig()
	cfg.HostHealthCheckDeadline = ActorsHostHealthCheckDeadline(common.EnvConfig.HAEnabled)

	log := slog.Default().With("scope", "actors-provider")

	var (
		provider components.ActorProvider
		err      error
	)
	switch v := providerOpts.(type) {
	case postgres.PostgresProviderOptions:
		provider, err = postgres.NewPostgresProvider(log, v, cfg)
	case sqlite.SQLiteProviderOptions:
		provider, err = sqlite.NewSQLiteProvider(log, v, cfg)
	default:
		err = fmt.Errorf("unsupported provider options type: %T", providerOpts)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create actor provider: %w", err)
	}

	// Init applies the provider's schema migrations, so this also works against a database the actor host has never run against
	err = provider.Init(ctx)
	if err != nil {
		_ = provider.Close()
		return nil, fmt.Errorf("failed to initialize actor provider: %w", err)
	}

	return provider, nil
}

// waitForPreviousInstance waits until the instance that ran before this one no longer counts as running
// An instance that crashed couldn't sign off, so it counts as running until its health check is overdue
// Exiting instead would make the container restart, and each restart makes the next one wait longer, so Pocket ID would stay down longer than needed
func waitForPreviousInstance(ctx context.Context, pg *pgxpool.Pool) error {
	provider, err := NewActorsProvider(ctx, ActorsProviderOptions(pg))
	if err != nil {
		return err
	}
	defer provider.Close()

	// Stop waiting after the time a crashed instance can count as running, since the actor host reports one that really is
	deadline := time.Now().Add(ActorsHostHealthCheckDeadline(false))
	logged := false
	for time.Now().Before(deadline) {
		hosts, err := provider.ListHosts(ctx)
		if err != nil {
			return fmt.Errorf("failed to list the running instances: %w", err)
		}
		if len(hosts) == 0 {
			// A command such as import may have waited for the same moment, and it needs the database for itself
			lease, err := provider.GetExclusiveLease(ctx)
			if err != nil {
				return fmt.Errorf("failed to check for exclusive access: %w", err)
			}
			if lease.Owner != "" {
				return components.ErrClusterLocked
			}
			return nil
		}

		if !logged {
			slog.WarnContext(ctx, "Waiting for another instance of Pocket ID to stop, which takes up to 90 seconds if it crashed", slog.Time("lastSeen", hosts[0].LastHealthCheck))
			logged = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil
}

// getProviderOption wraps the shared provider options in the host option the local host expects
func (o *NewActorsOpts) getProviderOption() (local.HostOption, error) {
	switch v := ActorsProviderOptions(o.Postgres).(type) {
	case postgres.PostgresProviderOptions:
		return local.WithPostgresProvider(v), nil
	case local.SQLiteProviderOptions:
		return local.WithSQLiteProvider(v), nil
	default:
		return nil, fmt.Errorf("unsupported provider options type: %T", v)
	}
}

func (o *NewActorsOpts) registerCronJobs(host francishost.Host) (err error) {
	// In test mode, we do not register anything
	if common.EnvConfig.AppEnv == "test" {
		return nil
	}

	// Register the analytics job, unless analytics are disabled or this isn't a production environment
	if !common.EnvConfig.AnalyticsDisabled && common.EnvConfig.AppEnv.IsProduction() {
		analyticsJob, err := analytics.NewJob(o.HttpClient, o.InstanceID)
		if err != nil {
			return fmt.Errorf("failed to get analytics cron job: %w", err)
		}

		err = host.RegisterBuiltInActor(analyticsJob)
		if err != nil {
			return fmt.Errorf("error registering built-in actor for analytics job: %w", err)
		}
	}

	// Register the temp file cleanup job, which only the file system storage needs since it's the only one that writes temp files
	if o.FileStorage.Type() == storage.TypeFileSystem {
		tempFileCleanupJob, err := storage.NewTempFileCleanupJob(o.FileStorage)
		if err != nil {
			return fmt.Errorf("failed to get temp file cleanup cron job: %w", err)
		}

		err = host.RegisterBuiltInActor(tempFileCleanupJob)
		if err != nil {
			return fmt.Errorf("error registering built-in actor for cleanup job: %w", err)
		}
	}

	return nil
}

// registerRateLimiters creates a built-in rate-limit actor for each middleware policy and returns both the created actors (keyed by policy name) and the host options to register them
// Unlike cron jobs, rate limiters keep no durable state, so they are registered in every environment
func (o *NewActorsOpts) registerRateLimiters(host francishost.Host) (actors map[string]*ratelimit.RateLimit, err error) {
	policies := middleware.RateLimitPolicies()
	actors = make(map[string]*ratelimit.RateLimit, len(policies))
	for _, p := range policies {
		rl, err := ratelimit.New(
			p.Name,
			ratelimit.WithRate(p.Rate),
			ratelimit.WithPer(p.Per),
			ratelimit.WithBurst(p.Burst),
			// A limiter that forgets an idle client starts it over with a full burst, so it must remember the client until an empty bucket has refilled
			ratelimit.WithIdleTimeout(max(time.Duration(p.Burst)*p.Per/time.Duration(p.Rate), time.Minute)),
		)
		if err != nil {
			return nil, fmt.Errorf("error creating rate limiter %q: %w", p.Name, err)
		}
		actors[p.Name] = rl

		err = host.RegisterBuiltInActor(rl)
		if err != nil {
			return nil, fmt.Errorf("error registering built-in actor for rate limiter '%s': %w", p.Name, err)
		}
	}

	return actors, nil
}
