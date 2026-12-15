package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Mode          string // "kubernetes" or "simulator"
	EngineAddr    string
	ClusterID     string
	DisplayName   string
	Provider      string
	Region        string
	IntervalSec   int
	DCGMURL       string
	EBPFEnabled   bool
	TLSCAFile     string
	TLSServerName string
	BackfillHours int
}

func Load() *Config {
	return &Config{
		Mode:          strings.ToLower(getEnv("VELOCOST_MODE", "kubernetes")),
		EngineAddr:    getEnv("VELOCOST_ENGINE_GRPC_ADDR", "engine:9090"),
		ClusterID:     getEnv("VELOCOST_CLUSTER_ID", "local-cluster"),
		DisplayName:   getEnv("VELOCOST_CLUSTER_NAME", ""),
		Provider:      strings.ToLower(getEnv("VELOCOST_PROVIDER", "auto")),
		Region:        getEnv("VELOCOST_REGION", "auto"),
		IntervalSec:   getEnvInt("VELOCOST_INTERVAL_SEC", 15),
		DCGMURL:       getEnv("VELOCOST_DCGM_URL", ""),
		EBPFEnabled:   strings.EqualFold(getEnv("VELOCOST_EBPF_ENABLED", "false"), "true"),
		TLSCAFile:     getEnv("VELOCOST_TLS_CA_FILE", ""),
		TLSServerName: getEnv("VELOCOST_TLS_SERVER_NAME", ""),
		BackfillHours: getEnvInt("VELOCOST_SIM_BACKFILL_HOURS", 24),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
