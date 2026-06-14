package config

import (
	"os"
	"strconv"
)

type Config struct {
	Server       ServerConfig
	Database     DatabaseConfig
	AIEngine     AIEngineConfig
	GitHub       GitHubConfig
	Plugin       PluginConfig
}

type PluginConfig struct {
	AuthToken string
}

type GitHubConfig struct {
	WebhookSecret    string
	Token            string
	LabelSeverityMap string // JSON: {"bug":"high","security":"critical","enhancement":"low"}
}

type ServerConfig struct {
	Port        string
	Mode        string
	CORSOrigins string
}

type DatabaseConfig struct {
	URL             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int
}

type AIEngineConfig struct {
	URL string
}

func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Port:        getEnv("PLATFORM_PORT", "9082"),
			Mode:        getEnv("GIN_MODE", "debug"),
			CORSOrigins: getEnv("CORS_ORIGINS", "http://localhost:9001"),
		},
		Database: DatabaseConfig{
			URL:             getEnv("DATABASE_URL", "postgres://hydra:hydra_secret@localhost:5432/sentinel?sslmode=disable"),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: getEnvInt("DB_CONN_MAX_LIFETIME", 300),
		},
		AIEngine: AIEngineConfig{
			URL: getEnv("AI_ENGINE_URL", "http://localhost:9083"),
		},
		GitHub: GitHubConfig{
			WebhookSecret:    getEnv("GITHUB_WEBHOOK_SECRET", ""),
			Token:            getEnv("GITHUB_TOKEN", ""),
			LabelSeverityMap: getEnv("GITHUB_LABEL_SEVERITY_MAP", `{"bug":"high","security":"critical","enhancement":"low"}`),
		},
		Plugin: PluginConfig{
			AuthToken: getEnv("PLUGIN_AUTH_TOKEN", "sentinel-plugin-secret"),
		},
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	s := os.Getenv(key)
	if s == "" {
		return fallback
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}
