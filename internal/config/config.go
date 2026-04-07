// Package config loads Tarot Quest configuration from a YAML file.
//
// Convention: any field whose YAML key ends with "_env" holds the NAME
// of an environment variable; the loader resolves it and stores the
// resolved value in a sibling field with the "_env" suffix removed.
// Missing env vars cause LoadFromFile to return an error.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the root configuration object. New top-level sections will
// be added in later phases (storage, sms, wechat, payment, llm, tts).
type Config struct {
	Server ServerConfig `yaml:"server"`
	DB     DBConfig     `yaml:"db"`
	JWT    JWTConfig    `yaml:"jwt"`
}

type ServerConfig struct {
	Addr    string `yaml:"addr"`
	BaseURL string `yaml:"base_url"`
}

type DBConfig struct {
	DSN string `yaml:"dsn"`
}

type JWTConfig struct {
	SecretEnv string `yaml:"secret_env"`
	Secret    string `yaml:"-"`

	// TODO(P3): These are stored as strings in P1 because no consumer
	// exists yet. P3 (auth) should parse them with time.ParseDuration
	// and validate at boot, then change these field types to
	// time.Duration. Update the test to assert the parsed values.
	AccessTTL  string `yaml:"access_ttl"`
	RefreshTTL string `yaml:"refresh_ttl"`
}

// LoadFromFile reads YAML from path, decodes it into a Config, and
// resolves all *_env fields against os.Getenv. Returns an error if the
// file is missing, malformed, or any referenced env var is unset.
func LoadFromFile(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := resolveEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func resolveEnv(cfg *Config) error {
	if cfg.JWT.SecretEnv != "" {
		v, ok := os.LookupEnv(cfg.JWT.SecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by jwt.secret_env is not set", cfg.JWT.SecretEnv)
		}
		cfg.JWT.Secret = v
	}
	return nil
}
