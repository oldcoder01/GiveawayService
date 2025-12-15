package config

import (
    "errors"
    "os"
    "strings"
)

type Config struct {
    HTTPAddr        string
    DatabaseURL     string
    RedisURL        string
    AdminToken      string
    RateLimitPerMin int
    StatsCacheTTL   int
}

func Load() (Config, error) {
    cfg := Config{}

    cfg.HTTPAddr = getenv("HTTP_ADDR", ":8080")
    cfg.DatabaseURL = os.Getenv("DATABASE_URL")
    cfg.RedisURL = os.Getenv("REDIS_URL")
    cfg.AdminToken = getenv("ADMIN_TOKEN", "dev-admin-token")

    cfg.RateLimitPerMin = getenvInt("RATE_LIMIT_PER_MIN", 10)
    cfg.StatsCacheTTL = getenvInt("STATS_CACHE_TTL_SECONDS", 15)

    if strings.TrimSpace(cfg.DatabaseURL) == "" {
        return Config{}, errors.New("DATABASE_URL is required")
    }
    if strings.TrimSpace(cfg.RedisURL) == "" {
        return Config{}, errors.New("REDIS_URL is required")
    }

    return cfg, nil
}

func getenv(key string, def string) string {
    val := strings.TrimSpace(os.Getenv(key))
    if val == "" {
        return def
    }
    return val
}

func getenvInt(key string, def int) int {
    val := strings.TrimSpace(os.Getenv(key))
    if val == "" {
        return def
    }
    n := 0
    for i := 0; i < len(val); i++ {
        c := val[i]
        if c < '0' || c > '9' {
            return def
        }
        n = (n * 10) + int(c-'0')
    }
    if n <= 0 {
        return def
    }
    return n
}
