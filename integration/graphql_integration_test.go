//go:build integration
// +build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func TestIntegration_GiveawayFlow(t *testing.T) {
	baseURL := getenv("API_BASE_URL", "http://localhost:8080")
	adminToken := getenv("ADMIN_TOKEN", "dev-admin-token")

	// Skip cleanly if the API isn't running.
	if !waitForHealthy(t, baseURL, 4*time.Second) {
		t.Skipf("API not reachable at %s. Start it first: `docker compose up --build`", baseURL)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	storeID := createStore(t, ctx, baseURL, "Test Store "+randHex(4))
	giveawayID := createGiveaway(t, ctx, baseURL, storeID)

	// 1) Duplicate entry returns same entry ID (unique constraint behavior)
	ip := "9.9.9.9"
	email := fmt.Sprintf("test+%s@example.com", randHex(6))

	e1 := enterGiveaway(t, ctx, baseURL, giveawayID, email, ip)
	e2 := enterGiveaway(t, ctx, baseURL, giveawayID, email, ip)

	if e1.ID != e2.ID {
		t.Fatalf("expected duplicate entry to return same ID; got %s vs %s", e1.ID, e2.ID)
	}

	// 2) Rate limit: keep entering with different emails until we see rate limit error.
	// Default RATE_LIMIT_PER_MIN is 10. We'll try up to 25 attempts so it's robust.
	rateLimited := false
	for i := 0; i < 25; i++ {
		em := fmt.Sprintf("rate+%d+%s@example.com", i, randHex(4))
		_, errMsg := enterGiveawayMaybeError(t, ctx, baseURL, giveawayID, em, ip)
		if strings.Contains(strings.ToLower(errMsg), "rate limited") {
			rateLimited = true
			break
		}
	}
	if !rateLimited {
		t.Fatalf("expected to hit rate limit but did not. If you raised RATE_LIMIT_PER_MIN, increase attempts or assert differently.")
	}

	// 3) drawWinner requires admin token
	_, errMsg := drawWinnerMaybeError(t, ctx, baseURL, giveawayID, "")
	if !strings.Contains(strings.ToLower(errMsg), "unauthorized") {
		t.Fatalf("expected unauthorized without admin token; got: %q", errMsg)
	}

	// 4) drawWinner is idempotent (same winner returned on subsequent calls)
	w1 := drawWinner(t, ctx, baseURL, giveawayID, adminToken)
	w2 := drawWinner(t, ctx, baseURL, giveawayID, adminToken)

	if w1.EntryID != w2.EntryID || w1.Email != w2.Email {
		t.Fatalf("expected idempotent winner; got %+v then %+v", w1, w2)
	}
}

type entry struct {
	ID         string `json:"id"`
	GiveawayID string `json:"giveawayId"`
	Email      string `json:"email"`
	IP         string `json:"ip"`
	CreatedAt  string `json:"createdAt"`
}

type winner struct {
	GiveawayID string `json:"giveawayId"`
	EntryID    string `json:"entryId"`
	Email      string `json:"email"`
	PickedAt   string `json:"pickedAt"`
}

func createStore(t *testing.T, ctx context.Context, baseURL string, name string) string {
	t.Helper()
	q := fmt.Sprintf(`mutation { createStore(name:%q){ id name } }`, name)

	var out struct {
		Data struct {
			CreateStore struct {
				ID string `json:"id"`
			} `json:"createStore"`
		} `json:"data"`
	}
	postGraphQL(t, ctx, baseURL, q, nil, &out)

	if out.Data.CreateStore.ID == "" {
		t.Fatal("createStore returned empty id")
	}
	return out.Data.CreateStore.ID
}

func createGiveaway(t *testing.T, ctx context.Context, baseURL string, storeID string) string {
	t.Helper()

	starts := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	ends := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)

	q := fmt.Sprintf(`mutation { createGiveaway(storeId:%q, title:%q, startsAt:%q, endsAt:%q){ id } }`,
		storeID, "Launch Giveaway "+randHex(4), starts, ends)

	var out struct {
		Data struct {
			CreateGiveaway struct {
				ID string `json:"id"`
			} `json:"createGiveaway"`
		} `json:"data"`
	}
	postGraphQL(t, ctx, baseURL, q, nil, &out)

	if out.Data.CreateGiveaway.ID == "" {
		t.Fatal("createGiveaway returned empty id")
	}
	return out.Data.CreateGiveaway.ID
}

func enterGiveaway(t *testing.T, ctx context.Context, baseURL string, giveawayID string, email string, ip string) entry {
	t.Helper()
	e, errMsg := enterGiveawayMaybeError(t, ctx, baseURL, giveawayID, email, ip)
	if errMsg != "" {
		t.Fatalf("enterGiveaway unexpected error: %s", errMsg)
	}
	return e
}

func enterGiveawayMaybeError(t *testing.T, ctx context.Context, baseURL string, giveawayID string, email string, ip string) (entry, string) {
	t.Helper()

	q := fmt.Sprintf(`mutation { enterGiveaway(giveawayId:%q, email:%q, ip:%q){ id giveawayId email ip createdAt } }`,
		giveawayID, email, ip)

	var resp gqlResponse
	postGraphQLRaw(t, ctx, baseURL, q, nil, &resp)

	if len(resp.Errors) > 0 {
		return entry{}, resp.Errors[0].Message
	}

	var out struct {
		Data struct {
			EnterGiveaway entry `json:"enterGiveaway"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Data, &out.Data); err != nil {
		t.Fatalf("failed to unmarshal data: %v", err)
	}
	return out.Data.EnterGiveaway, ""
}

func drawWinner(t *testing.T, ctx context.Context, baseURL string, giveawayID string, adminToken string) winner {
	t.Helper()
	w, errMsg := drawWinnerMaybeError(t, ctx, baseURL, giveawayID, adminToken)
	if errMsg != "" {
		t.Fatalf("drawWinner unexpected error: %s", errMsg)
	}
	return w
}

func drawWinnerMaybeError(t *testing.T, ctx context.Context, baseURL string, giveawayID string, adminToken string) (winner, string) {
	t.Helper()

	q := fmt.Sprintf(`mutation { drawWinner(giveawayId:%q){ giveawayId entryId email pickedAt } }`, giveawayID)
	headers := map[string]string{}
	if strings.TrimSpace(adminToken) != "" {
		headers["X-Admin-Token"] = adminToken
	}

	var resp gqlResponse
	postGraphQLRaw(t, ctx, baseURL, q, headers, &resp)

	if len(resp.Errors) > 0 {
		return winner{}, resp.Errors[0].Message
	}

	var out struct {
		Data struct {
			DrawWinner winner `json:"drawWinner"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Data, &out.Data); err != nil {
		t.Fatalf("failed to unmarshal data: %v", err)
	}
	return out.Data.DrawWinner, ""
}

func postGraphQL(t *testing.T, ctx context.Context, baseURL string, query string, headers map[string]string, out interface{}) {
	t.Helper()
	var resp gqlResponse
	postGraphQLRaw(t, ctx, baseURL, query, headers, &resp)

	if len(resp.Errors) > 0 {
		t.Fatalf("graphql error: %s", resp.Errors[0].Message)
	}
	if out == nil {
		return
	}

	// Wrap raw data into {"data": ...} so the caller can unmarshal into its struct.
	wrapped := struct {
		Data json.RawMessage `json:"data"`
	}{Data: resp.Data}

	b, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatalf("marshal wrapped data: %v", err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("unmarshal into output: %v", err)
	}
}

func postGraphQLRaw(t *testing.T, ctx context.Context, baseURL string, query string, headers map[string]string, out *gqlResponse) {
	t.Helper()

	payload := struct {
		Query string `json:"query"`
	}{Query: query}

	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/graphql", bytes.NewReader(bodyBytes))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("http post: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		t.Fatalf("unexpected HTTP status: %s", res.Status)
	}

	dec := json.NewDecoder(res.Body)
	if err := dec.Decode(out); err != nil {
		t.Fatalf("decode graphql response: %v", err)
	}
}

func waitForHealthy(t *testing.T, baseURL string, timeout time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)

	client := &http.Client{Timeout: 800 * time.Millisecond}
	for time.Now().Before(deadline) {
		res, err := client.Get(baseURL + "/healthz")
		if err == nil && res != nil {
			_ = res.Body.Close()
			if res.StatusCode == 200 {
				return true
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func randHex(bytesLen int) string {
	b := make([]byte, bytesLen)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func getenv(key string, def string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	return v
}
