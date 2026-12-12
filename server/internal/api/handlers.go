package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"simple-secure-service/server/internal/avatars"
	profilevalidation "simple-secure-service/server/internal/profile"
	"simple-secure-service/server/internal/supabase"
)

const maxPostLength = 2000

var uuidPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAvatars(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]any{
		"avatars": avatars.List(),
		"default": avatars.Default,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"id":    user.ID,
		"email": user.Email,
	})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	saved, err := s.db.GetProfile(r.Context(), id)
	if err != nil {
		if errors.Is(err, supabase.ErrNotFound) {
			// A user may exist without a profile row. Return the public
			// defaults instead of exposing whether a row exists.
			respondJSON(w, http.StatusOK, map[string]any{
				"profile": supabase.Profile{ID: id, Avatar: avatars.Default},
			})
			return
		}

		s.upstreamError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"profile": saved})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request struct {
		Bio             string `json:"bio"`
		SpotifyTrackURL string `json:"spotify_track_url"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	bio, ok := profilevalidation.NormalizeBio(request.Bio)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_bio")
		return
	}

	spotifyTrackURL, ok := profilevalidation.NormalizeSpotifyTrackURL(request.SpotifyTrackURL)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_spotify_url")
		return
	}

	saved, err := s.db.UpsertProfileDetails(r.Context(), user.Token, user.ID, bio, spotifyTrackURL)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}
	if saved.ID != user.ID {
		s.upstreamError(w, r, errors.New("updated profile does not match the verified user"))
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"profile": saved})
}

func (s *Server) handleListPosts(w http.ResponseWriter, r *http.Request) {
	authorID := strings.TrimSpace(r.URL.Query().Get("author_id"))
	if authorID != "" && !uuidPattern.MatchString(authorID) {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	posts, err := s.db.ListPosts(r.Context(), authorID)
	if err != nil {
		s.upstreamError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"posts": posts})
}

func (s *Server) handleCreatePost(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	content, ok := normalizeContent(request.Content)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_content")
		return
	}

	// The verified user's token is used for the database call. The database
	// trigger sets author_id from auth.uid(); the client cannot supply it,
	// and unknown JSON fields are rejected above.
	post, err := s.db.CreatePost(r.Context(), user.Token, content)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}
	if post.AuthorID != user.ID {
		s.upstreamError(w, r, errors.New("created post author does not match the verified user"))
		return
	}

	respondJSON(w, http.StatusCreated, map[string]any{"post": post})
}

func (s *Server) handleUpdatePost(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	var request struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	content, ok := normalizeContent(request.Content)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_content")
		return
	}

	// Ownership is enforced twice: the query filters by author_id and RLS
	// independently rejects rows that do not belong to auth.uid().
	post, err := s.db.UpdatePost(r.Context(), user.Token, id, user.ID, content)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}
	if post.AuthorID != user.ID {
		s.upstreamError(w, r, errors.New("updated post author does not match the verified user"))
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"post": post})
}

func (s *Server) handleDeletePost(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	if err := s.db.DeletePost(r.Context(), user.Token, id, user.ID); err != nil {
		s.writeDBError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetAvatar(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request struct {
		Avatar string `json:"avatar"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	// Deliberately return the same reasonless error for every rejected value.
	// No whitelist contents, submitted value, or validation detail is echoed.
	if !avatars.IsAllowed(request.Avatar) {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	if err := s.db.UpsertAvatar(r.Context(), user.Token, user.ID, request.Avatar); err != nil {
		var apiErr *supabase.APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden) {
			respondError(w, http.StatusForbidden, "forbidden")
			return
		}

		s.logger.Error("avatar_save_failed", "err", err)
		respondError(w, http.StatusBadGateway, "upstream_error")
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{"avatar": request.Avatar})
}

func normalizeContent(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if utf8.RuneCountInString(value) > maxPostLength {
		return "", false
	}
	return value, true
}

func (s *Server) writeDBError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, supabase.ErrNotFound) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	var apiErr *supabase.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Status {
		case http.StatusUnauthorized:
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		case http.StatusForbidden:
			respondError(w, http.StatusForbidden, "forbidden")
			return
		case http.StatusNotFound:
			respondError(w, http.StatusNotFound, "not_found")
			return
		case http.StatusBadRequest:
			respondError(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}

	s.upstreamError(w, r, err)
}

func (s *Server) upstreamError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("upstream_error", "path", r.URL.Path, "err", err)
	respondError(w, http.StatusBadGateway, "upstream_error")
}
