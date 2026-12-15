package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr        string
	GRPCAddr        string
	ClickHouseAddr  string
	ClickHouseDB    string
	ClickHouseUser  string
	ClickHousePass  string
	TLSCertFile     string
	TLSKeyFile      string
	CORSOrigins     []string
	LogLevel           string
	AnomalyCheckSec    int
	CustomPricingFile  string
	PricingSyncEnabled bool
	PricingSyncHours   int
	GCPBillingAPIKey   string
}

func Load() *Config {
	origins := getEnv("VELOCOST_CORS_ORIGINS", "*")
	return &Config{
		HTTPAddr:        getEnv("VELOCOST_HTTP_ADDR", ":8080"),
		GRPCAddr:        getEnv("VELOCOST_GRPC_ADDR", ":9090"),
		ClickHouseAddr:  getEnv("CLICKHOUSE_ADDR", "clickhouse:9000"),
		ClickHouseDB:    getEnv("CLICKHOUSE_DB", "velocost"),
		ClickHouseUser:  getEnv("CLICKHOUSE_USER", "default"),
		ClickHousePass:  getEnv("CLICKHOUSE_PASSWORD", ""),
		TLSCertFile:     getEnv("VELOCOST_TLS_CERT", ""),
		TLSKeyFile:      getEnv("VELOCOST_TLS_KEY", ""),
		CORSOrigins:     strings.Split(origins, ","),
		LogLevel:           getEnv("VELOCOST_LOG_LEVEL", "info"),
		AnomalyCheckSec:    getEnvInt("VELOCOST_ANOMALY_CHECK_SEC", 30),
		CustomPricingFile:  getEnv("VELOCOST_CUSTOM_PRICING_FILE", ""),
		PricingSyncEnabled: !strings.EqualFold(getEnv("VELOCOST_PRICING_SYNC_ENABLED", "true"), "false"),
		PricingSyncHours:   getEnvInt("VELOCOST_PRICING_SYNC_HOURS", 720), // 720h = monthly (30 days)
		GCPBillingAPIKey:   getEnv("GCP_BILLING_API_KEY", ""),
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
