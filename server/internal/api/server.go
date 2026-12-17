package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"simple-secure-service/server/internal/config"
	"simple-secure-service/server/internal/supabase"
)

type contextKey int

const userContextKey contextKey = iota

type authUser struct {
	ID             string
	Email          string
	EmailConfirmed bool
	Token          string
}

// Server exposes the application API.
//
// Public routes are marked explicitly. Every other route goes through
// requireAuth, which validates the bearer token with Supabase Auth on every
// request and stores the verified identity in the request context.
type Server struct {
	cfg      config.Config
	db       *supabase.Client
	logger   *slog.Logger
	handler  http.Handler
	limiters struct {
		ip          *rateLimiter
		write       *rateLimiter
		postCreate  *rateLimiter
		imageUpload *rateLimiter
	}
}

func New(cfg config.Config, db *supabase.Client, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{cfg: cfg, db: db, logger: logger}
	s.limiters.ip = newRateLimiter(300, time.Minute)
	s.limiters.write = newRateLimiter(40, time.Minute)
	s.limiters.postCreate = newRateLimiter(10, time.Minute)
	s.limiters.imageUpload = newRateLimiter(10, 5*time.Minute)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/avatars", s.handleAvatars)
	mux.HandleFunc("GET /api/profiles/{id}", s.handleGetProfile)
	mux.HandleFunc("GET /api/posts", s.handleListPosts)
	mux.HandleFunc("GET /api/posts/{id}/image", s.handleGetPostImage)
	mux.Handle("GET /api/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	mux.Handle("PUT /api/me/profile", s.protectedWrite(s.limiters.write, "profile", http.HandlerFunc(s.handleUpdateProfile)))
	mux.Handle("PUT /api/me/avatar", s.protectedWrite(s.limiters.write, "profile", http.HandlerFunc(s.handleSetAvatar)))
	mux.Handle("GET /api/me/verification", s.requireAuth(http.HandlerFunc(s.handleMyVerification)))
	mux.Handle("POST /api/me/verification", s.protectedWrite(s.limiters.write, "verification", http.HandlerFunc(s.handleCreateVerification)))
	mux.Handle("DELETE /api/me/verification", s.protectedWrite(s.limiters.write, "verification", http.HandlerFunc(s.handleCancelVerification)))
	mux.Handle("GET /api/admin/verification-requests", s.requireAdmin(http.HandlerFunc(s.handleListVerificationRequests)))
	mux.Handle("POST /api/admin/verification-requests/{id}/approve", s.requireAdmin(s.requireConfirmedEmail(http.HandlerFunc(s.handleApproveVerification))))
	mux.Handle("POST /api/admin/verification-requests/{id}/reject", s.requireAdmin(s.requireConfirmedEmail(http.HandlerFunc(s.handleRejectVerification))))
	mux.Handle("POST /api/posts", s.protectedWrite(s.limiters.postCreate, "posts:create", http.HandlerFunc(s.handleCreatePost)))
	mux.Handle("PATCH /api/posts/{id}", s.protectedWrite(s.limiters.write, "posts:write", http.HandlerFunc(s.handleUpdatePost)))
	mux.Handle("DELETE /api/posts/{id}", s.protectedWrite(s.limiters.write, "posts:write", http.HandlerFunc(s.handleDeletePost)))
	mux.Handle("POST /api/posts/{id}/image", s.protectedWrite(s.limiters.imageUpload, "posts:image", http.HandlerFunc(s.handleUploadPostImage)))
	mux.Handle("DELETE /api/posts/{id}/image", s.protectedWrite(s.limiters.imageUpload, "posts:image", http.HandlerFunc(s.handleDeletePostImage)))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		respondError(w, http.StatusNotFound, "not_found")
	})

	// Order: security headers on every response (including preflight), then
	// CORS, panic recovery, request logging and the per-IP rate limit.
	s.handler = s.securityHeaders(s.cors(s.recoverPanics(s.logRequests(s.limitByIP(mux)))))

	return s
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		user, err := s.db.GetUser(r.Context(), token)
		if err != nil {
			if errors.Is(err, supabase.ErrUnauthorized) {
				respondError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			s.logger.Error("auth_check_failed", "path", r.URL.Path, "err", err)
			respondError(w, http.StatusServiceUnavailable, "upstream_unavailable")
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, authUser{
			ID:             user.ID,
			Email:          user.Email,
			EmailConfirmed: user.EmailConfirmed(),
			Token:          token,
		})

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireConfirmedEmail blocks writes from an account whose address Supabase
// Auth has not confirmed. With confirmations disabled Supabase sets the field
// at signup, so this only starts rejecting requests after the project enables
// email confirmation (see README).
func (s *Server) requireConfirmedEmail(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !user.EmailConfirmed {
			respondError(w, http.StatusForbidden, "email_not_confirmed")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// protectedWrite authenticates, requires a confirmed email and applies a
// per-user rate limit before the handler runs.
func (s *Server) protectedWrite(limiter *rateLimiter, scope string, next http.Handler) http.Handler {
	return s.requireAuth(s.requireConfirmedEmail(s.limitByUser(limiter, scope, next)))
}

func userFromContext(ctx context.Context) (authUser, bool) {
	user, ok := ctx.Value(userContextKey).(authUser)
	return user, ok
}

// requireAdmin authenticates the request first, then asks the database
// whether the verified caller is an administrator. The role is never read
// from the request body, headers or frontend state.
func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		isAdmin, err := s.db.IsAdmin(r.Context(), user.Token)
		if err != nil {
			var apiErr *supabase.APIError
			if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden) {
				respondError(w, http.StatusForbidden, "forbidden")
				return
			}

			s.logger.Error("admin_check_failed", "path", r.URL.Path, "err", err)
			respondError(w, http.StatusServiceUnavailable, "upstream_unavailable")
			return
		}
		if !isAdmin {
			respondError(w, http.StatusForbidden, "forbidden")
			return
		}

		next.ServeHTTP(w, r)
	}))
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}

	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}

	token := strings.TrimSpace(parts[1])
	return token, token != ""
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		respondError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return false
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return false
	}

	return true
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}

	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func respondError(w http.ResponseWriter, status int, code string) {
	respondJSON(w, status, map[string]string{"error": code})
}

// securityHeaders sets the headers the API can enforce itself. The frontend
// host and the CDN in front of the API need their own configuration for
// clickjacking and HSTS; see README.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		header.Set("Cross-Origin-Resource-Policy", "cross-origin")
		header.Set("Cache-Control", "no-store")

		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	allowed := s.cfg.CORSOrigin

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (allowed == "*" || origin == allowed) {
			if allowed == "*" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, If-None-Match")
			w.Header().Set("Access-Control-Expose-Headers", "ETag")
			w.Header().Set("Access-Control-Max-Age", "600")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// limitByIP applies a coarse ceiling to every request before routing, so a
// single client cannot hammer public reads or authentication checks.
func (s *Server) limitByIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := s.limiters.ip.allow("ip:" + clientIP(r))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			respondError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// limitByUser applies the per-account limit to authenticated writes.
func (s *Server) limitByUser(limiter *rateLimiter, scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		allowed, retryAfter := limiter.allow(scope + ":" + user.ID)
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			respondError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	// Render and most reverse proxies overwrite X-Forwarded-For. Use its first
	// hop, then fall back to the connection address.
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
		if first != "" {
			return first
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}

	return r.RemoteAddr
}

type rateWindow struct {
	start time.Time
	count int
}

type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	period  time.Duration
	entries map[string]rateWindow
}

func newRateLimiter(limit int, period time.Duration) *rateLimiter {
	return &rateLimiter{
		limit:   limit,
		period:  period,
		entries: make(map[string]rateWindow),
	}
}

// allow reports whether the key may proceed and, if not, how long remains in
// the current window.
func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.entries) > 50_000 {
		for entryKey, window := range l.entries {
			if now.Sub(window.start) >= l.period {
				delete(l.entries, entryKey)
			}
		}
	}

	window, ok := l.entries[key]
	if !ok || now.Sub(window.start) >= l.period {
		l.entries[key] = rateWindow{start: now, count: 1}
		return true, 0
	}

	if window.count >= l.limit {
		return false, l.period - now.Sub(window.start)
	}

	window.count++
	l.entries[key] = window

	return true, 0
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		s.logger.Info(
			"http_request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic_recovered", "path", r.URL.Path, "err", recovered)
				respondError(w, http.StatusInternalServerError, "internal_error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}
