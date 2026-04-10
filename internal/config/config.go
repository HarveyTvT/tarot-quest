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
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the root configuration object. New top-level sections will
// be added in later phases (storage, sms, wechat, payment, llm, tts).
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	DB      DBConfig      `yaml:"db"`
	JWT     JWTConfig     `yaml:"jwt"`
	Storage StorageConfig `yaml:"storage"`
	LLM     LLMConfig     `yaml:"llm"`
	TTS     TTSConfig     `yaml:"tts"`
	SMS     SMSConfig     `yaml:"sms"`
	Wechat  WechatConfig  `yaml:"wechat"`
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

	AccessTTLRaw  string        `yaml:"access_ttl"`
	AccessTTL     time.Duration `yaml:"-"`
	RefreshTTLRaw string        `yaml:"refresh_ttl"`
	RefreshTTL    time.Duration `yaml:"-"`
}

type StorageConfig struct {
	OSS OSSConfig `yaml:"oss"`
}

type OSSConfig struct {
	Endpoint           string `yaml:"endpoint"`
	Bucket             string `yaml:"bucket"`
	AccessKeyIDEnv     string `yaml:"access_key_id_env"`
	AccessKeyID        string `yaml:"-"`
	AccessKeySecretEnv string `yaml:"access_key_secret_env"`
	AccessKeySecret    string `yaml:"-"`
	PresignTTL         string `yaml:"presign_ttl"`
}

type LLMConfig struct {
	Providers []LLMProviderConfig `yaml:"providers"`
}

type LLMProviderConfig struct {
	Name      string `yaml:"name"`
	Kind      string `yaml:"kind"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	APIKey    string `yaml:"-"`
}

type TTSConfig struct {
	Providers []TTSProviderConfig `yaml:"providers"`
}

type TTSProviderConfig struct {
	Name      string `yaml:"name"`
	Kind      string `yaml:"kind"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	APIKey    string `yaml:"-"`
}

type SMSConfig struct {
	Provider string          `yaml:"provider"` // "mock" or "aliyun"
	Aliyun   AliyunSMSConfig `yaml:"aliyun"`
}

type AliyunSMSConfig struct {
	AccessKeyIDEnv     string `yaml:"access_key_id_env"`
	AccessKeyID        string `yaml:"-"`
	AccessKeySecretEnv string `yaml:"access_key_secret_env"`
	AccessKeySecret    string `yaml:"-"`
	SignName           string `yaml:"sign_name"`
	TemplateCode       string `yaml:"template_code"`
}

type WechatConfig struct {
	Provider     string `yaml:"provider"` // "mock" or "real"
	AppIDEnv     string `yaml:"app_id_env"`
	AppID        string `yaml:"-"`
	AppSecretEnv string `yaml:"app_secret_env"`
	AppSecret    string `yaml:"-"`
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
	if err := parseJWTDurations(&cfg); err != nil {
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

	if cfg.Storage.OSS.AccessKeyIDEnv != "" {
		v, ok := os.LookupEnv(cfg.Storage.OSS.AccessKeyIDEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by storage.oss.access_key_id_env is not set", cfg.Storage.OSS.AccessKeyIDEnv)
		}
		cfg.Storage.OSS.AccessKeyID = v
	}
	if cfg.Storage.OSS.AccessKeySecretEnv != "" {
		v, ok := os.LookupEnv(cfg.Storage.OSS.AccessKeySecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by storage.oss.access_key_secret_env is not set", cfg.Storage.OSS.AccessKeySecretEnv)
		}
		cfg.Storage.OSS.AccessKeySecret = v
	}

	for i := range cfg.LLM.Providers {
		p := &cfg.LLM.Providers[i]
		if p.APIKeyEnv == "" {
			continue
		}
		v, ok := os.LookupEnv(p.APIKeyEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by llm.providers[%s].api_key_env is not set", p.APIKeyEnv, p.Name)
		}
		p.APIKey = v
	}

	for i := range cfg.TTS.Providers {
		p := &cfg.TTS.Providers[i]
		if p.APIKeyEnv == "" {
			continue
		}
		v, ok := os.LookupEnv(p.APIKeyEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by tts.providers[%s].api_key_env is not set", p.APIKeyEnv, p.Name)
		}
		p.APIKey = v
	}

	if cfg.SMS.Provider != "mock" && cfg.SMS.Aliyun.AccessKeyIDEnv != "" {
		v, ok := os.LookupEnv(cfg.SMS.Aliyun.AccessKeyIDEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by sms.aliyun.access_key_id_env is not set", cfg.SMS.Aliyun.AccessKeyIDEnv)
		}
		cfg.SMS.Aliyun.AccessKeyID = v
	}
	if cfg.SMS.Provider != "mock" && cfg.SMS.Aliyun.AccessKeySecretEnv != "" {
		v, ok := os.LookupEnv(cfg.SMS.Aliyun.AccessKeySecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by sms.aliyun.access_key_secret_env is not set", cfg.SMS.Aliyun.AccessKeySecretEnv)
		}
		cfg.SMS.Aliyun.AccessKeySecret = v
	}
	if cfg.Wechat.Provider != "mock" && cfg.Wechat.AppIDEnv != "" {
		v, ok := os.LookupEnv(cfg.Wechat.AppIDEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by wechat.app_id_env is not set", cfg.Wechat.AppIDEnv)
		}
		cfg.Wechat.AppID = v
	}
	if cfg.Wechat.Provider != "mock" && cfg.Wechat.AppSecretEnv != "" {
		v, ok := os.LookupEnv(cfg.Wechat.AppSecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by wechat.app_secret_env is not set", cfg.Wechat.AppSecretEnv)
		}
		cfg.Wechat.AppSecret = v
	}

	return nil
}

func parseJWTDurations(cfg *Config) error {
	var err error
	cfg.JWT.AccessTTL, err = time.ParseDuration(cfg.JWT.AccessTTLRaw)
	if err != nil {
		return fmt.Errorf("parse jwt.access_ttl %q: %w", cfg.JWT.AccessTTLRaw, err)
	}
	cfg.JWT.RefreshTTL, err = time.ParseDuration(cfg.JWT.RefreshTTLRaw)
	if err != nil {
		return fmt.Errorf("parse jwt.refresh_ttl %q: %w", cfg.JWT.RefreshTTLRaw, err)
	}
	return nil
}
