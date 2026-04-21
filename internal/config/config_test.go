package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fullConfig = `
format_version = 1

[site]
title = "Test Site"
domain = "example.com"
description = "A test site"

[server]
port = 9090
host = "127.0.0.1"
dev = false

[database]
driver = "sqlite"
dsn = "/tmp/test.db"

[backup]
enabled = true

[tls]
mode = "auto"
email = "admin@example.com"
staging = true
cert_file = ""
key_file = ""
`

const minimalConfig = `
format_version = 1

[site]
title = "Minimal"
`

func TestLoadFromReader_ValidConfig(t *testing.T) {
	cfg, err := LoadFromReader(strings.NewReader(fullConfig))
	require.NoError(t, err)

	assert.Equal(t, 1, cfg.FormatVersion)
	assert.Equal(t, "Test Site", cfg.Site.Title)
	assert.Equal(t, "example.com", cfg.Site.Domain)
	assert.Equal(t, "A test site", cfg.Site.Description)
	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, "127.0.0.1", cfg.Server.Host)
	assert.Equal(t, false, cfg.Server.Dev)
	assert.Equal(t, "sqlite", cfg.Database.Driver)
	assert.Equal(t, "/tmp/test.db", cfg.Database.DSN)
	assert.Equal(t, true, cfg.Backup.Enabled)
	assert.Equal(t, "auto", cfg.TLS.Mode)
	assert.Equal(t, "admin@example.com", cfg.TLS.Email)
	assert.Equal(t, true, cfg.TLS.Staging)
}

func TestLoadFromReader_MinimalConfig(t *testing.T) {
	cfg, err := LoadFromReader(strings.NewReader(minimalConfig))
	require.NoError(t, err)

	assert.Equal(t, 1, cfg.FormatVersion)
	assert.Equal(t, "Minimal", cfg.Site.Title)
	// Defaults should be filled by ApplyDefaults
	assert.Equal(t, "", cfg.Site.Domain)
	assert.Equal(t, 0, cfg.Server.Port) // raw parse, no defaults applied yet
}

func TestLoadFromReader_InvalidTOML(t *testing.T) {
	_, err := LoadFromReader(strings.NewReader("this is not [valid toml"))
	assert.Error(t, err)
}

func TestValidate_MissingFormatVersion(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FormatVersion = 0
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "format_version")
}

func TestValidate_FutureFormatVersion(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FormatVersion = 99
	warnings := cfg.Warnings()
	assert.True(t, len(warnings) > 0)
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "format_version") {
			found = true
		}
	}
	assert.True(t, found, "expected a warning about future format_version")
}

func TestValidate_MissingDomain_TLSAuto(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Dev = false
	cfg.TLS.Mode = "auto"
	cfg.TLS.Email = "test@example.com"
	cfg.Site.Domain = ""
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "domain")
}

func TestValidate_DevModeRelaxesDomain(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Dev = true
	cfg.Site.Domain = ""
	err := cfg.Validate()
	assert.NoError(t, err)
}

func TestValidate_InvalidDriver(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Database.Driver = "mysql"
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "driver")
}

func TestValidate_DefaultDriver(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Database.Driver = ""
	cfg.ApplyDefaults()
	assert.Equal(t, "sqlite", cfg.Database.Driver)
}

func TestValidate_TLSModeAuto_RequiresEmail(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Dev = false
	cfg.TLS.Mode = "auto"
	cfg.Site.Domain = "example.com"
	cfg.TLS.Email = ""
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "email")
}

func TestValidate_TLSModeManual_RequiresCertFiles(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Dev = false
	cfg.TLS.Mode = "manual"
	cfg.Site.Domain = "example.com"
	cfg.TLS.CertFile = ""
	cfg.TLS.KeyFile = ""
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cert_file")
}

func TestValidate_TLSModeOff_NoDomainRequired(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Dev = false
	cfg.TLS.Mode = "off"
	cfg.Site.Domain = ""
	err := cfg.Validate()
	assert.NoError(t, err)
}

func TestValidate_InvalidTLSMode(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TLS.Mode = "invalid"
	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tls.mode")
}

func TestResolveDSN_SQLiteDefault(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = ""
	dsn := cfg.ResolveDSN("/tmp/mysite")
	assert.Equal(t, "/tmp/mysite/site.db", dsn)
}

func TestResolveDSN_PostgresExplicit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Database.Driver = "postgres"
	cfg.Database.DSN = "postgres://user:pass@localhost/db"
	dsn := cfg.ResolveDSN("/tmp/mysite")
	assert.Equal(t, "postgres://user:pass@localhost/db", dsn)
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	assert.Equal(t, 1, cfg.FormatVersion)
	assert.Equal(t, true, cfg.Server.Dev)
	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, "0.0.0.0", cfg.Server.Host)
	assert.Equal(t, "sqlite", cfg.Database.Driver)
	assert.Equal(t, "off", cfg.TLS.Mode)
	assert.Equal(t, false, cfg.Backup.Enabled)
}
