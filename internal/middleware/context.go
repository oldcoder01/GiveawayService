package middleware

import (
    "context"
    "net"
    "net/http"
    "strings"
    "time"

    "giveaway-service/internal/config"
)

type contextKey string

const (
    ContextKeyAdminToken contextKey = "adminToken"
    ContextKeyClientIP   contextKey = "clientIP"
    ContextKeyRequestID  contextKey = "requestId"
)

func WithRequestContext(cfg config.Config, next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        reqID := r.Header.Get("X-Request-Id")
        if strings.TrimSpace(reqID) == "" {
            reqID = time.Now().UTC().Format("20060102T150405.000000000Z")
        }

        adminToken := r.Header.Get("X-Admin-Token")
        clientIP := extractClientIP(r)

        ctx := r.Context()
        ctx = context.WithValue(ctx, ContextKeyAdminToken, adminToken)
        ctx = context.WithValue(ctx, ContextKeyClientIP, clientIP)
        ctx = context.WithValue(ctx, ContextKeyRequestID, reqID)

        w.Header().Set("X-Request-Id", reqID)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}

func extractClientIP(r *http.Request) string {
    // Prefer X-Forwarded-For if behind a proxy.
    xff := r.Header.Get("X-Forwarded-For")
    if strings.TrimSpace(xff) != "" {
        parts := strings.Split(xff, ",")
        if len(parts) > 0 {
            ip := strings.TrimSpace(parts[0])
            if ip != "" {
                return ip
            }
        }
    }

    host, _, err := net.SplitHostPort(r.RemoteAddr)
    if err == nil && host != "" {
        return host
    }
    return ""
}
