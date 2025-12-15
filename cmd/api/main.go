package main

import (
    "context"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "giveaway-service/internal/config"
    "giveaway-service/internal/db"
    "giveaway-service/internal/graph"
    "giveaway-service/internal/middleware"
    "giveaway-service/internal/redisx"
)

func main() {
    cfg, err := config.Load()
    if err != nil {
        log.Fatalf("config error: %v", err)
    }

    pool, err := db.NewPool(context.Background(), cfg.DatabaseURL)
    if err != nil {
        log.Fatalf("db error: %v", err)
    }
    defer pool.Close()

    rdb, err := redisx.NewClient(cfg.RedisURL)
    if err != nil {
        log.Fatalf("redis error: %v", err)
    }
    defer rdb.Close()

    schema := graph.NewSchema(pool, rdb, cfg)

    mux := http.NewServeMux()
    mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte("ok"))
    })

    gqlHandler := graph.NewHTTPHandler(schema)
    mux.Handle("/graphql", middleware.WithRequestContext(cfg, gqlHandler))

    srv := &http.Server{
        Addr:              cfg.HTTPAddr,
        Handler:           mux,
        ReadHeaderTimeout: 5 * time.Second,
    }

    go func() {
        log.Printf("api listening on %s", cfg.HTTPAddr)
        if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("server error: %v", err)
        }
    }()

    stop := make(chan os.Signal, 1)
    signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
    <-stop

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    log.Printf("shutting down...")
    _ = srv.Shutdown(ctx)
}
