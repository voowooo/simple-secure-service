package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"simple-secure-service/server/internal/avatars"
	"simple-secure-service/server/internal/images"
	profilevalidation "simple-secure-service/server/internal/profile"
	"simple-secure-service/server/internal/supabase"
)

const (
	maxPostLength       = 2000
	defaultPostPageSize = 30
	maxPostPageSize     = 50
	maxPostOffset       = 100_000
	defaultDisplayName  = "Пользователь"
)

var uuidPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

// postResponse is the only post shape the API returns. image_path is never
// exposed: clients receive a versioned proxy URL instead, so a replaced image
// can never be served from an immutable cache.
type postResponse struct {
	ID             string  `json:"id"`
	AuthorID       string  `json:"author_id"`
	AuthorName     string  `json:"author_name"`
	AuthorAvatar   string  `json:"author_avatar"`
	AuthorVerified bool    `json:"author_verified"`
	Content        string  `json:"content"`
	ImageURL       *string `json:"image_url"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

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

	// Both flags are fail-closed: an upstream problem hides the badge and the
	// admin tools rather than granting them.
	isAdmin, err := s.db.IsAdmin(r.Context(), user.Token)
	if err != nil {
		s.logger.Warn("admin_flag_unavailable", "user_id", user.ID, "err", err)
	}

	verified, err := s.db.IsVerified(r.Context(), user.ID)
	if err != nil {
		s.logger.Warn("verified_flag_unavailable", "user_id", user.ID, "err", err)
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"id":              user.ID,
		"email":           user.Email,
		"email_confirmed": user.EmailConfirmed,
		"is_admin":        isAdmin,
		"verified":        verified,
	})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	// A security-definer RPC returns only public fields. Direct reads of
	// public.profiles are limited to the owner's row, so this endpoint cannot
	// be used to enumerate users. Unknown profiles are honest 404s.
	saved, err := s.db.GetProfile(r.Context(), id)
	if err != nil {
		if errors.Is(err, supabase.ErrNotFound) {
			respondError(w, http.StatusNotFound, "not_found")
			return
		}

		s.upstreamError(w, r, err)
		return
	}

	if saved.Avatar == "" {
		saved.Avatar = avatars.Default
	}
	if saved.DisplayName == "" {
		saved.DisplayName = defaultDisplayName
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
		DisplayName     string `json:"display_name"`
		Bio             string `json:"bio"`
		SpotifyTrackURL string `json:"spotify_track_url"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	displayName, ok := profilevalidation.NormalizeDisplayName(request.DisplayName)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_display_name")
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

	saved, err := s.db.UpsertProfileDetails(r.Context(), user.Token, user.ID, displayName, bio, spotifyTrackURL)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}
	if saved.ID != user.ID {
		s.upstreamError(w, r, errors.New("updated profile does not match the verified user"))
		return
	}

	if saved.Avatar == "" {
		saved.Avatar = avatars.Default
	}
	if saved.DisplayName == "" {
		saved.DisplayName = defaultDisplayName
	}

	respondJSON(w, http.StatusOK, map[string]any{"profile": saved})
}

func (s *Server) handleListPosts(w http.ResponseWriter, r *http.Request) {
	authorID := strings.TrimSpace(r.URL.Query().Get("author_id"))
	if authorID != "" && !uuidPattern.MatchString(authorID) {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	limit, offset, ok := parsePagination(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	// Ask for one extra row to report whether another page exists without a
	// second COUNT query.
	posts, err := s.db.ListPosts(r.Context(), authorID, limit+1, offset)
	if err != nil {
		s.upstreamError(w, r, err)
		return
	}

	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"posts":    s.annotatePosts(r.Context(), posts),
		"has_more": hasMore,
	})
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

	respondJSON(w, http.StatusCreated, map[string]any{
		"post": s.annotatePost(r.Context(), post),
	})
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

	respondJSON(w, http.StatusOK, map[string]any{
		"post": s.annotatePost(r.Context(), post),
	})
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

	imagePath, err := s.db.DeletePost(r.Context(), user.Token, id, user.ID)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}

	// The post row is already gone, so a failed Storage cleanup must not make
	// the request fail. The orphaned object is private and unreachable through
	// the API because its post no longer exists.
	if imagePath != "" {
		if err := s.db.DeletePostImage(r.Context(), user.Token, imagePath); err != nil {
			s.logger.Warn("post_image_cleanup_failed", "post_id", id, "err", err)
		}
	}

	respondJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUploadPostImage(w http.ResponseWriter, r *http.Request) {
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

	// Ownership is checked before any bytes are decoded. RLS protects the
	// Storage write and the attach RPC independently.
	current, err := s.db.GetOwnedPost(r.Context(), user.Token, id, user.ID)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}

	if r.ContentLength > maxImageRequestBytes {
		respondError(w, http.StatusRequestEntityTooLarge, "image_too_large")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageRequestBytes)
	if err := r.ParseMultipartForm(images.MaxUploadBytes); err != nil {
		respondError(w, http.StatusBadRequest, "invalid_image")
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, _, err := r.FormFile("image")
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid_image")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, images.MaxUploadBytes+1))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid_image")
		return
	}
	if len(raw) > images.MaxUploadBytes {
		respondError(w, http.StatusRequestEntityTooLarge, "image_too_large")
		return
	}

	// The client's file name and MIME type are ignored completely. Only the
	// decoded pixels are trusted, and they are re-encoded from scratch.
	processed, err := images.Process(raw)
	if err != nil {
		if errors.Is(err, images.ErrTooLarge) {
			respondError(w, http.StatusRequestEntityTooLarge, "image_too_large")
			return
		}
		respondError(w, http.StatusBadRequest, "invalid_image")
		return
	}

	path, err := newPostImagePath(user.ID, id, processed.Extension)
	if err != nil {
		s.upstreamError(w, r, err)
		return
	}

	if err := s.db.UploadPostImage(r.Context(), user.Token, path, processed.Data, processed.ContentType); err != nil {
		s.writeDBError(w, r, err)
		return
	}

	updated, err := s.db.AttachPostImage(r.Context(), user.Token, id, path)
	if err != nil {
		// The metadata update failed, so the new object must not survive.
		if cleanupErr := s.db.DeletePostImage(r.Context(), user.Token, path); cleanupErr != nil {
			s.logger.Warn("post_image_cleanup_failed", "post_id", id, "err", cleanupErr)
		}
		s.writeDBError(w, r, err)
		return
	}
	if updated.AuthorID != user.ID {
		s.upstreamError(w, r, errors.New("updated post author does not match the verified user"))
		return
	}

	if current.ImagePath != nil && *current.ImagePath != "" && *current.ImagePath != path {
		if err := s.db.DeletePostImage(r.Context(), user.Token, *current.ImagePath); err != nil {
			s.logger.Warn("post_image_cleanup_failed", "post_id", id, "err", err)
		}
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"post": s.annotatePost(r.Context(), updated),
	})
}

func (s *Server) handleDeletePostImage(w http.ResponseWriter, r *http.Request) {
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

	current, err := s.db.GetOwnedPost(r.Context(), user.Token, id, user.ID)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}
	if current.ImagePath == nil || *current.ImagePath == "" {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	updated, err := s.db.ClearPostImage(r.Context(), user.Token, id)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}

	if err := s.db.DeletePostImage(r.Context(), user.Token, *current.ImagePath); err != nil {
		// The reference is already removed, so the image is unreachable even
		// if Storage cleanup fails. Report success and log the orphan.
		s.logger.Warn("post_image_cleanup_failed", "post_id", id, "err", err)
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"post": s.annotatePost(r.Context(), updated),
	})
}

func (s *Server) handleGetPostImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	post, err := s.db.GetPost(r.Context(), id)
	if err != nil {
		if errors.Is(err, supabase.ErrNotFound) {
			respondError(w, http.StatusNotFound, "not_found")
			return
		}
		s.upstreamError(w, r, err)
		return
	}
	if post.ImagePath == nil || *post.ImagePath == "" {
		respondError(w, http.StatusNotFound, "not_found")
		return
	}

	stored, err := s.db.OpenPostImage(r.Context(), *post.ImagePath)
	if err != nil {
		var apiErr *supabase.APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			respondError(w, http.StatusNotFound, "not_found")
			return
		}
		s.upstreamError(w, r, err)
		return
	}
	defer stored.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(stored.Body, images.MaxUploadBytes+1))
	if err != nil || len(raw) > images.MaxUploadBytes {
		s.upstreamError(w, r, errors.New("stored image could not be read"))
		return
	}

	// Verify the stored bytes again. The content type always comes from the
	// file signature, never from the Storage response or the database.
	contentType, extension, err := images.Detect(raw)
	if err != nil {
		s.upstreamError(w, r, errors.New("stored object is not a supported image"))
		return
	}

	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`

	if matchesETag(r.Header.Get("If-None-Match"), etag) {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.Header().Set("Content-Disposition", `inline; filename="post-image.`+extension+`"`)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", etag)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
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

func (s *Server) handleMyVerification(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	request, err := s.db.GetMyVerificationRequest(r.Context(), user.Token, user.ID)
	if err != nil {
		if errors.Is(err, supabase.ErrNotFound) {
			respondJSON(w, http.StatusOK, map[string]any{"request": nil})
			return
		}

		s.writeDBError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"request": request})
}

func (s *Server) handleCreateVerification(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// The body must be empty. Identity is taken only from the verified token;
	// unknown fields such as user_id or status are rejected.
	var request struct{}
	if !decodeJSON(w, r, &request) {
		return
	}

	verified, err := s.db.IsVerified(r.Context(), user.ID)
	if err != nil {
		s.upstreamError(w, r, err)
		return
	}
	if verified {
		respondError(w, http.StatusConflict, "already_verified")
		return
	}

	saved, err := s.db.CreateVerificationRequest(r.Context(), user.Token)
	if err != nil {
		var apiErr *supabase.APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
			respondError(w, http.StatusConflict, "request_exists")
			return
		}

		s.writeDBError(w, r, err)
		return
	}
	if saved.UserID != user.ID {
		s.upstreamError(w, r, errors.New("created verification request does not match the verified user"))
		return
	}

	respondJSON(w, http.StatusCreated, map[string]any{"request": saved})
}

func (s *Server) handleCancelVerification(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := s.db.CancelVerificationRequest(r.Context(), user.Token, user.ID); err != nil {
		s.writeDBError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListVerificationRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	requests, err := s.db.ListPendingVerificationRequests(r.Context(), user.Token)
	if err != nil {
		s.writeDBError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"requests": requests})
}

func (s *Server) handleApproveVerification(w http.ResponseWriter, r *http.Request) {
	s.decideVerification(w, r, true)
}

func (s *Server) handleRejectVerification(w http.ResponseWriter, r *http.Request) {
	s.decideVerification(w, r, false)
}

func (s *Server) decideVerification(w http.ResponseWriter, r *http.Request, approve bool) {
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

	request, err := s.db.DecideVerificationRequest(r.Context(), user.Token, id, approve)
	if err != nil {
		var apiErr *supabase.APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusConflict || apiErr.Code == "22000") {
			respondError(w, http.StatusConflict, "already_decided")
			return
		}

		s.writeDBError(w, r, err)
		return
	}

	wantStatus := "rejected"
	if approve {
		wantStatus = "approved"
	}
	if request.Status != wantStatus || request.DecidedBy != user.ID {
		s.upstreamError(w, r, errors.New("decided verification request does not match the administrator action"))
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{"request": request})
}

// annotatePosts adds public author data and verification badges. Profiles are
// resolved by one security-definer RPC; a failure degrades to the stored author
// name and the initials avatar instead of breaking the feed.
func (s *Server) annotatePosts(ctx context.Context, posts []supabase.Post) []postResponse {
	views := make([]postResponse, len(posts))
	for i := range posts {
		views[i] = s.postView(posts[i])
	}
	if len(posts) == 0 {
		return views
	}

	authorIDs := make([]string, 0, len(posts))
	seen := make(map[string]bool, len(posts))
	for _, post := range posts {
		if !seen[post.AuthorID] {
			seen[post.AuthorID] = true
			authorIDs = append(authorIDs, post.AuthorID)
		}
	}

	if profiles, err := s.db.GetPublicProfiles(ctx, authorIDs); err == nil {
		for i := range views {
			profile, ok := profiles[views[i].AuthorID]
			if !ok {
				continue
			}
			if profile.DisplayName != "" {
				views[i].AuthorName = profile.DisplayName
			}
			views[i].AuthorAvatar = profile.Avatar
		}
	} else {
		s.logger.Warn("public_profiles_unavailable", "err", err)
	}

	if verified, err := s.db.VerifiedUserIDs(ctx, authorIDs); err == nil {
		for i := range views {
			views[i].AuthorVerified = verified[views[i].AuthorID]
		}
	} else {
		// A badge lookup failure must not take the feed down or invent badges.
		s.logger.Warn("verified_users_unavailable", "err", err)
	}

	return views
}

func (s *Server) annotatePost(ctx context.Context, post supabase.Post) postResponse {
	return s.annotatePosts(ctx, []supabase.Post{post})[0]
}

func (s *Server) postView(post supabase.Post) postResponse {
	view := postResponse{
		ID:             post.ID,
		AuthorID:       post.AuthorID,
		AuthorName:     post.AuthorName,
		AuthorAvatar:   post.AuthorAvatar,
		AuthorVerified: post.AuthorVerified,
		Content:        post.Content,
		ImageURL:       postImageURL(post.ID, post.ImagePath),
		CreatedAt:      post.CreatedAt,
		UpdatedAt:      post.UpdatedAt,
	}
	if view.AuthorName == "" {
		view.AuthorName = defaultDisplayName
	}
	return view
}

func postImageURL(postID string, path *string) *string {
	if path == nil || *path == "" {
		return nil
	}

	sum := sha256.Sum256([]byte(*path))
	url := "/api/posts/" + postID + "/image?v=" + hex.EncodeToString(sum[:8])
	return &url
}

func newPostImagePath(userID, postID, extension string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("images: generate name: %w", err)
	}

	return userID + "/" + postID + "/" + hex.EncodeToString(random) + "." + extension, nil
}

func matchesETag(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

func parsePagination(r *http.Request) (limit, offset int, ok bool) {
	limit = defaultPostPageSize
	if value := strings.TrimSpace(r.URL.Query().Get("limit")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxPostPageSize {
			return 0, 0, false
		}
		limit = parsed
	}

	if value := strings.TrimSpace(r.URL.Query().Get("offset")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed > maxPostOffset {
			return 0, 0, false
		}
		offset = parsed
	}

	return limit, offset, true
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
		case http.StatusRequestEntityTooLarge:
			respondError(w, http.StatusRequestEntityTooLarge, "image_too_large")
			return
		}
	}

	s.upstreamError(w, r, err)
}

func (s *Server) upstreamError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("upstream_error", "path", r.URL.Path, "err", err)
	respondError(w, http.StatusBadGateway, "upstream_error")
}

const maxImageRequestBytes = images.MaxUploadBytes + (1 << 20)
