package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/italypaleale/francis/components"
	francishost "github.com/italypaleale/francis/host"
	"github.com/italypaleale/francis/host/local"
	"github.com/italypaleale/francis/host/remote"
	"github.com/libtnb/sqlite"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/middleware"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestNewActorsOptsGetPSKUsesStableValue(t *testing.T) {
	opts := NewActorsOpts{
		EnvConfig: &common.EnvConfigSchema{
			EncryptionKey: []byte("test-encryption-key"),
		},
		// Constant value for this test
		InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876",
	}

	expectedHex := "db09067fa194c3731bf77b6415a1c5d903f03d4557605ba3236b31f6eddfc8d7"
	expected, err := hex.DecodeString(expectedHex)
	require.NoError(t, err)

	actual, err := opts.getPSK()
	require.NoError(t, err)
	require.Equalf(t, expected, actual, "actual result: %s", actual)
}

// TestNewActorsSelectsTopology covers the branch that FRANCIS_RUNTIME_ADDRESS drives: with no standalone runtime configured Pocket ID starts an embedded one, and otherwise it connects to the addresses it was given.
func TestStandaloneRuntimeConfig(t *testing.T) {
	opts := NewActorsOpts{
		EnvConfig: &common.EnvConfigSchema{
			EncryptionKey:      []byte("test-encryption-key"),
			DbProvider:         common.DbProviderPostgres,
			DbConnectionString: `postgres://user:p"a'ss: #{}@db:5432/pocket-id`,
			LogLevel:           "info",
		},
		InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876",
	}

	rendered, err := opts.StandaloneRuntimeConfig()
	require.NoError(t, err)

	// The fields mirror the ones the Francis runtime reads, with the YAML library it parses its configuration with
	var config struct {
		RuntimePSKs []string `yaml:"runtimePSKs"`
		Bootstrap   struct {
			HostPSK string `yaml:"hostPSK"`
		} `yaml:"bootstrap"`
		Provider struct {
			ConnectionString string `yaml:"connectionString"`
		} `yaml:"provider"`
	}
	require.NoError(t, yaml.Unmarshal(rendered, &config))

	// The runtime must derive the cluster CA from the same bytes as the embedded one, or the replicas of the two topologies reject each other during the switch
	embeddedPSK, err := opts.getPSK()
	require.NoError(t, err)
	require.Equal(t, []string{string(embeddedPSK)}, config.RuntimePSKs)

	hostPSK, err := opts.EnvConfig.DerivedFrancisHostPSK()
	require.NoError(t, err)
	require.Equal(t, string(hostPSK), config.Bootstrap.HostPSK)
	require.Equal(t, opts.EnvConfig.DbConnectionString, config.Provider.ConnectionString)

	t.Run("rejects SQLite", func(t *testing.T) {
		opts.EnvConfig.DbProvider = common.DbProviderSqlite
		_, err := opts.StandaloneRuntimeConfig()
		require.ErrorContains(t, err, "PostgreSQL")
	})
}

func TestNewActorsSelectsTopology(t *testing.T) {
	// registerCronJobs reads the app environment off the global config and skips every job in test mode, which keeps each case down to the host itself and the rate limiters
	// The actor host is created but never run, so its SQLite file only needs a folder
	baseConfig := func(t *testing.T) *common.EnvConfigSchema {
		t.Helper()

		originalConfig := common.EnvConfig
		common.EnvConfig.AppEnv = common.AppEnvTest
		common.EnvConfig.DbConnectionString = t.TempDir()
		t.Cleanup(func() {
			common.EnvConfig = originalConfig
		})

		return &common.EnvConfigSchema{
			AppEnv:         common.AppEnvTest,
			EncryptionKey:  []byte("test-encryption-key"),
			ClusterAddress: "127.0.0.1",
			ClusterPort:    "1414",
		}
	}

	t.Run("embedded runtime by default", func(t *testing.T) {
		cfg := baseConfig(t)

		h, rateLimitServices, err := NewActors(NewActorsOpts{
			EnvConfig:  cfg,
			InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876",
		})
		require.NoError(t, err)
		require.IsType(t, &local.Host{}, h)
		require.NotEmpty(t, rateLimitServices)
	})

	t.Run("remote runtime when addresses are configured", func(t *testing.T) {
		cfg := baseConfig(t)
		cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443", "runtime-2.example.com:8443"})
		cfg.FrancisHostPSK = []byte("bootstrap-psk-that-is-long-enough")

		h, rateLimitServices, err := NewActors(NewActorsOpts{
			EnvConfig:  cfg,
			InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876",
		})
		require.NoError(t, err)
		require.IsType(t, &remote.Host{}, h)
		require.NotEmpty(t, rateLimitServices)
	})

	// Each bootstrap method has to produce a host Francis accepts, which is the only part of the remote wiring that can be checked without a runtime to connect to
	t.Run("every bootstrap method builds a valid remote host", func(t *testing.T) {
		jwtFile := filepath.Join(t.TempDir(), "token")
		require.NoError(t, os.WriteFile(jwtFile, []byte("header.payload.signature"), 0600))

		for name, apply := range map[string]func(cfg *common.EnvConfigSchema){
			"PSK":      func(cfg *common.EnvConfigSchema) { cfg.FrancisHostPSK = []byte("bootstrap-psk-that-is-long-enough") },
			"JWT file": func(cfg *common.EnvConfigSchema) { cfg.FrancisHostJWTFile = jwtFile },
		} {
			t.Run(name, func(t *testing.T) {
				cfg := baseConfig(t)
				cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443"})
				apply(cfg)

				opts := NewActorsOpts{EnvConfig: cfg, InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876"}
				h, err := opts.newRemoteHost(slog.New(slog.DiscardHandler))
				require.NoError(t, err)
				require.NotNil(t, h)
			})
		}
	})

	// The E2E suite runs the remote variant without a pinned CA, so this is the only place the pinning branch is exercised
	t.Run("pinning the cluster CA builds a valid remote host", func(t *testing.T) {
		cfg := baseConfig(t)
		cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443"})
		cfg.FrancisHostPSK = []byte("bootstrap-psk-that-is-long-enough")
		cfg.FrancisCA = testCAPEM(t)

		opts := NewActorsOpts{EnvConfig: cfg, InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876"}
		h, err := opts.newRemoteHost(slog.New(slog.DiscardHandler))
		require.NoError(t, err)
		require.NotNil(t, h)
	})

	t.Run("an unparsable cluster CA is rejected", func(t *testing.T) {
		cfg := baseConfig(t)
		cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443"})
		cfg.FrancisHostPSK = []byte("bootstrap-psk-that-is-long-enough")
		cfg.FrancisCA = []byte("-----BEGIN CERTIFICATE-----\nnot a certificate\n-----END CERTIFICATE-----")

		opts := NewActorsOpts{EnvConfig: cfg, InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876"}
		_, err := opts.newRemoteHost(slog.New(slog.DiscardHandler))
		require.Error(t, err)
	})

	t.Run("no bootstrap method is rejected by Francis", func(t *testing.T) {
		cfg := baseConfig(t)
		cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443"})

		opts := NewActorsOpts{EnvConfig: cfg, InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876"}
		_, err := opts.newRemoteHost(slog.New(slog.DiscardHandler))
		require.Error(t, err)
	})

	t.Run("the actor client requires a standalone runtime", func(t *testing.T) {
		cfg := baseConfig(t)

		err := WithActorClient(t.Context(), cfg, func(context.Context, francishost.Host) error {
			t.Fatal("the callback must not run without a standalone runtime")
			return nil
		})
		require.ErrorIs(t, err, ErrEmbeddedFrancisRuntime)
	})

	t.Run("state store is unavailable with a remote runtime", func(t *testing.T) {
		cfg := baseConfig(t)
		cfg.SetFrancisAddresses([]string{"runtime-1.example.com:8443"})
		cfg.FrancisHostPSK = []byte("bootstrap-psk-that-is-long-enough")

		_, err := NewActorStateStore(NewActorsOpts{
			EnvConfig:  cfg,
			InstanceID: "ee05c3eb-8129-47a6-a1c7-849998b6f876",
		})
		require.ErrorIs(t, err, ErrRemoteFrancisRuntime)
	})
}

// TestNewActorsProvider covers the provider the export and import use to back up and restore the actor host's data.
// It builds the provider from the same options the actor host uses, so a mismatch between those options and the concrete provider would otherwise only surface at runtime, when an export or import is attempted.
func TestNewActorsProvider(t *testing.T) {
	originalConfig := common.EnvConfig
	t.Cleanup(func() {
		common.EnvConfig = originalConfig
	})
	dir := t.TempDir()
	common.EnvConfig.DbConnectionString = dir

	provider, err := NewActorsProvider(t.Context(), ActorsProviderOptions(nil))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = provider.Close()
	})

	// Init applies the actor host's schema migrations in francis.db, so an export also works against a database the actor host has never run against
	db, err := gorm.Open(sqlite.Open("file:"+filepath.Join(dir, "francis.db")+"?mode=ro"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			_ = sqlDB.Close()
		}
	})
	var tables int64
	err = db.Raw(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name LIKE 'francis_%'`).Scan(&tables).Error
	require.NoError(t, err)
	require.Positive(t, tables, "the provider must create the actor host's own tables")

	// Even an empty cluster produces a valid backup stream, which an import can restore
	buf := &bytes.Buffer{}
	err = provider.Backup(t.Context(), buf)
	require.NoError(t, err)
	require.Contains(t, buf.String(), "francis-backup")

	err = provider.Restore(t.Context(), bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)
}

func TestWaitForPreviousInstance(t *testing.T) {
	originalConfig := common.EnvConfig
	t.Cleanup(func() {
		common.EnvConfig = originalConfig
	})
	common.EnvConfig.DbConnectionString = t.TempDir()

	provider, err := NewActorsProvider(t.Context(), ActorsProviderOptions(nil))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = provider.Close()
	})
	host, err := provider.RegisterHost(t.Context(), components.RegisterHostReq{Address: "127.0.0.1:1"})
	require.NoError(t, err)

	// While the other instance counts as running, the wait only ends with its context
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, waitForPreviousInstance(ctx, nil), context.DeadlineExceeded)

	require.NoError(t, provider.UnregisterHost(t.Context(), host.HostID, components.UnregisterHostOpts{}))
	require.NoError(t, waitForPreviousInstance(t.Context(), nil))

	// Starting while a command has exclusive access would change the database under it
	_, err = provider.AcquireExclusiveLease(t.Context(), "import", time.Minute)
	require.NoError(t, err)
	require.ErrorIs(t, waitForPreviousInstance(t.Context(), nil), components.ErrClusterLocked)
}

func TestRateLimitersRememberClientsUntilTheirBurstRefills(t *testing.T) {
	testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		actors, err := (&NewActorsOpts{}).registerRateLimiters(h)
		require.NoError(t, err)

		for _, p := range middleware.RateLimitPolicies() {
			refill := time.Duration(p.Burst) * p.Per / time.Duration(p.Rate)
			require.GreaterOrEqual(t, actors[p.Name].RegisterOptions().IdleTimeout, refill, p.Name)
		}
	})
}

// testCAPEM returns a self-signed CA certificate in PEM form, standing in for the cluster CA an operator would pin with FRANCIS_CA
func testCAPEM(t *testing.T) []byte {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-cluster-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	require.NoError(t, err)

	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
