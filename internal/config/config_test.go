package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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
	require.Equal(t, 1*time.Hour, cfg.JWT.AccessTTL)
	require.Equal(t, 720*time.Hour, cfg.JWT.RefreshTTL)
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

func TestLoadFromFile_LLMTTSStorage(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: TQ_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
storage:
  oss:
    endpoint: oss-cn-hangzhou.aliyuncs.com
    bucket: tarot-quest
    access_key_id_env: TQ_OSS_AK_ID
    access_key_secret_env: TQ_OSS_AK_SECRET
    presign_ttl: 1h
llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: https://openrouter.ai/api/v1
      api_key_env: TQ_OPENROUTER_KEY
    - name: siliconflow-default
      kind: openai_compatible
      base_url: https://api.siliconflow.cn/v1
      api_key_env: TQ_SILICONFLOW_KEY
tts:
  providers:
    - name: elevenlabs-main
      kind: elevenlabs
      api_key_env: TQ_ELEVENLABS_KEY
    - name: edge-tts-default
      kind: edge_tts
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("TQ_JWT_SECRET", "s")
	t.Setenv("TQ_OSS_AK_ID", "ak1")
	t.Setenv("TQ_OSS_AK_SECRET", "sk1")
	t.Setenv("TQ_OPENROUTER_KEY", "or-key")
	t.Setenv("TQ_SILICONFLOW_KEY", "sf-key")
	t.Setenv("TQ_ELEVENLABS_KEY", "el-key")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, "oss-cn-hangzhou.aliyuncs.com", cfg.Storage.OSS.Endpoint)
	require.Equal(t, "tarot-quest", cfg.Storage.OSS.Bucket)
	require.Equal(t, "ak1", cfg.Storage.OSS.AccessKeyID)
	require.Equal(t, "sk1", cfg.Storage.OSS.AccessKeySecret)
	require.Equal(t, "1h", cfg.Storage.OSS.PresignTTL)

	require.Len(t, cfg.LLM.Providers, 2)
	require.Equal(t, "openrouter-default", cfg.LLM.Providers[0].Name)
	require.Equal(t, "openai_compatible", cfg.LLM.Providers[0].Kind)
	require.Equal(t, "https://openrouter.ai/api/v1", cfg.LLM.Providers[0].BaseURL)
	require.Equal(t, "or-key", cfg.LLM.Providers[0].APIKey)
	require.Equal(t, "sf-key", cfg.LLM.Providers[1].APIKey)

	require.Len(t, cfg.TTS.Providers, 2)
	require.Equal(t, "elevenlabs-main", cfg.TTS.Providers[0].Name)
	require.Equal(t, "el-key", cfg.TTS.Providers[0].APIKey)
	require.Equal(t, "edge-tts-default", cfg.TTS.Providers[1].Name)
	require.Equal(t, "edge_tts", cfg.TTS.Providers[1].Kind)
	// edge_tts has no api_key_env so APIKey is empty
	require.Equal(t, "", cfg.TTS.Providers[1].APIKey)
}

func TestLoadFromFile_LLMProviderMissingEnv(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: S
  access_ttl: 1h
  refresh_ttl: 1h
llm:
  providers:
    - name: x
      kind: openai_compatible
      base_url: https://example.com
      api_key_env: TQ_DEFINITELY_NOT_SET_LLM
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("S", "s")
	os.Unsetenv("TQ_DEFINITELY_NOT_SET_LLM")

	_, err := config.LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "TQ_DEFINITELY_NOT_SET_LLM")
}

func TestJWTConfigDurations(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, 1*time.Hour, cfg.JWT.AccessTTL)
	require.Equal(t, 720*time.Hour, cfg.JWT.RefreshTTL)
}

func TestSMSAndWechatConfig(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
sms:
  provider: mock
wechat:
  provider: mock
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)
	require.Equal(t, "mock", cfg.SMS.Provider)
	require.Equal(t, "mock", cfg.Wechat.Provider)
}

func TestJWTConfigInvalidDuration(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: "not-a-duration"
  refresh_ttl: 720h
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	_, err := config.LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "access_ttl")
}
