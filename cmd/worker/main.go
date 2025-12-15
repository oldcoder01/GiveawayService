package main

import (
    "context"
    "encoding/json"
    "log"
    "os"
    "os/signal"
    "syscall"
    "time"

    "giveaway-service/internal/config"
    "giveaway-service/internal/db"
    "giveaway-service/internal/redisx"
    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/redis/go-redis/v9"
)

type NotifyJob struct {
    GiveawayID string `json:"giveawayId"`
    Email      string `json:"email"`
}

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

    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    go func() {
        log.Printf("worker started")
        run(ctx, pool, rdb)
    }()

    stop := make(chan os.Signal, 1)
    signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
    <-stop
    log.Printf("worker shutting down...")
    cancel()
    time.Sleep(250 * time.Millisecond)
}

func run(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client) {
    for {
        select {
        case <-ctx.Done():
            return
        default:
        }

        // BRPOP blocks; use a short timeout so we can check ctx regularly.
        res, err := rdb.BRPop(ctx, 5*time.Second, "notify_jobs").Result()
        if err != nil {
            if err == context.Canceled || err == context.DeadlineExceeded {
                continue
            }
            if err == redis.Nil {
                continue
            }
            log.Printf("redis brpop error: %v", err)
            continue
        }
        if len(res) != 2 {
            continue
        }

        payload := res[1]
        job := NotifyJob{}
        if err := json.Unmarshal([]byte(payload), &job); err != nil {
            log.Printf("bad job payload: %v", err)
            continue
        }

        // Fake “send” (stdout), but record it for auditability.
        log.Printf("NOTIFY giveaway=%s email=%s", job.GiveawayID, job.Email)

        _, err = pool.Exec(ctx, `
            INSERT INTO notifications (giveaway_id, email, status, sent_at)
            VALUES ($1, $2, 'sent', now())
        `, job.GiveawayID, job.Email)
        if err != nil {
            log.Printf("db insert notification error: %v", err)
            continue
        }
    }
}
