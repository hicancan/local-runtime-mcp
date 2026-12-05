package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hicancan/local-runtime-mcp/internal/oauth"
	"gopkg.in/yaml.v3"
)

const (
	FileName                 = "local-runtime-mcp.yaml"
	DefaultBrowser           = "127.0.0.1:9315"
	DefaultHTTP              = "127.0.0.1:9316"
	DefaultLocal             = "127.0.0.1:9317"
	DefaultWorkflowDirectory = "workflows"
	EnvironmentPrefix        = "LOCAL_RUNTIME_MCP_"
)

const (
	EnvBrowserListen         = EnvironmentPrefix + "BROWSER_LISTEN"
	EnvBrowserToken          = EnvironmentPrefix + "BROWSER_TOKEN"
	EnvLocalListen           = EnvironmentPrefix + "LOCAL_LISTEN"
	EnvLocalToken            = EnvironmentPrefix + "LOCAL_TOKEN"
	EnvClientToken           = EnvironmentPrefix + "CLIENT_TOKEN"
	EnvRemoteToken           = EnvironmentPrefix + "REMOTE_TOKEN"
	EnvOpenAITunnelID        = EnvironmentPrefix + "OPENAI_TUNNEL_ID"
	EnvOpenAIAPIKey          = EnvironmentPrefix + "OPENAI_API_KEY"
	EnvHTTPListen            = EnvironmentPrefix + "HTTP_LISTEN"
	EnvHTTPPublicHost        = EnvironmentPrefix + "HTTP_PUBLIC_HOST"
	EnvHTTPBearerToken       = EnvironmentPrefix + "HTTP_BEARER_TOKEN"
	EnvHTTPAuth              = EnvironmentPrefix + "HTTP_AUTH"
	EnvOAuthOwnerToken       = EnvironmentPrefix + "OAUTH_OWNER_TOKEN"
	EnvCloudflareTunnelToken = EnvironmentPrefix + "CLOUDFLARE_TUNNEL_TOKEN"
	EnvCloudflared           = EnvironmentPrefix + "CLOUDFLARED"
)

var validClientIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidClientID reports whether id is a valid local client identifier.
func ValidClientID(id string) bool {
	return validClientIDPattern.MatchString(id)
}

// ClientTokenEnvVar returns the per-client environment variable name for id.
func ClientTokenEnvVar(id string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(id, "-", "_"))
	return EnvClientToken + "_" + normalized
}

// RemoteTokenEnvVar returns the per-remote-token environment variable name for id.
func RemoteTokenEnvVar(id string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(id, "-", "_"))
	return EnvRemoteToken + "_" + normalized
}

// Config is the complete persistent configuration for one portable runtime.
// It lives beside the executable as local-runtime-mcp.yaml.
type Config struct {
	Browser    Browser    `yaml:"browser,omitempty"`
	Local      Local      `yaml:"local,omitempty"`
	OpenAI     OpenAI     `yaml:"openai,omitempty"`
	HTTP       HTTP       `yaml:"http,omitempty"`
	Cloudflare Cloudflare `yaml:"cloudflare,omitempty"`
	Workflows  Workflows  `yaml:"workflows,omitempty"`
	Grants     Grants     `yaml:"grants,omitempty"`
	// Path is where this configuration was read from, so owner edits made while running (grants) go back there.
	Path string `yaml:"-"`
}

// Local configures the local-only control and client plane (never exposed through tunnels).
type Local struct {
	Listen string `yaml:"listen,omitempty"`
	Token  string `yaml:"token,omitempty"`
}

type Workflows struct {
	Directory string `yaml:"directory,omitempty"`
}

// Grants defines owner authorization across websites, local clients and remote callers.
type Grants struct {
	Web     []WebGrant    `yaml:"web,omitempty"`
	Clients []ClientGrant `yaml:"clients,omitempty"`
	Remote  RemoteGrants  `yaml:"remote,omitempty"`
}

// RemoteGrants is the remote caller catalog. The legacy fields are consumed by
// NormalizeRemoteGrants before use and omitted when the configuration is saved.
type RemoteGrants struct {
	Schema   int             `yaml:"schema,omitempty" json:"-"`
	Callers  []RemoteCaller  `yaml:"callers,omitempty" json:"callers"`
	Bindings []RemoteBinding `yaml:"bindings,omitempty" json:"bindings"`
	OpenAI   RemoteGrant     `yaml:"openai,omitempty" json:"-"`
	HTTP     RemoteGrant     `yaml:"http,omitempty" json:"-"`
	Tokens   []RemoteToken   `yaml:"tokens,omitempty" json:"-"`
}

// RemoteToken authorizes one named remote client on the public HTTP / Cloudflare
// wire (9316) with an independent Bearer token and optional per-token tool bounds.
// When configured alongside OAuth, both OAuth clients and named Bearer tokens
// share the single tunnel while keeping independent identity attribution.
type RemoteToken struct {
	ID        string   `yaml:"id" json:"id"`
	Token     string   `yaml:"token,omitempty" json:"-"`
	Disabled  bool     `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	ReadOnly  bool     `yaml:"read_only,omitempty" json:"read_only,omitempty"`
	Tools     []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	ExpiresAt int64    `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
	// BrowserProfiles are the owner's logged-in profiles this caller may drive, as
	// "<browser_id>/<dir>". The headless sandbox is always available; nothing else is by default.
	BrowserProfiles []string `yaml:"browser_profiles,omitempty" json:"browser_profiles,omitempty"`
}

// RemoteGrant restricts one caller. Workflows mode always enforces the allowlist,
// including an empty list. Legacy read-only restrictions can intersect the allowlist.
type RemoteGrant struct {
	Mode      string   `yaml:"mode,omitempty" json:"mode,omitempty"`
	ReadOnly  bool     `yaml:"read_only,omitempty" json:"read_only,omitempty"`
	Tools     []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	ExpiresAt int64    `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
	// BrowserProfiles are the owner's logged-in profiles this caller may drive, as
	// "<browser_id>/<dir>". The headless sandbox is always available; nothing else is by default.
	BrowserProfiles []string `yaml:"browser_profiles,omitempty" json:"browser_profiles,omitempty"`
}

// ClientGrant authorizes one same-computer native client (such as StuDev Windows)
// on the local-only plane with its own scoped token. It never grants machine MCP control.
type ClientGrant struct {
	ID           string            `yaml:"id" json:"id"`
	Token        string            `yaml:"token,omitempty" json:"-"`
	Disabled     bool              `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	BrowserID    string            `yaml:"browser_id,omitempty" json:"browser_id,omitempty"`
	Capabilities map[string]string `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	ExpiresAt    int64             `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
}

// A web page selects a named capability, never a browser tab or target URL.
// The owner grants a site: its registrable domain with every subdomain under one scheme (https://chaoxing.com covers
// https://mooc1.chaoxing.com), or one exact origin for a local address or a port (http://127.0.0.1:4321).
type WebGrant struct {
	Site         string            `yaml:"site" json:"site"`
	Use          bool              `yaml:"use,omitempty" json:"use,omitempty"`
	Provide      bool              `yaml:"provide,omitempty" json:"provide,omitempty"`
	Mode         string            `yaml:"mode,omitempty" json:"mode,omitempty"` // "capabilities" (default) | "read_only" | "full"
	Capabilities map[string]string `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	// Tools names built-in or non-tab capabilities the owner lends this website.
	Tools     []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	ExpiresAt int64    `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
	// BrowserProfiles are the owner's logged-in profiles this caller may drive, as
	// "<browser_id>/<dir>". The headless sandbox is always available; nothing else is by default.
	BrowserProfiles []string `yaml:"browser_profiles,omitempty" json:"browser_profiles,omitempty"`
}

type Browser struct {
	Listen         string   `yaml:"listen,omitempty"`
	Token          string   `yaml:"token,omitempty"`
	CDPEndpoints   []string `yaml:"cdp_endpoints,omitempty"`
	DisableAutoCDP bool     `yaml:"disable_auto_cdp,omitempty"`
	// DefaultProfile names the owner's profile used when a caller names none, as
	// "<browser_id>/<profile dir>" (for example "edge/Default").
	DefaultProfile string `yaml:"default_profile,omitempty"`
	// StateDir holds what lrmcp keeps about browsers (the sandbox profile and the
	// profile each browser context belongs to); derived from the config location.
	StateDir string `yaml:"-"`
}

type OpenAI struct {
	TunnelID string `yaml:"tunnel_id,omitempty"`
	APIKey   string `yaml:"api_key,omitempty"`
}

type HTTP struct {
	Listen      string       `yaml:"listen,omitempty"`
	PublicHost  string       `yaml:"public_host,omitempty"`
	Auth        string       `yaml:"auth,omitempty"`
	BearerToken string       `yaml:"bearer_token,omitempty"`
	OAuth       oauth.Config `yaml:"oauth,omitempty"`
}

type Cloudflare struct {
	TunnelToken string `yaml:"tunnel_token,omitempty"`
	Binary      string `yaml:"binary,omitempty"`
}

// Overrides contains values explicitly supplied on the command line. Empty
// values mean that the corresponding flag was not supplied.
type Overrides struct {
	BrowserListen         string
	BrowserToken          string
	LocalListen           string
	LocalToken            string
	OpenAITunnelID        string
	OpenAIAPIKey          string
	HTTPListen            string
	HTTPPublicHost        string
	HTTPBearerToken       string
	HTTPAuth              string
	OAuthOwnerToken       string
	CloudflareTunnelToken string
	Cloudflared           string
}

func Default() *Config {
	return &Config{
		Browser: Browser{Listen: DefaultBrowser},
		Local:   Local{Listen: DefaultLocal},
		HTTP:    HTTP{Listen: DefaultHTTP, Auth: "bearer"},
	}
}

// PathForExecutable returns the one configuration path owned by an
// executable. Passing an empty path resolves the current executable.
func PathForExecutable(executable string) (string, error) {
	if executable == "" {
		var err error
		executable, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("find executable: %w", err)
		}
	}
	resolved, err := filepath.Abs(executable)
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	return filepath.Join(filepath.Dir(resolved), FileName), nil
}

// Load reads a fixed configuration path. A missing file yields built-in
// defaults, which keeps stdio usable before optional connections are set up.
func Load(path string) (*Config, error) {
	cfg, err := read(path)
	if err != nil {
		return nil, err
	}
	cfg.NormalizeRemoteGrants()
	return cfg, nil
}

func read(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	cfg := Default()
	if err := decoder.Decode(cfg); err != nil {
		return nil, fmt.Errorf("parse configuration: %w", err)
	}
	applyDefaults(cfg)
	return cfg, nil
}

func resolvePaths(cfg *Config, path string) {
	if cfg.Workflows.Directory != "" && !filepath.IsAbs(cfg.Workflows.Directory) {
		resolved, err := filepath.Abs(filepath.Join(filepath.Dir(path), cfg.Workflows.Directory))
		if err == nil {
			cfg.Workflows.Directory = resolved
		}
	}
}

// Resolve applies the single precedence rule used by every entry point:
// command line overrides environment, environment overrides YAML, and YAML
// overrides built-in defaults.
func Resolve(path string, overrides Overrides) (*Config, error) {
	cfg, err := read(path)
	if err != nil {
		return nil, err
	}
	applyEnvironment(cfg, os.LookupEnv)
	applyOverrides(cfg, overrides)
	applyDefaults(cfg)
	cfg.NormalizeRemoteGrants()
	for i := range cfg.Grants.Remote.Bindings {
		b := &cfg.Grants.Remote.Bindings[i]
		if b.Kind == RemoteBearer && b.Subject != "" {
			if token := os.Getenv(RemoteTokenEnvVar(b.Subject)); token != "" {
				if !ValidRemoteToken(token) {
					return nil, fmt.Errorf("invalid environment credential for remote binding %q", b.ID)
				}
				b.EffectiveDigest = RemoteTokenDigest(token)
			}
		}
	}
	resolvePaths(cfg, path)
	cfg.Path = path
	return cfg, nil
}

func Save(path string, cfg *Config) (string, error) {
	if cfg == nil {
		return "", errors.New("configuration cannot be nil")
	}
	applyDefaults(cfg)
	cfg.NormalizeRemoteGrants()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("encode configuration: %w", err)
	}
	// A configuration kept in a private store and linked beside the executable is
	// replaced at its real location, so the link survives and secrets stay out of the
	// portable directory.
	destination := path
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if destination, err = filepath.EvalSymlinks(path); err != nil {
			return "", fmt.Errorf("resolve linked configuration: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".local-runtime-mcp-*")
	if err != nil {
		return "", err
	}
	temporaryName := temporary.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if err := replaceFile(temporaryName, destination); err != nil {
		return "", err
	}
	committed = true
	return path, nil
}

func applyEnvironment(cfg *Config, lookup func(string) (string, bool)) {
	assign := func(name string, target *string) {
		if value, ok := lookup(name); ok && value != "" {
			*target = value
		}
	}
	assign(EnvBrowserListen, &cfg.Browser.Listen)
	assign(EnvBrowserToken, &cfg.Browser.Token)
	assign(EnvLocalListen, &cfg.Local.Listen)
	assign(EnvLocalToken, &cfg.Local.Token)
	assign(EnvOpenAITunnelID, &cfg.OpenAI.TunnelID)
	assign(EnvOpenAIAPIKey, &cfg.OpenAI.APIKey)
	assign(EnvHTTPListen, &cfg.HTTP.Listen)
	assign(EnvHTTPPublicHost, &cfg.HTTP.PublicHost)
	assign(EnvHTTPBearerToken, &cfg.HTTP.BearerToken)
	assign(EnvHTTPAuth, &cfg.HTTP.Auth)
	assign(EnvOAuthOwnerToken, &cfg.HTTP.OAuth.OwnerToken)
	assign(EnvCloudflareTunnelToken, &cfg.Cloudflare.TunnelToken)
	assign(EnvCloudflared, &cfg.Cloudflare.Binary)
	for i := range cfg.Grants.Clients {
		if len(cfg.Grants.Clients) == 1 {
			assign(EnvClientToken, &cfg.Grants.Clients[i].Token)
		}
		if cfg.Grants.Clients[i].ID != "" {
			assign(ClientTokenEnvVar(cfg.Grants.Clients[i].ID), &cfg.Grants.Clients[i].Token)
		}
	}
}

func applyOverrides(cfg *Config, overrides Overrides) {
	assign := func(value string, target *string) {
		if value != "" {
			*target = value
		}
	}
	assign(overrides.BrowserListen, &cfg.Browser.Listen)
	assign(overrides.BrowserToken, &cfg.Browser.Token)
	assign(overrides.LocalListen, &cfg.Local.Listen)
	assign(overrides.LocalToken, &cfg.Local.Token)
	assign(overrides.OpenAITunnelID, &cfg.OpenAI.TunnelID)
	assign(overrides.OpenAIAPIKey, &cfg.OpenAI.APIKey)
	assign(overrides.HTTPListen, &cfg.HTTP.Listen)
	assign(overrides.HTTPPublicHost, &cfg.HTTP.PublicHost)
	assign(overrides.HTTPBearerToken, &cfg.HTTP.BearerToken)
	assign(overrides.HTTPAuth, &cfg.HTTP.Auth)
	assign(overrides.OAuthOwnerToken, &cfg.HTTP.OAuth.OwnerToken)
	assign(overrides.CloudflareTunnelToken, &cfg.Cloudflare.TunnelToken)
	assign(overrides.Cloudflared, &cfg.Cloudflare.Binary)
}

func applyDefaults(cfg *Config) {
	if cfg.Browser.Listen == "" {
		cfg.Browser.Listen = DefaultBrowser
	}
	if cfg.Local.Listen == "" {
		cfg.Local.Listen = DefaultLocal
	}
	if cfg.HTTP.Listen == "" {
		cfg.HTTP.Listen = DefaultHTTP
	}
	if cfg.HTTP.Auth == "" {
		cfg.HTTP.Auth = "bearer"
	}
}

// ValidateBrowser validates the browser bridge configuration when active.
func ValidateBrowser(cfg Browser) error {
	if cfg.Token == "" {
		return nil
	}
	if cfg.Listen == "" {
		cfg.Listen = DefaultBrowser
	}
	if err := validateLoopback("browser", cfg.Listen); err != nil {
		return err
	}
	if len(cfg.Token) < 32 {
		return errors.New("browser token must contain at least 32 characters")
	}
	return nil
}

// ValidateLocal validates the local-only plane configuration when active.
func ValidateLocal(cfg Local, hasClients bool) error {
	if cfg.Token == "" && !hasClients {
		return nil
	}
	if cfg.Listen == "" {
		cfg.Listen = DefaultLocal
	}
	if err := validateLoopback("local", cfg.Listen); err != nil {
		return err
	}
	if cfg.Token != "" && (len(cfg.Token) < 32 || strings.ContainsAny(cfg.Token, " \t\r\n")) {
		return errors.New("local token must contain at least 32 characters without whitespace")
	}
	return nil
}

func validateLoopback(name, address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%s listen address: %w", name, err)
	}
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("%s listen address must use a loopback host", name)
	}
	return nil
}
