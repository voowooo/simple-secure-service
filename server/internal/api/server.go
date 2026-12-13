package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"simple-secure-service/server/internal/config"
	"simple-secure-service/server/internal/supabase"
)

type contextKey int

const userContextKey contextKey = iota

type authUser struct {
	ID    string
	Email string
	Token string
}

// Server exposes the application API.
//
// Public routes are marked explicitly. Every other route goes through
// requireAuth, which validates the bearer token with Supabase Auth on every
// request and stores the verified identity in the request context.
type Server struct {
	cfg     config.Config
	db      *supabase.Client
	logger  *slog.Logger
	handler http.Handler
}

func New(cfg config.Config, db *supabase.Client, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{cfg: cfg, db: db, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/avatars", s.handleAvatars)
	mux.HandleFunc("GET /api/profiles/{id}", s.handleGetProfile)
	mux.HandleFunc("GET /api/posts", s.handleListPosts)
	mux.Handle("GET /api/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	mux.Handle("PUT /api/me/profile", s.requireAuth(http.HandlerFunc(s.handleUpdateProfile)))
	mux.Handle("PUT /api/me/avatar", s.requireAuth(http.HandlerFunc(s.handleSetAvatar)))
	mux.Handle("GET /api/me/verification", s.requireAuth(http.HandlerFunc(s.handleMyVerification)))
	mux.Handle("POST /api/me/verification", s.requireAuth(http.HandlerFunc(s.handleCreateVerification)))
	mux.Handle("DELETE /api/me/verification", s.requireAuth(http.HandlerFunc(s.handleCancelVerification)))
	mux.Handle("GET /api/admin/verification-requests", s.requireAdmin(http.HandlerFunc(s.handleListVerificationRequests)))
	mux.Handle("POST /api/admin/verification-requests/{id}/approve", s.requireAdmin(http.HandlerFunc(s.handleApproveVerification)))
	mux.Handle("POST /api/admin/verification-requests/{id}/reject", s.requireAdmin(http.HandlerFunc(s.handleRejectVerification)))
	mux.Handle("POST /api/posts", s.requireAuth(http.HandlerFunc(s.handleCreatePost)))
	mux.Handle("PATCH /api/posts/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdatePost)))
	mux.Handle("DELETE /api/posts/{id}", s.requireAuth(http.HandlerFunc(s.handleDeletePost)))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		respondError(w, http.StatusNotFound, "not_found")
	})

	s.handler = s.cors(s.recoverPanics(s.logRequests(mux)))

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
			ID:    user.ID,
			Email: user.Email,
			Token: token,
		})

		next.ServeHTTP(w, r.WithContext(ctx))
	})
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
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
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
