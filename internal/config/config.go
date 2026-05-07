package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

const CurrentFormatVersion = 1

type MenuItem struct {
	Label  string `toml:"label"`
	URL    string `toml:"url"`
	Weight int    `toml:"weight"`
}

type EmailConfig struct {
	Host     string `toml:"host"`
	Port     int    `toml:"port"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	From     string `toml:"from"`
	TLS      bool   `toml:"tls"`
}

type WebhookEndpoint struct {
	URL    string   `toml:"url"`
	Events []string `toml:"events"`
}

type Redirect struct {
	From   string `toml:"from"`
	To     string `toml:"to"`
	Status int    `toml:"status"`
}

type Config struct {
	FormatVersion int               `toml:"format_version"`
	Site          SiteConfig        `toml:"site"`
	Server        ServerConfig      `toml:"server"`
	Database      DatabaseConfig    `toml:"database"`
	Backup        BackupConfig      `toml:"backup"`
	TLS           TLSConfig         `toml:"tls"`
	Menu          []MenuItem        `toml:"menu"`
	Email         EmailConfig       `toml:"email"`
	Webhooks      []WebhookEndpoint `toml:"webhook"`
	Redirects     []Redirect        `toml:"redirect"`
}

type SiteConfig struct {
	Title       string `toml:"title"`
	Domain      string `toml:"domain"`
	Description string `toml:"description"`
}

type ServerConfig struct {
	Port int    `toml:"port"`
	Host string `toml:"host"`
	Dev  bool   `toml:"dev"`
}

type DatabaseConfig struct {
	Driver string `toml:"driver"`
	DSN    string `toml:"dsn"`
}

type BackupConfig struct {
	Enabled bool `toml:"enabled"`
}

type TLSConfig struct {
	Mode     string `toml:"mode"`
	Email    string `toml:"email"`
	Staging  bool   `toml:"staging"`
	CertFile string `toml:"cert_file"`
	KeyFile  string `toml:"key_file"`
}

func DefaultConfig() *Config {
	return &Config{
		FormatVersion: CurrentFormatVersion,
		Site: SiteConfig{
			Title:       "My Site",
			Description: "A Substrate site",
		},
		Server: ServerConfig{
			Port: 8080,
			Host: "0.0.0.0",
			Dev:  true,
		},
		Database: DatabaseConfig{
			Driver: "sqlite",
		},
		TLS: TLSConfig{
			Mode: "off",
		},
	}
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("config: open %s: %w", path, err)
	}
	defer f.Close()
	return LoadFromReader(f)
}

func LoadFromReader(r io.Reader) (*Config, error) {
	var cfg Config
	decoder := toml.NewDecoder(r)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("config: parse toml: %w", err)
	}
	return &cfg, nil
}

func (c *Config) ApplyDefaults() {
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}
	if c.Database.Driver == "" {
		c.Database.Driver = "sqlite"
	}
	if c.TLS.Mode == "" {
		c.TLS.Mode = "off"
	}
}

func (c *Config) Validate() error {
	if c.FormatVersion == 0 {
		return fmt.Errorf("config: format_version is required and must be > 0")
	}

	validModes := map[string]bool{"auto": true, "off": true, "manual": true}
	if !validModes[c.TLS.Mode] {
		return fmt.Errorf("config: tls.mode must be \"auto\", \"off\", or \"manual\", got %q", c.TLS.Mode)
	}

	validDrivers := map[string]bool{"sqlite": true, "postgres": true}
	if !validDrivers[c.Database.Driver] {
		return fmt.Errorf("config: database.driver must be \"sqlite\" or \"postgres\", got %q", c.Database.Driver)
	}

	if c.TLS.Mode == "auto" {
		if c.Site.Domain == "" {
			return fmt.Errorf("config: site.domain is required when tls.mode is \"auto\"")
		}
		if c.TLS.Email == "" {
			return fmt.Errorf("config: tls.email is required when tls.mode is \"auto\"")
		}
	}

	if c.TLS.Mode == "manual" {
		if c.TLS.CertFile == "" || c.TLS.KeyFile == "" {
			return fmt.Errorf("config: tls.cert_file and tls.key_file are required when tls.mode is \"manual\"")
		}
	}

	return nil
}

func (c *Config) Warnings() []string {
	var warnings []string
	if c.FormatVersion > CurrentFormatVersion {
		warnings = append(warnings, fmt.Sprintf(
			"config: format_version %d is newer than this binary supports (%d); some fields may be ignored",
			c.FormatVersion, CurrentFormatVersion,
		))
	}
	return warnings
}

// ApplyEnvOverrides reads SUBSTRATE_* environment variables and overrides
// the corresponding config fields. Empty env vars are ignored (no override).
// Precedence: File → ApplyDefaults → ApplyEnvOverrides → CLI flags → Validate.
func (c *Config) ApplyEnvOverrides() {
	if v := os.Getenv("SUBSTRATE_SITE_TITLE"); v != "" {
		c.Site.Title = v
	}
	if v := os.Getenv("SUBSTRATE_SITE_DOMAIN"); v != "" {
		c.Site.Domain = v
	}
	if v := os.Getenv("SUBSTRATE_SITE_DESCRIPTION"); v != "" {
		c.Site.Description = v
	}
	if v := os.Getenv("SUBSTRATE_SERVER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			c.Server.Port = port
		}
	}
	if v := os.Getenv("SUBSTRATE_SERVER_HOST"); v != "" {
		c.Server.Host = v
	}
	if v := os.Getenv("SUBSTRATE_DATABASE_DRIVER"); v != "" {
		c.Database.Driver = v
	}
	if v := os.Getenv("SUBSTRATE_DATABASE_DSN"); v != "" {
		c.Database.DSN = v
	}
	if v := os.Getenv("SUBSTRATE_TLS_MODE"); v != "" {
		c.TLS.Mode = v
	}
	if v := os.Getenv("SUBSTRATE_TLS_EMAIL"); v != "" {
		c.TLS.Email = v
	}
	if v := os.Getenv("SUBSTRATE_EMAIL_PASSWORD"); v != "" {
		c.Email.Password = v
	}
}

func (c *Config) ResolveDSN(siteDir string) string {
	if c.Database.Driver == "sqlite" && c.Database.DSN == "" {
		return filepath.Join(siteDir, "site.db")
	}
	return c.Database.DSN
}

func (c *Config) ToTOML() (string, error) {
	var b strings.Builder
	encoder := toml.NewEncoder(&b)
	if err := encoder.Encode(c); err != nil {
		return "", fmt.Errorf("config: encode toml: %w", err)
	}
	return b.String(), nil
}

// SortedMenu returns menu items sorted by Weight ascending.
func (c *Config) SortedMenu() []MenuItem {
	sorted := make([]MenuItem, len(c.Menu))
	copy(sorted, c.Menu)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Weight < sorted[j].Weight
	})
	return sorted
}
