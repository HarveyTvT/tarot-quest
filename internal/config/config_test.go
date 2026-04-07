package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/config"
)

func TestLoadFromFile_BasicFields(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":9090"
db:
  dsn: "user:pass@tcp(localhost:3306)/tarot"
jwt:
  secret_env: TQ_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("TQ_JWT_SECRET", "supersecret")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, ":9090", cfg.Server.Addr)
	require.Equal(t, "user:pass@tcp(localhost:3306)/tarot", cfg.DB.DSN)
	require.Equal(t, "supersecret", cfg.JWT.Secret)
	require.Equal(t, "1h", cfg.JWT.AccessTTL)
	require.Equal(t, "720h", cfg.JWT.RefreshTTL)
}

func TestLoadFromFile_MissingEnvVar(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: TQ_DEFINITELY_NOT_SET
  access_ttl: 1h
  refresh_ttl: 1h
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	os.Unsetenv("TQ_DEFINITELY_NOT_SET")

	_, err := config.LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "TQ_DEFINITELY_NOT_SET")
}

func TestLoadFromFile_FileNotFound(t *testing.T) {
	_, err := config.LoadFromFile("/nonexistent/config.yaml")
	require.Error(t, err)
}
