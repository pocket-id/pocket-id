package common

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/caarlos0/env/v11"
	sloggin "github.com/gin-contrib/slog"
	_ "github.com/joho/godotenv/autoload"

	"github.com/pocket-id/pocket-id/backend/internal/utils/crypto"
)

type (
	AppEnv                            string
	DbProvider                        string
	TrustProxyConfig                  []string
	FrameAncestorsConfig              []string
	DismissSQLiteStorageWarningConfig bool
)

const (
	// TracerName should be passed to otel.Tracer, trace.SpanFromContext when creating custom spans.
	TracerName = "github.com/pocket-id/pocket-id/backend/tracing"
	// dismissSQLiteStorageWarningPhrase is the exact phrase DISMISS_SQLITE_STORAGE_WARNING must be set to to suppress the warning (matched case-insensitive)
	dismissSQLiteStorageWarningPhrase = "i accept the risks"
)

const (
	AppEnvProduction        AppEnv     = "production"
	AppEnvDevelopment       AppEnv     = "development"
	AppEnvTest              AppEnv     = "test"
	DbProviderSqlite        DbProvider = "sqlite"
	DbProviderPostgres      DbProvider = "postgres"
	MaxMindGeoLiteCityUrl   string     = "https://download.maxmind.com/app/geoip_download?edition_id=GeoLite2-City&license_key=%s&suffix=tar.gz"
	defaultSqliteConnString string     = "data"
	defaultFsUploadPath     string     = "data/uploads"
	AppUrl                  string     = "http://localhost:1411"

	// URLDisabled is the ICON_LIBRARY_URL, FIDO_MDS_URL or FIDO_CMDS_URL value that keeps Pocket ID from ever contacting that source
	URLDisabled string = "disabled"
	// DefaultIconLibraryURL serves the selfh.st icon collection through jsDelivr
	DefaultIconLibraryURL string = "https://cdn.jsdelivr.net/gh/selfhst/icons@main"
	// DefaultFidoMetadataURL is the FIDO Alliance Metadata Service that passkey attestations are verified against
	DefaultFidoMetadataURL string = "https://mds.fidoalliance.org"
	// DefaultFidoConvenienceMetadataURL is the FIDO Alliance Convenience Metadata Service that the names and icons of passkey authenticators come from
	DefaultFidoConvenienceMetadataURL string = "https://c-mds.fidoalliance.org/"

	// FrancisRuntimeEmbedded is the FRANCIS_RUNTIME_ADDRESS value that keeps the Francis actor runtime embedded in the Pocket ID process
	FrancisRuntimeEmbedded string = "embedded"
	// francisHostPSKMinLength is the min length for the host bootstrap pre-shared key for Francis
	francisHostPSKMinLength int = 16
)

type EnvConfigSchema struct {
	AppEnv                    AppEnv `env:"APP_ENV" options:"toLower"`
	EncryptionKey             []byte `env:"ENCRYPTION_KEY" options:"file"`
	AppURL                    string `env:"APP_URL" options:"toLower,trimTrailingSlash"`
	PreviousAppURL            string `env:"PREVIOUS_APP_URL" options:"toLower,trimTrailingSlash"`
	DbProvider                DbProvider
	DbConnectionString        string           `env:"DB_CONNECTION_STRING" options:"file"`
	TrustProxy                TrustProxyConfig `env:"TRUST_PROXY"`
	ProxyProtocol             TrustProxyConfig `env:"PROXY_PROTOCOL"`
	TrustedPlatform           string           `env:"TRUSTED_PLATFORM"`
	AuditLogRetentionDays     int              `env:"AUDIT_LOG_RETENTION_DAYS"`
	AnalyticsDisabled         bool             `env:"ANALYTICS_DISABLED"`
	AllowDowngrade            bool             `env:"ALLOW_DOWNGRADE"`
	AllowInsecureCallbackURLs bool             `env:"ALLOW_INSECURE_CALLBACK_URLS"`
	InternalAppURL            string           `env:"INTERNAL_APP_URL"`
	UiConfigDisabled          bool             `env:"UI_CONFIG_DISABLED"`
	DisableRateLimiting       bool             `env:"DISABLE_RATE_LIMITING"`
	VersionCheckDisabled      bool             `env:"VERSION_CHECK_DISABLED"`
	StaticApiKey              string           `env:"STATIC_API_KEY" options:"file"`

	// AuditLogStreamURL is the HTTP collector, such as a SIEM, that audit events are shipped to, and leaving it empty turns the stream off
	AuditLogStreamURL        string `env:"AUDIT_LOG_STREAM_URL"`
	AuditLogStreamKey        string `env:"AUDIT_LOG_STREAM_KEY" options:"file"`
	AuditLogStreamAuthHeader string `env:"AUDIT_LOG_STREAM_AUTH_HEADER"`
	AuditLogStreamFormat     string `env:"AUDIT_LOG_STREAM_FORMAT" options:"toLower"`

	// AllowedFrameAncestors lists the origins that may embed Pocket ID in an iframe and sign in with a passkey there
	// Signing in only sticks when they are on the same site as Pocket ID, because its cookies are SameSite=Lax
	AllowedFrameAncestors FrameAncestorsConfig `env:"ALLOWED_FRAME_ANCESTORS"`

	// CachePath is the folder of the files Pocket ID can download or render again, like the GeoLite database and the default profile pictures
	// It should preferably be local to each replica
	// Files in this folder do not need to be placed on persistent storage
	CachePath string `env:"CACHE_PATH"`

	FileBackend                     string `env:"FILE_BACKEND" options:"toLower"`
	UploadPath                      string `env:"UPLOAD_PATH"`
	S3Bucket                        string `env:"S3_BUCKET"`
	S3Region                        string `env:"S3_REGION"`
	S3Endpoint                      string `env:"S3_ENDPOINT"`
	S3AccessKeyID                   string `env:"S3_ACCESS_KEY_ID"`
	S3SecretAccessKey               string `env:"S3_SECRET_ACCESS_KEY" options:"file"`
	S3ForcePathStyle                bool   `env:"S3_FORCE_PATH_STYLE"`
	S3DisableDefaultIntegrityChecks bool   `env:"S3_DISABLE_DEFAULT_INTEGRITY_CHECKS"`

	Port            string `env:"PORT"`
	Host            string `env:"HOST" options:"toLower"`
	UnixSocket      string `env:"UNIX_SOCKET"`
	UnixSocketMode  string `env:"UNIX_SOCKET_MODE"`
	SystemdSocket   bool   `env:"SYSTEMD_SOCKET"`
	LocalIPv6Ranges string `env:"LOCAL_IPV6_RANGES"`

	// The OutboundAllowedHosts* fields list the private or reserved destinations each feature's requests to admin- or third-party-controlled URLs may reach
	// Each value is a comma-separated list of IP addresses, CIDR ranges, hostnames ("*.example.com" matches subdomains) and the keywords "private", "loopback" and "none"
	OutboundAllowedHostsClientLogo        string `env:"OUTBOUND_ALLOWED_HOSTS_CLIENT_LOGO"`
	OutboundAllowedHostsClientMetadata    string `env:"OUTBOUND_ALLOWED_HOSTS_CLIENT_METADATA"`
	OutboundAllowedHostsSCIM              string `env:"OUTBOUND_ALLOWED_HOSTS_SCIM"`
	OutboundAllowedHostsBackchannelLogout string `env:"OUTBOUND_ALLOWED_HOSTS_BACKCHANNEL_LOGOUT"`
	OutboundAllowedHostsFederatedJWKS     string `env:"OUTBOUND_ALLOWED_HOSTS_FEDERATED_JWKS"`
	OutboundAllowedHostsLDAPPicture       string `env:"OUTBOUND_ALLOWED_HOSTS_LDAP_PICTURE"`
	OutboundAllowedHostsApplicationImage  string `env:"OUTBOUND_ALLOWED_HOSTS_APPLICATION_IMAGE"`

	// TLS cert and key need special treatment with fsnotify, so we aren't using `options:"file"`
	TLSCert     string `env:"TLS_CERT"`
	TLSKey      string `env:"TLS_KEY"`
	TLSCertFile string `env:"TLS_CERT_FILE"`
	TLSKeyFile  string `env:"TLS_KEY_FILE"`

	// The asset paths point to files that replace the logos, favicon, square logo, email logo, background image, default profile picture and title font, which can then no longer be changed in the UI
	LogoLightPath             string `env:"LOGO_LIGHT_PATH"`
	LogoDarkPath              string `env:"LOGO_DARK_PATH"`
	EmailLogoPath             string `env:"EMAIL_LOGO_PATH"`
	FaviconPath               string `env:"FAVICON_PATH"`
	SquareLogoPath            string `env:"SQUARE_LOGO_PATH"`
	BackgroundImagePath       string `env:"BACKGROUND_IMAGE_PATH"`
	DefaultProfilePicturePath string `env:"DEFAULT_PROFILE_PICTURE_PATH"`
	FontPath                  string `env:"FONT_PATH"`

	MaxMindLicenseKey string `env:"MAXMIND_LICENSE_KEY" options:"file"`
	GeoLiteDBPath     string `env:"GEOLITE_DB_PATH"`
	GeoLiteDBUrl      string `env:"GEOLITE_DB_URL"`
	// CloudflareLocationHeaders trusts location headers supplied by a Cloudflare proxy instead of using GeoLite
	CloudflareLocationHeaders bool `env:"CLOUDFLARE_LOCATION_HEADERS"`

	// IconLibraryURL is the base URL of the icon collection admins can pick client logos from
	// It must serve index.json and the svg and png directories in the same layout as the selfh.st/icons repository
	// Setting it to "disabled" turns the icon library off, so Pocket ID never contacts it
	IconLibraryURL string `env:"ICON_LIBRARY_URL" options:"trimTrailingSlash"`

	// FidoMetadataURL is where the FIDO metadata for passkey attestation is downloaded from and refreshed, once for all replicas and only while attestation is required
	// Setting it to "disabled" never downloads it, so the blob has to be placed at fido/mds.jwt in the file storage by hand, e.g. on air-gapped installs
	FidoMetadataURL string `env:"FIDO_MDS_URL"`

	// FidoConvenienceMetadataURL is where the names and icons of passkey authenticators are downloaded from and refreshed weekly, once for all replicas
	// Setting it to "disabled" never downloads them, so passkeys get generic names and no icons unless the blob is placed at fido/c-mds.json in the file storage by hand
	FidoConvenienceMetadataURL string `env:"FIDO_CMDS_URL"`

	// ClusterAddress and ClusterPort are where this replica listens for the other replicas, which also reach it at that address
	ClusterPort    string `env:"CLUSTER_PORT"`
	ClusterAddress string `env:"CLUSTER_ADDRESS" options:"toLower"`

	// FrancisRuntimeAddress selects where the Francis actor runtime lives
	// When set to "embedded" (the default), Pocket ID runs the runtime inside its own process
	// Any other value is the address (or a comma-separated list of addresses) of a standalone Francis runtime to connect to
	FrancisRuntimeAddress string `env:"FRANCIS_RUNTIME_ADDRESS" options:"toLower"`
	// FrancisHostPSK is the pre-shared key Pocket ID presents to a standalone Francis runtime when joining the cluster
	// It must match the "bootstrap.hostPSK" value in the runtime's own configuration
	// At most one of FrancisHostPSK and FrancisHostJWTFile can be set, and without either Pocket ID presents the key DerivedFrancisHostPSK returns
	FrancisHostPSK []byte `env:"FRANCIS_HOST_PSK" options:"file"`
	// FrancisHostJWTFile is the path to a file holding the bearer token Pocket ID presents to a standalone Francis runtime
	// Note: Unlike the other "_FILE" variables this one keeps the path rather than the contents: the file is re-read on every connection to the runtime, so a rotated token (such as a Kubernetes projected service account token) is picked up without restarting Pocket ID
	FrancisHostJWTFile string `env:"FRANCIS_HOST_JWT_FILE"`
	// FrancisCA is the PEM-encoded cluster CA of a standalone Francis runtime, which Pocket ID pins before its first connection
	// Leaving it empty makes Pocket ID trust the certificate the runtime presents on the first connection, which is vulnerable to an attacker intercepting that connection
	FrancisCA []byte `env:"FRANCIS_CA" options:"file"`

	// HAEnabled turns on high-availability mode, allowing more than one replica of Pocket ID to run against the same database at once
	HAEnabled bool `env:"HA_ENABLED"`

	LogLevel string `env:"LOG_LEVEL" options:"toLower"`
	LogJSON  bool   `env:"LOG_JSON"`

	// LogQueryArgs includes the values of SQL query parameters in traces and in the query logs printed when LogLevel is "debug"
	// Note that these may can contain sensitive data
	LogQueryArgs bool `env:"LOG_QUERY_ARGS"`

	// This is true when DISMISS_SQLITE_STORAGE_WARNING is the exact confirmation phrase set in the constant above
	// Note: this is omitted from the general list of environment variables in the docs, and documented only in the SQLite-specific section
	DismissSQLiteStorageWarning DismissSQLiteStorageWarningConfig `env:"DISMISS_SQLITE_STORAGE_WARNING"`

	/*** Internal properties ***/

	// francisAddresses contains the runtime addresses parsed out of FrancisRuntimeAddress, and is empty when the actor runtime is embedded
	// It is automatically derived from FrancisRuntimeAddress
	francisAddresses []string
}

var EnvConfig = defaultConfig()

func init() {
	err := parseEnvConfig()
	if err != nil {
		slog.Error("Configuration error", slog.Any("error", err))
		os.Exit(1)
	}
}

func defaultConfig() EnvConfigSchema {
	return EnvConfigSchema{
		AppEnv:                     AppEnvProduction,
		LogLevel:                   "info",
		DbProvider:                 "sqlite",
		FileBackend:                "filesystem",
		CachePath:                  "cache",
		AuditLogRetentionDays:      90,
		AppURL:                     AppUrl,
		Port:                       "1411",
		Host:                       "0.0.0.0",
		ClusterPort:                "1414",
		ClusterAddress:             "0.0.0.0",
		FrancisRuntimeAddress:      FrancisRuntimeEmbedded,
		GeoLiteDBUrl:               MaxMindGeoLiteCityUrl,
		IconLibraryURL:             DefaultIconLibraryURL,
		FidoMetadataURL:            DefaultFidoMetadataURL,
		FidoConvenienceMetadataURL: DefaultFidoConvenienceMetadataURL,
		// These targets usually run next to Pocket ID on the same Docker network, cluster or LAN
		OutboundAllowedHostsSCIM:              "private,loopback",
		OutboundAllowedHostsBackchannelLogout: "private,loopback",
		OutboundAllowedHostsFederatedJWKS:     "private,loopback",
	}
}

func parseEnvConfig() error {
	parsers := map[reflect.Type]env.ParserFunc{
		reflect.TypeFor[[]byte](): func(value string) (any, error) {
			return []byte(value), nil
		},
	}

	err := env.ParseWithOptions(&EnvConfig, env.Options{
		FuncMap: parsers,
	})
	if err != nil {
		return fmt.Errorf("error parsing env config: %w", err)
	}

	err = prepareEnvConfig(&EnvConfig)
	if err != nil {
		return fmt.Errorf("error preparing env config: %w", err)
	}

	return nil

}

// ValidateEnvConfig checks the EnvConfig for required fields and valid values
func ValidateEnvConfig(config *EnvConfigSchema) error {
	if shouldSkipEnvValidation(os.Args) {
		return nil
	}

	_, err := sloggin.ParseLevel(config.LogLevel)
	if err != nil {
		return errors.New("invalid LOG_LEVEL value. Must be 'debug', 'info', 'warn' or 'error'")
	}

	// Check required properties
	if len(config.EncryptionKey) < 16 {
		return errors.New("ENCRYPTION_KEY must be at least 16 bytes long")
	}

	if config.SystemdSocket && config.UnixSocket != "" {
		return errors.New("SYSTEMD_SOCKET and UNIX_SOCKET are mutually exclusive")
	}
	if len(config.ProxyProtocol) > 0 && config.UnixSocket != "" {
		return errors.New("PROXY_PROTOCOL and UNIX_SOCKET are mutually exclusive")
	}

	if config.AuditLogRetentionDays <= 0 {
		return errors.New("AUDIT_LOG_RETENTION_DAYS must be greater than 0")
	}

	if config.StaticApiKey != "" && len(config.StaticApiKey) < 16 {
		return errors.New("when set, STATIC_API_KEY must be at least 16 characters long")
	}

	// Without a URL the stream is off, so its other settings would be ignored without anyone noticing that no events are shipped
	// The audit log module validates the values themselves when it sets up the stream
	if config.AuditLogStreamURL == "" && (config.AuditLogStreamKey != "" || config.AuditLogStreamAuthHeader != "" || config.AuditLogStreamFormat != "") {
		return errors.New("AUDIT_LOG_STREAM_KEY, AUDIT_LOG_STREAM_AUTH_HEADER and AUDIT_LOG_STREAM_FORMAT require AUDIT_LOG_STREAM_URL")
	}

	// Prepare the DB config
	err = prepareDbConfig(config)
	if err != nil {
		return err
	}

	// Replicas can only share a database server, not a SQLite file on their local disks
	if config.HAEnabled && config.DbProvider != DbProviderPostgres {
		return errors.New("high-availability mode requires a PostgreSQL database")
	}

	// Resolve where the Francis actor runtime lives, which decides whether Pocket ID starts an embedded one
	err = prepareFrancisConfig(config)
	if err != nil {
		return err
	}

	err = resolveClusterAddress(config)
	if err != nil {
		return err
	}

	// Validate other required options
	err = validateAppURLs(config)
	if err != nil {
		return err
	}

	err = validateFileBackend(config)
	if err != nil {
		return err
	}

	// The GeoLite database can be downloaded again, so it belongs in the cache folder unless a path is set
	if config.GeoLiteDBPath == "" {
		config.GeoLiteDBPath = filepath.Join(config.CachePath, "GeoLite2-City.mmdb")
	}

	err = validateURLOrDisabled("ICON_LIBRARY_URL", &config.IconLibraryURL, DefaultIconLibraryURL)
	if err != nil {
		return err
	}

	err = validateURLOrDisabled("FIDO_MDS_URL", &config.FidoMetadataURL, DefaultFidoMetadataURL)
	if err != nil {
		return err
	}

	err = validateURLOrDisabled("FIDO_CMDS_URL", &config.FidoConvenienceMetadataURL, DefaultFidoConvenienceMetadataURL)
	if err != nil {
		return err
	}

	err = validateLocalIPv6Ranges(config.LocalIPv6Ranges)
	if err != nil {
		return err
	}

	err = validateTLSConfig(config)
	if err != nil {
		return err
	}

	return nil
}

// prepareDbConfig picks the database provider from the connection string, which for SQLite names the folder of the database files
func prepareDbConfig(config *EnvConfigSchema) error {
	switch {
	case config.DbConnectionString == "":
		config.DbProvider = DbProviderSqlite
		config.DbConnectionString = defaultSqliteConnString
	case strings.HasPrefix(config.DbConnectionString, "postgres://") || strings.HasPrefix(config.DbConnectionString, "postgresql://"):
		config.DbProvider = DbProviderPostgres
		return nil
	default:
		config.DbProvider = DbProviderSqlite
	}

	// Before v3 the value named the database file, which would otherwise quietly start an empty installation in a folder of that name
	dir := config.SqliteFolder()
	info, err := os.Stat(dir)
	isFile := err == nil && info.Mode().IsRegular()
	switch strings.ToLower(filepath.Ext(dir)) {
	case ".db", ".sqlite", ".sqlite3":
		isFile = true
	}
	if isFile {
		return fmt.Errorf("DB_CONNECTION_STRING must be the folder of the SQLite databases instead of a database file: set it to '%s' and make sure the database file in it is named pocket-id.db", filepath.Dir(dir))
	}
	return nil
}

// SqliteFolder returns the folder of the SQLite database files, which DB_CONNECTION_STRING names along with optional query parameters
func (c *EnvConfigSchema) SqliteFolder() string {
	dir, _, _ := strings.Cut(strings.TrimPrefix(c.DbConnectionString, "file:"), "?")
	return dir
}

// SqliteConnString returns the connection string of one SQLite database file in the folder DB_CONNECTION_STRING names, with the query parameters set there
// Pocket ID keeps its data in pocket-id.db and the embedded Francis runtime in francis.db, so neither blocks the other's writes
func (c *EnvConfigSchema) SqliteConnString(file string) string {
	_, query, _ := strings.Cut(c.DbConnectionString, "?")
	connString := "file:" + filepath.Join(c.SqliteFolder(), file)
	if query != "" {
		connString += "?" + query
	}
	return connString
}

// prepareFrancisConfig resolves FRANCIS_RUNTIME_ADDRESS into the list of standalone runtime addresses Pocket ID connects to
// An empty value or the "embedded" constant keeps the actor runtime inside the Pocket ID process, and leaves the address list empty
func prepareFrancisConfig(config *EnvConfigSchema) error {
	config.francisAddresses = nil

	value := strings.TrimSpace(config.FrancisRuntimeAddress)
	if value == "" || value == FrancisRuntimeEmbedded {
		return nil
	}

	// Any other value is one address, or a comma-separated list of addresses, of the standalone runtime replicas
	// Pocket ID dials them directly rather than resolving a service record, so each one must carry an explicit port
	parts := strings.Split(value, ",")
	addresses := make([]string, 0, len(parts))
	for _, address := range parts {
		address = strings.TrimSpace(address)
		if address == "" {
			continue
		}

		_, port, err := net.SplitHostPort(address)
		if err != nil || port == "" {
			return fmt.Errorf("invalid address '%s' in FRANCIS_RUNTIME_ADDRESS: addresses must be in the 'host:port' format", address)
		}

		addresses = append(addresses, address)
	}

	if len(addresses) == 0 {
		return errors.New("FRANCIS_RUNTIME_ADDRESS does not contain any address")
	}

	// Credentials have to match the runtime's byte-for-byte, and reading one from a file (including a container secret) usually leaves a trailing newline behind, so surrounding whitespace is never meaningful here
	config.FrancisHostPSK = bytes.TrimSpace(config.FrancisHostPSK)

	err := validateFrancisBootstrap(config)
	if err != nil {
		return err
	}

	// Without a credential Pocket ID presents the key derived from its encryption key, which a runtime configured by "pocket-id francis-runtime-config" expects
	if len(config.FrancisHostPSK) == 0 && config.FrancisHostJWTFile == "" {
		config.FrancisHostPSK, err = config.DerivedFrancisHostPSK()
		if err != nil {
			return err
		}
	}

	config.francisAddresses = addresses

	return nil
}

// interfaceAddrs lists the IP addresses of this machine, and is replaced in tests
var interfaceAddrs = net.InterfaceAddrs

// resolveClusterAddress replaces the wildcard default of CLUSTER_ADDRESS with an address the hosts of the cluster can dial, since Francis advertises it to them and rejects the wildcard
// Every replica would otherwise register the same wildcard or loopback address, which the cluster only admits once
func resolveClusterAddress(config *EnvConfigSchema) error {
	// ParseIP returns nil for a hostname, which is neither loopback nor unspecified
	ip := net.ParseIP(config.ClusterAddress)

	// A replica that runs alone is the only host its cluster admits, so nothing ever dials it and it can listen on loopback only
	if !config.HAEnabled && config.HasEmbeddedFrancisRuntime() {
		if config.ClusterAddress == "" || ip.IsUnspecified() {
			config.ClusterAddress = "127.0.0.1"
			if ip != nil && ip.To4() == nil {
				config.ClusterAddress = "::1"
			}
		}
		return nil
	}

	// A loopback address can only have been set on purpose, and no other host can reach it
	if config.ClusterAddress == "localhost" || ip.IsLoopback() {
		return fmt.Errorf("CLUSTER_ADDRESS must be an address the other replicas can reach this one at when HA_ENABLED is true or FRANCIS_RUNTIME_ADDRESS points to a standalone runtime, but it is the loopback address '%s'", config.ClusterAddress)
	}

	// Keep a configured hostname or IP, and detect one only in place of the wildcard default
	if config.ClusterAddress != "" && !ip.IsUnspecified() {
		return nil
	}

	// A pod or container usually has a single IP, which is the one the other replicas reach it at
	addrs, err := interfaceAddrs()
	if err != nil {
		return fmt.Errorf("failed to list the network addresses to detect CLUSTER_ADDRESS: %w", err)
	}
	var ipv4, ipv6 []string
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || !ipNet.IP.IsGlobalUnicast() {
			continue
		}
		if ipNet.IP.To4() != nil {
			ipv4 = append(ipv4, ipNet.IP.String())
		} else {
			ipv6 = append(ipv6, ipNet.IP.String())
		}
	}

	// Dual-stack pods have one address of each family, of which IPv4 is preferred
	candidates := ipv4
	if len(candidates) == 0 {
		candidates = ipv6
	}
	switch len(candidates) {
	case 1:
		config.ClusterAddress = candidates[0]
		return nil
	case 0:
		return errors.New("failed to detect the address the other replicas reach this one at: set CLUSTER_ADDRESS")
	default:
		return fmt.Errorf("failed to detect the address the other replicas reach this one at, as this machine has several (%s): set CLUSTER_ADDRESS to one of them", strings.Join(candidates, ", "))
	}
}

// validateFrancisBootstrap checks the credential Pocket ID presents when joining a standalone Francis runtime
// The runtime admits a host through exactly one bootstrap method, so configuring more than one is a configuration error rather than something to resolve by picking a winner
func validateFrancisBootstrap(config *EnvConfigSchema) error {
	if len(config.FrancisHostPSK) > 0 && config.FrancisHostJWTFile != "" {
		return errors.New("only one host bootstrap method may be configured, but FRANCIS_HOST_PSK and FRANCIS_HOST_JWT_FILE are both set")
	}

	// Francis rejects a shorter key, so checking the length here turns that into a configuration error at startup
	if len(config.FrancisHostPSK) > 0 && len(config.FrancisHostPSK) < francisHostPSKMinLength {
		return fmt.Errorf("FRANCIS_HOST_PSK must be at least %d bytes long", francisHostPSKMinLength)
	}

	// A token read on every connection is useless if the file is not there when Pocket ID starts
	if config.FrancisHostJWTFile != "" {
		_, err := os.Stat(config.FrancisHostJWTFile)
		if err != nil {
			return fmt.Errorf("FRANCIS_HOST_JWT_FILE not found: %w", err)
		}
	}

	return nil
}

// DerivedFrancisHostPSK returns the host bootstrap key derived from the encryption key
// Pocket ID presents it to a standalone Francis runtime when no credential is configured, and "pocket-id francis-runtime-config" writes it into the configuration of the runtime, so the two match with nothing to keep in sync
// Note: changing the seed is a breaking change
func (c *EnvConfigSchema) DerivedFrancisHostPSK() ([]byte, error) {
	key, err := crypto.DeriveKey(c.EncryptionKey, "pocketid/francis-host-psk")
	if err != nil {
		return nil, fmt.Errorf("failed to derive the Francis host key: %w", err)
	}
	return hex.AppendEncode(nil, key), nil
}

// HasEmbeddedFrancisRuntime returns true when Pocket ID runs the Francis actor runtime inside its own process, which is the case unless FRANCIS_RUNTIME_ADDRESS points to a standalone runtime
// AssetFile is an application asset file set with an environment variable
type AssetFile struct {
	Variable string
	Path     string
}

// AssetFiles returns the application asset files set in the environment, keyed by asset name
func (c *EnvConfigSchema) AssetFiles() map[string]AssetFile {
	files := map[string]AssetFile{
		"logoLight":               {"LOGO_LIGHT_PATH", c.LogoLightPath},
		"logoDark":                {"LOGO_DARK_PATH", c.LogoDarkPath},
		"logoEmail":               {"EMAIL_LOGO_PATH", c.EmailLogoPath},
		"favicon":                 {"FAVICON_PATH", c.FaviconPath},
		"squareLogo":              {"SQUARE_LOGO_PATH", c.SquareLogoPath},
		"background":              {"BACKGROUND_IMAGE_PATH", c.BackgroundImagePath},
		"default-profile-picture": {"DEFAULT_PROFILE_PICTURE_PATH", c.DefaultProfilePicturePath},
		"font":                    {"FONT_PATH", c.FontPath},
	}
	maps.DeleteFunc(files, func(_ string, f AssetFile) bool { return f.Path == "" })
	return files
}

func (c *EnvConfigSchema) HasEmbeddedFrancisRuntime() bool {
	return len(c.francisAddresses) == 0
}

// FrancisAddresses returns the value of francisAddresses
func (c *EnvConfigSchema) FrancisAddresses() []string {
	return c.francisAddresses
}

func validateAppURLs(config *EnvConfigSchema) error {
	if err := validateURLWithoutPath(config.AppURL, "APP_URL"); err != nil {
		return err
	}

	if config.PreviousAppURL != "" {
		err := validatePreviousAppURL(config)
		if err != nil {
			return err
		}
	}

	// Derive INTERNAL_APP_URL from APP_URL if not set; validate only when provided
	if config.InternalAppURL == "" {
		config.InternalAppURL = config.AppURL
		return nil
	}

	return validateURLWithoutPath(config.InternalAppURL, "INTERNAL_APP_URL")
}

// validatePreviousAppURL only accepts an address whose passkeys browsers let APP_URL use, because they look up the permission at https://<previous domain>/.well-known/webauthn
func validatePreviousAppURL(config *EnvConfigSchema) error {
	previousURL, err := url.Parse(config.PreviousAppURL)
	if err != nil {
		return errors.New("PREVIOUS_APP_URL is not a valid URL")
	}
	if config.PreviousAppURL != "https://"+previousURL.Hostname() {
		return errors.New("PREVIOUS_APP_URL must be an HTTPS URL without a port or path")
	}

	appURL, err := url.Parse(config.AppURL)
	if err != nil {
		return err
	}
	if previousURL.Hostname() == appURL.Hostname() {
		return errors.New("PREVIOUS_APP_URL must have a different domain than APP_URL")
	}

	return nil
}

// PreviousDomain is the domain of PREVIOUS_APP_URL, and empty unless Pocket ID is moving to a new domain
func (c *EnvConfigSchema) PreviousDomain() string {
	return strings.TrimPrefix(c.PreviousAppURL, "https://")
}

func validateURLWithoutPath(rawURL, envName string) error {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("%s is not a valid URL", envName)
	}
	if parsedURL.Path != "" {
		return fmt.Errorf("%s must not contain a path", envName)
	}

	return nil
}

// validateURLOrDisabled checks that the value of the env var named key is either "disabled" or an absolute HTTP(S) URL, and falls back to defaultURL when it is empty
func validateURLOrDisabled(key string, value *string, defaultURL string) error {
	switch {
	case *value == "":
		*value = defaultURL
		return nil
	case strings.EqualFold(*value, URLDisabled):
		*value = URLDisabled
		return nil
	}

	parsedURL, err := url.Parse(*value)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return fmt.Errorf("%s must be an HTTP or HTTPS URL, or 'disabled'", key)
	}

	return nil
}

// IconLibraryEnabled reports whether admins can pick client logos from the icon library
func (c *EnvConfigSchema) IconLibraryEnabled() bool {
	return c.IconLibraryURL != URLDisabled
}

func validateFileBackend(config *EnvConfigSchema) error {
	switch config.FileBackend {
	case "s3", "database":
		return nil
	case "", "filesystem", "shared-filesystem":
		// Every replica would keep the files uploaded to it on its own disk, unless the operator vouches that they all mount the same folder
		if config.HAEnabled && config.FileBackend != "shared-filesystem" {
			return errors.New("FILE_BACKEND=filesystem can't be used with HA_ENABLED, because each replica stores uploads on its own disk; use 's3', 'database', or 'shared-filesystem' if every replica mounts the same UPLOAD_PATH, such as a ReadWriteMany volume")
		}
		if config.UploadPath == "" {
			config.UploadPath = defaultFsUploadPath
		}
		return nil
	default:
		return errors.New("invalid FILE_BACKEND value. Must be 'filesystem', 'shared-filesystem', 'database', or 's3'")
	}
}

func validateLocalIPv6Ranges(localIPv6Ranges string) error {
	ranges := strings.SplitSeq(localIPv6Ranges, ",")
	for rangeStr := range ranges {
		rangeStr = strings.TrimSpace(rangeStr)
		if rangeStr == "" {
			continue
		}

		if err := validateLocalIPv6Range(rangeStr); err != nil {
			return err
		}
	}

	return nil
}

func validateLocalIPv6Range(rangeStr string) error {
	_, ipNet, err := net.ParseCIDR(rangeStr)
	if err != nil {
		return fmt.Errorf("invalid LOCAL_IPV6_RANGES '%s': %w", rangeStr, err)
	}

	if ipNet.IP.To4() != nil {
		return fmt.Errorf("range '%s' is not a valid IPv6 range", rangeStr)
	}

	return nil
}

func validateTLSConfig(config *EnvConfigSchema) error {
	inlineConfigured := config.TLSCert != "" || config.TLSKey != ""
	fileConfigured := config.TLSCertFile != "" || config.TLSKeyFile != ""

	if inlineConfigured && fileConfigured {
		return errors.New("TLS_CERT and TLS_KEY cannot be combined with TLS_CERT_FILE or TLS_KEY_FILE")
	}

	switch {
	case config.TLSCert != "" && config.TLSKey == "":
		return errors.New("TLS_KEY must be set when TLS_CERT is set")
	case config.TLSCert == "" && config.TLSKey != "":
		return errors.New("TLS_CERT must be set when TLS_KEY is set")
	case config.TLSCertFile != "" && config.TLSKeyFile == "":
		return errors.New("TLS_KEY_FILE must be set when TLS_CERT_FILE is set")
	case config.TLSCertFile == "" && config.TLSKeyFile != "":
		return errors.New("TLS_CERT_FILE must be set when TLS_KEY_FILE is set")
	}

	if config.TLSCertFile != "" && config.TLSKeyFile != "" {
		if _, err := os.Stat(config.TLSCertFile); err != nil {
			return fmt.Errorf("TLS_CERT_FILE not found: %w", err)
		}
	}

	if config.TLSCertFile != "" && config.TLSKeyFile != "" {
		if _, err := os.Stat(config.TLSKeyFile); err != nil {
			return fmt.Errorf("TLS_KEY_FILE not found: %w", err)
		}
	}

	return nil

}

func shouldSkipEnvValidation(args []string) bool {
	for _, arg := range args[1:] {
		switch arg {
		case "-h", "--help", "help", "version":
			return true
		}
	}

	return false
}

// prepareEnvConfig processes special options for EnvConfig fields
func prepareEnvConfig(config *EnvConfigSchema) error {
	val := reflect.ValueOf(config).Elem()
	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		fieldType := typ.Field(i)

		optionsTag := fieldType.Tag.Get("options")
		options := strings.SplitSeq(optionsTag, ",")

		for option := range options {
			switch option {
			case "toLower":
				if field.Kind() == reflect.String {
					field.SetString(strings.ToLower(field.String()))
				}
			case "file":
				err := resolveFileBasedEnvVariable(field, fieldType)
				if err != nil {
					return err
				}
			case "trimTrailingSlash":
				if field.Kind() == reflect.String {
					field.SetString(strings.TrimRight(field.String(), "/"))
				}
			}
		}
	}

	return nil
}

// resolveFileBasedEnvVariable checks if an environment variable with the suffix "_FILE" is set,
// reads the content of the file specified by that variable, and sets the corresponding field's value.
func resolveFileBasedEnvVariable(field reflect.Value, fieldType reflect.StructField) error {
	// Only process string and []byte fields
	isString := field.Kind() == reflect.String
	isByteSlice := field.Kind() == reflect.Slice && field.Type().Elem().Kind() == reflect.Uint8
	if !isString && !isByteSlice {
		return nil
	}

	// Only process fields with the "env" tag, ignoring any option that follows the name of the variable
	envVarName, _, _ := strings.Cut(fieldType.Tag.Get("env"), ",")
	if envVarName == "" {
		return nil
	}

	// Load the value from the file referenced by the "_FILE" variable, keeping the value parsed from the environment if that variable is not set
	if isString {
		value, ok, err := LoadStringEnvVarFromFile(envVarName)
		if err != nil || !ok {
			return err
		}

		field.SetString(value)
		return nil
	}

	value, ok, err := LoadEnvVarFromFile(envVarName)
	if err != nil || !ok {
		return err
	}

	field.SetBytes(value)

	return nil
}

func (a AppEnv) IsProduction() bool {
	return a == AppEnvProduction
}

func (a AppEnv) IsTest() bool {
	return a == AppEnvTest
}

func (config *DismissSQLiteStorageWarningConfig) UnmarshalText(text []byte) error {
	// Make lowercase, then replace all - and _ with spaces
	value := strings.ToLower(strings.TrimSpace(string(text)))
	value = strings.ReplaceAll(value, "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	*config = DismissSQLiteStorageWarningConfig(value == dismissSQLiteStorageWarningPhrase)
	return nil
}

func (config *TrustProxyConfig) UnmarshalText(text []byte) error {
	value := strings.TrimSpace(string(text))

	// Support boolean values for completely enabling or disabling trust proxy
	enabled, err := strconv.ParseBool(value)
	if err == nil {
		if enabled {
			*config = TrustProxyConfig{"0.0.0.0/0", "::/0"}
		} else {
			*config = nil
		}

		return nil
	}

	// Normalize and validate each explicit proxy before the server starts
	proxies := strings.Split(value, ",")
	for i, proxy := range proxies {
		proxy = strings.TrimSpace(proxy)
		if net.ParseIP(proxy) == nil {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("invalid proxy IP address or CIDR %q", proxy)
			}
		}
		proxies[i] = proxy
	}

	*config = proxies
	return nil
}

func (config *FrameAncestorsConfig) UnmarshalText(text []byte) error {
	origins := strings.Split(string(text), ",")
	for i, origin := range origins {
		// Accept only a bare origin, because the browser and go-webauthn compare it with the embedding page's origin
		// The characters checked last would end the source list in the Content-Security-Policy header, and net/url accepts them in a host
		u, err := url.Parse(strings.TrimSpace(origin))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(u.Host, ";'*") {
			return fmt.Errorf("invalid frame ancestor %q, it must be an HTTP or HTTPS origin like https://dashboard.example.com", origin)
		}
		origins[i] = strings.ToLower(u.Scheme + "://" + u.Host)
	}

	*config = origins
	return nil
}
