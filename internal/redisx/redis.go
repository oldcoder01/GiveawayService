package redisx

import (
    "crypto/tls"
    "errors"
    "net/url"
    "strings"
    "time"

    "github.com/redis/go-redis/v9"
)

func NewClient(redisURL string) (*redis.Client, error) {
    u, err := url.Parse(redisURL)
    if err != nil {
        return nil, err
    }

    if u.Scheme != "redis" && u.Scheme != "rediss" {
        return nil, errors.New("REDIS_URL must start with redis:// or rediss://")
    }

    opts, err := redis.ParseURL(redisURL)
    if err != nil {
        return nil, err
    }

    // If rediss://, ensure TLS is enabled.
    if strings.EqualFold(u.Scheme, "rediss") {
        opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
    }

    opts.DialTimeout = 5 * time.Second
    opts.ReadTimeout = 2 * time.Second
    opts.WriteTimeout = 2 * time.Second

    return redis.NewClient(opts), nil
}
