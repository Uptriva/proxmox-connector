package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type ProxmoxConfig struct {
	URL                string `yaml:"url"`
	APIToken           string `yaml:"api_token"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
	TimeoutSeconds     int    `yaml:"timeout_seconds"`
}

type SectionCollect struct {
	Enabled         bool `yaml:"enabled"`
	IntervalSeconds int  `yaml:"interval_seconds"`
}

type CollectConfig struct {
	Inventory SectionCollect `yaml:"inventory"`
	Metrics   SectionCollect `yaml:"metrics"`
	Events    SectionCollect `yaml:"events"`
	Backups   SectionCollect `yaml:"backup_freshness"`
}

type UptrivaOutput struct {
	Enabled  bool   `yaml:"enabled"`
	Endpoint string `yaml:"endpoint"`
	Token    string `yaml:"token"`
}

type WebhookOutput struct {
	Enabled bool              `yaml:"enabled"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
}

type PrometheusOutput struct {
	Enabled bool   `yaml:"enabled"`
	Listen  string `yaml:"listen"`
}

type OutputsConfig struct {
	Uptriva    UptrivaOutput    `yaml:"uptriva"`
	Webhook    WebhookOutput    `yaml:"webhook"`
	Prometheus PrometheusOutput `yaml:"prometheus"`
}

type BatchConfig struct {
	Size         int `yaml:"size"`
	FlushSeconds int `yaml:"flush_seconds"`
}

type UpdateConfig struct {
	Enabled       *bool  `yaml:"enabled"`
	IntervalHours int    `yaml:"interval_hours"`
	Repo          string `yaml:"repo"`
}

type Config struct {
	Name    string        `yaml:"name"`
	Proxmox ProxmoxConfig `yaml:"proxmox"`
	Collect CollectConfig `yaml:"collect"`
	Outputs OutputsConfig `yaml:"outputs"`
	Batch   BatchConfig   `yaml:"batch"`
	Update  UpdateConfig  `yaml:"update"`
}

func expandEnv(v string) string {
	if strings.HasPrefix(v, "$") {
		return os.Getenv(strings.TrimPrefix(v, "$"))
	}
	return os.ExpandEnv(v)
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Name: "proxmox",
		Proxmox: ProxmoxConfig{
			TimeoutSeconds: 15,
		},
		Collect: CollectConfig{
			Inventory: SectionCollect{Enabled: true, IntervalSeconds: 300},
			Metrics:   SectionCollect{Enabled: true, IntervalSeconds: 60},
			Events:    SectionCollect{Enabled: true, IntervalSeconds: 60},
			Backups:   SectionCollect{Enabled: true, IntervalSeconds: 900},
		},
		Batch: BatchConfig{Size: 200, FlushSeconds: 10},
	}
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.Proxmox.APIToken = expandEnv(cfg.Proxmox.APIToken)
	cfg.Outputs.Uptriva.Token = expandEnv(cfg.Outputs.Uptriva.Token)
	for k, v := range cfg.Outputs.Webhook.Headers {
		cfg.Outputs.Webhook.Headers[k] = expandEnv(v)
	}
	cfg.Proxmox.URL = strings.TrimRight(strings.TrimSpace(cfg.Proxmox.URL), "/")
	if cfg.Proxmox.URL == "" {
		return nil, fmt.Errorf("proxmox.url is required")
	}
	if !strings.HasPrefix(cfg.Proxmox.URL, "http://") && !strings.HasPrefix(cfg.Proxmox.URL, "https://") {
		cfg.Proxmox.URL = "https://" + cfg.Proxmox.URL
	}
	if cfg.Proxmox.APIToken == "" {
		return nil, fmt.Errorf("proxmox.api_token is required (user@realm!tokenid=secret)")
	}
	if !strings.Contains(cfg.Proxmox.APIToken, "!") || !strings.Contains(cfg.Proxmox.APIToken, "=") {
		return nil, fmt.Errorf("proxmox.api_token must be in the form user@realm!tokenid=secret")
	}
	if cfg.Proxmox.TimeoutSeconds <= 0 {
		cfg.Proxmox.TimeoutSeconds = 15
	}
	if cfg.Update.Enabled == nil {
		enabled := true
		cfg.Update.Enabled = &enabled
	}
	if cfg.Update.IntervalHours <= 0 {
		cfg.Update.IntervalHours = 6
	}
	if cfg.Update.Repo == "" {
		cfg.Update.Repo = "uptriva/proxmox-connector"
	}
	return cfg, nil
}
