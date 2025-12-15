package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"giveaway-service/internal/config"
	"giveaway-service/internal/middleware"

	"github.com/google/uuid"
	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Service struct {
	Pool *pgxpool.Pool
	Rdb  *redis.Client
	Cfg  config.Config
}

type Stats struct {
	GiveawayID   string `json:"giveawayId"`
	EntriesCount int    `json:"entriesCount"`
	HasWinner    bool   `json:"hasWinner"`
	WinnerEmail  string `json:"winnerEmail"`
}

func NewSchema(pool *pgxpool.Pool, rdb *redis.Client, cfg config.Config) graphql.Schema {
	svc := &Service{Pool: pool, Rdb: rdb, Cfg: cfg}

	storeType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Store",
		Fields: graphql.Fields{
			"id":        &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"name":      &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"createdAt": &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
		},
	})

	giveawayType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Giveaway",
		Fields: graphql.Fields{
			"id":        &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"storeId":   &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"title":     &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"startsAt":  &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"endsAt":    &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"createdAt": &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
		},
	})

	entryType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Entry",
		Fields: graphql.Fields{
			"id":         &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"giveawayId": &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"email":      &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"ip":         &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"createdAt":  &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
		},
	})

	winnerType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Winner",
		Fields: graphql.Fields{
			"giveawayId": &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"entryId":    &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"email":      &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"pickedAt":   &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
		},
	})

	statsType := graphql.NewObject(graphql.ObjectConfig{
		Name: "GiveawayStats",
		Fields: graphql.Fields{
			"giveawayId":   &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"entriesCount": &graphql.Field{Type: graphql.NewNonNull(graphql.Int)},
			"hasWinner":    &graphql.Field{Type: graphql.NewNonNull(graphql.Boolean)},
			"winnerEmail":  &graphql.Field{Type: graphql.String},
		},
	})

	mutation := graphql.NewObject(graphql.ObjectConfig{
		Name: "Mutation",
		Fields: graphql.Fields{
			"createStore": &graphql.Field{
				Type: storeType,
				Args: graphql.FieldConfigArgument{
					"name": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: svc.createStore,
			},
			"createGiveaway": &graphql.Field{
				Type: giveawayType,
				Args: graphql.FieldConfigArgument{
					"storeId":  &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"title":    &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"startsAt": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"endsAt":   &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: svc.createGiveaway,
			},
			"enterGiveaway": &graphql.Field{
				Type: entryType,
				Args: graphql.FieldConfigArgument{
					"giveawayId": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"email":      &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"ip":         &graphql.ArgumentConfig{Type: graphql.String},
				},
				Resolve: svc.enterGiveaway,
			},
			"drawWinner": &graphql.Field{
				Type: winnerType,
				Args: graphql.FieldConfigArgument{
					"giveawayId": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: svc.drawWinner,
			},
		},
	})

	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"giveawayStats": &graphql.Field{
				Type: statsType,
				Args: graphql.FieldConfigArgument{
					"giveawayId": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: svc.giveawayStats,
			},
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    query,
		Mutation: mutation,
	})
	if err != nil {
		panic(err)
	}
	return schema
}

func (s *Service) createStore(p graphql.ResolveParams) (interface{}, error) {
	name := p.Args["name"].(string)
	id := uuid.New().String()

	var createdAt time.Time
	err := s.Pool.QueryRow(p.Context, `
        INSERT INTO stores (id, name)
        VALUES ($1, $2)
        RETURNING created_at
    `, id, name).Scan(&createdAt)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":        id,
		"name":      name,
		"createdAt": createdAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) createGiveaway(p graphql.ResolveParams) (interface{}, error) {
	storeId := p.Args["storeId"].(string)
	title := p.Args["title"].(string)
	startsAtStr := p.Args["startsAt"].(string)
	endsAtStr := p.Args["endsAt"].(string)

	startsAt, err := time.Parse(time.RFC3339, startsAtStr)
	if err != nil {
		return nil, fmt.Errorf("startsAt must be RFC3339: %w", err)
	}
	endsAt, err := time.Parse(time.RFC3339, endsAtStr)
	if err != nil {
		return nil, fmt.Errorf("endsAt must be RFC3339: %w", err)
	}
	if !endsAt.After(startsAt) {
		return nil, errors.New("endsAt must be after startsAt")
	}

	id := uuid.New().String()
	var createdAt time.Time

	err = s.Pool.QueryRow(p.Context, `
        INSERT INTO giveaways (id, store_id, title, starts_at, ends_at)
        VALUES ($1, $2, $3, $4, $5)
        RETURNING created_at
    `, id, storeId, title, startsAt.UTC(), endsAt.UTC()).Scan(&createdAt)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":        id,
		"storeId":   storeId,
		"title":     title,
		"startsAt":  startsAt.UTC().Format(time.RFC3339),
		"endsAt":    endsAt.UTC().Format(time.RFC3339),
		"createdAt": createdAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) enterGiveaway(p graphql.ResolveParams) (interface{}, error) {
	giveawayId := p.Args["giveawayId"].(string)
	email := p.Args["email"].(string)

	ip := ""
	if raw, ok := p.Args["ip"]; ok {
		if v, ok2 := raw.(string); ok2 {
			ip = v
		}
	}
	if ip == "" {
		if v := p.Context.Value(middleware.ContextKeyClientIP); v != nil {
			if str, ok := v.(string); ok {
				ip = str
			}
		}
	}
	if ip == "" {
		ip = "0.0.0.0"
	}

	// Rate limit per IP per giveaway.
	rlKey := fmt.Sprintf("rl:giveaway:%s:ip:%s", giveawayId, ip)
	allowed, err := s.rateLimit(p.Context, rlKey, s.Cfg.RateLimitPerMin)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("rate limited: please try again later")
	}

	// Enforce time window (optional but realistic).
	active, err := s.isGiveawayActive(p.Context, giveawayId)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, errors.New("giveaway is not active")
	}

	var id int64
	var createdAt time.Time

	err = s.Pool.QueryRow(p.Context, `
        INSERT INTO entries (giveaway_id, email, ip)
        VALUES ($1, $2, $3)
        RETURNING id, created_at
    `, giveawayId, email, ip).Scan(&id, &createdAt)

	if err != nil {
		// Unique constraint (already entered)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// Fetch existing entry so response is deterministic.
			err2 := s.Pool.QueryRow(p.Context, `
                SELECT id, created_at FROM entries
                WHERE giveaway_id=$1 AND email=$2
            `, giveawayId, email).Scan(&id, &createdAt)
			if err2 != nil {
				return nil, errors.New("already entered")
			}
			return map[string]interface{}{
				"id":         fmt.Sprintf("%d", id),
				"giveawayId": giveawayId,
				"email":      email,
				"ip":         ip,
				"createdAt":  createdAt.UTC().Format(time.RFC3339),
			}, nil
		}
		return nil, err
	}

	// Invalidate cached stats.
	_ = s.Rdb.Del(p.Context, statsCacheKey(giveawayId)).Err()

	return map[string]interface{}{
		"id":         fmt.Sprintf("%d", id),
		"giveawayId": giveawayId,
		"email":      email,
		"ip":         ip,
		"createdAt":  createdAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) drawWinner(p graphql.ResolveParams) (interface{}, error) {
	giveawayId := p.Args["giveawayId"].(string)

	if !s.isAdmin(p.Context) {
		return nil, errors.New("unauthorized")
	}

	tx, err := s.Pool.Begin(p.Context)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(p.Context) }()

	// If winner already exists, return it (idempotent).
	var existingEntryID int64
	var existingEmail string
	var existingPickedAt time.Time
	err = tx.QueryRow(p.Context, `
        SELECT w.entry_id, e.email, w.picked_at
        FROM winners w
        JOIN entries e ON e.id = w.entry_id
        WHERE w.giveaway_id=$1
    `, giveawayId).Scan(&existingEntryID, &existingEmail, &existingPickedAt)
	if err == nil {
		if err := tx.Commit(p.Context); err != nil {
			return nil, err
		}
		return map[string]interface{}{
			"giveawayId": giveawayId,
			"entryId":    fmt.Sprintf("%d", existingEntryID),
			"email":      existingEmail,
			"pickedAt":   existingPickedAt.UTC().Format(time.RFC3339),
		}, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}

	// Pick a random entry.
	var entryID int64
	var email string
	err = tx.QueryRow(p.Context, `
        SELECT id, email
        FROM entries
        WHERE giveaway_id=$1
        ORDER BY random()
        LIMIT 1
    `, giveawayId).Scan(&entryID, &email)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, errors.New("no entries to draw from")
		}
		return nil, err
	}

	var pickedAt time.Time
	err = tx.QueryRow(p.Context, `
        INSERT INTO winners (giveaway_id, entry_id)
        VALUES ($1, $2)
        RETURNING picked_at
    `, giveawayId, entryID).Scan(&pickedAt)
	if err != nil {
		// Someone else may have inserted concurrently.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			err2 := tx.QueryRow(p.Context, `
                SELECT w.entry_id, e.email, w.picked_at
                FROM winners w
                JOIN entries e ON e.id = w.entry_id
                WHERE w.giveaway_id=$1
            `, giveawayId).Scan(&existingEntryID, &existingEmail, &existingPickedAt)
			if err2 != nil {
				return nil, errors.New("winner already chosen")
			}
			if err := tx.Commit(p.Context); err != nil {
				return nil, err
			}
			return map[string]interface{}{
				"giveawayId": giveawayId,
				"entryId":    fmt.Sprintf("%d", existingEntryID),
				"email":      existingEmail,
				"pickedAt":   existingPickedAt.UTC().Format(time.RFC3339),
			}, nil
		}
		return nil, err
	}

	if err := tx.Commit(p.Context); err != nil {
		return nil, err
	}

	// Enqueue notification job.
	payload, _ := json.Marshal(map[string]string{
		"giveawayId": giveawayId,
		"email":      email,
	})
	_ = s.Rdb.LPush(p.Context, "notify_jobs", string(payload)).Err()

	// Invalidate cached stats.
	_ = s.Rdb.Del(p.Context, statsCacheKey(giveawayId)).Err()

	return map[string]interface{}{
		"giveawayId": giveawayId,
		"entryId":    fmt.Sprintf("%d", entryID),
		"email":      email,
		"pickedAt":   pickedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) giveawayStats(p graphql.ResolveParams) (interface{}, error) {
	giveawayId := p.Args["giveawayId"].(string)

	key := statsCacheKey(giveawayId)
	cached, err := s.Rdb.Get(p.Context, key).Result()
	if err == nil && cached != "" {
		st := Stats{}
		if err := json.Unmarshal([]byte(cached), &st); err == nil {
			return map[string]interface{}{
				"giveawayId":   st.GiveawayID,
				"entriesCount": st.EntriesCount,
				"hasWinner":    st.HasWinner,
				"winnerEmail":  st.WinnerEmail,
			}, nil
		}
	}

	st, err := s.computeStats(p.Context, giveawayId)
	if err != nil {
		return nil, err
	}

	b, _ := json.Marshal(st)
	_ = s.Rdb.Set(p.Context, key, string(b), time.Duration(s.Cfg.StatsCacheTTL)*time.Second).Err()

	return map[string]interface{}{
		"giveawayId":   st.GiveawayID,
		"entriesCount": st.EntriesCount,
		"hasWinner":    st.HasWinner,
		"winnerEmail":  st.WinnerEmail,
	}, nil
}

func (s *Service) computeStats(ctx context.Context, giveawayId string) (Stats, error) {
	st := Stats{GiveawayID: giveawayId}

	err := s.Pool.QueryRow(ctx, `
        SELECT count(*) FROM entries WHERE giveaway_id=$1
    `, giveawayId).Scan(&st.EntriesCount)
	if err != nil {
		return Stats{}, err
	}

	var winnerEmail string
	err = s.Pool.QueryRow(ctx, `
        SELECT e.email
        FROM winners w
        JOIN entries e ON e.id = w.entry_id
        WHERE w.giveaway_id=$1
    `, giveawayId).Scan(&winnerEmail)
	if err == nil {
		st.HasWinner = true
		st.WinnerEmail = winnerEmail
	} else if err == pgx.ErrNoRows {
		st.HasWinner = false
		st.WinnerEmail = ""
	} else {
		return Stats{}, err
	}

	return st, nil
}

func (s *Service) isAdmin(ctx context.Context) bool {
	tok := ""
	if v := ctx.Value(middleware.ContextKeyAdminToken); v != nil {
		if str, ok := v.(string); ok {
			tok = str
		}
	}
	return tok != "" && tok == s.Cfg.AdminToken
}

func (s *Service) rateLimit(ctx context.Context, key string, limit int) (bool, error) {
	pipe := s.Rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, time.Minute)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return false, err
	}
	n := int(incr.Val())
	return n <= limit, nil
}

func (s *Service) isGiveawayActive(ctx context.Context, giveawayId string) (bool, error) {
	var startsAt time.Time
	var endsAt time.Time
	err := s.Pool.QueryRow(ctx, `
        SELECT starts_at, ends_at FROM giveaways WHERE id=$1
    `, giveawayId).Scan(&startsAt, &endsAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, errors.New("giveaway not found")
		}
		return false, err
	}

	now := time.Now().UTC()
	return (now.Equal(startsAt) || now.After(startsAt)) && now.Before(endsAt), nil
}

func statsCacheKey(giveawayId string) string {
	return fmt.Sprintf("stats:giveaway:%s", giveawayId)
}
