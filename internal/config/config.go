package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

const CurrentFormatVersion = 1

type Config struct {
	FormatVersion int            `toml:"format_version"`
	Site          SiteConfig     `toml:"site"`
	Server        ServerConfig   `toml:"server"`
	Database      DatabaseConfig `toml:"database"`
	Backup        BackupConfig   `toml:"backup"`
	TLS           TLSConfig      `toml:"tls"`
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
