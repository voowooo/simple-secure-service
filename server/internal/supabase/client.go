package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrUnauthorized means Supabase Auth rejected the access token.
	ErrUnauthorized = errors.New("supabase: unauthorized")
	// ErrNotFound means the requested row does not exist or is not owned by the caller.
	ErrNotFound = errors.New("supabase: not found")
)

// APIError describes a non-2xx response from Supabase.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("supabase: http %d %s: %s", e.Status, e.Code, e.Message)
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type Post struct {
	ID             string `json:"id"`
	AuthorID       string `json:"author_id"`
	AuthorName     string `json:"author_name"`
	AuthorVerified bool   `json:"author_verified"`
	Content        string `json:"content"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type Profile struct {
	ID              string `json:"id"`
	Avatar          string `json:"avatar"`
	Bio             string `json:"bio"`
	SpotifyTrackURL string `json:"spotify_track_url"`
	Verified        bool   `json:"verified"`
	CreatedAt       string `json:"created_at"`
}

// VerificationRequest is a user's application for a verification badge.
type VerificationRequest struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DecidedAt string `json:"decided_at"`
	DecidedBy string `json:"decided_by"`
}

const verificationRequestFields = "id,user_id,status,created_at,updated_at,decided_at,decided_by"

// Client talks to Supabase Auth and PostgREST.
//
// Data requests carry the end user's access token. That means Postgres RLS
// authorizes every read and write, and the server never needs a service_role
// key or a direct database password.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) GetUser(ctx context.Context, token string) (User, error) {
	if strings.TrimSpace(token) == "" {
		return User{}, ErrUnauthorized
	}

	resp, err := c.request(ctx, http.MethodGet, "/auth/v1/user", token, nil, "")
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden) {
			return User{}, ErrUnauthorized
		}
		return User{}, err
	}
	defer resp.Body.Close()

	var user User
	if err := decodeLimited(resp.Body, &user); err != nil {
		return User{}, fmt.Errorf("supabase: decode user: %w", err)
	}
	if user.ID == "" {
		return User{}, ErrUnauthorized
	}

	return user, nil
}

func (c *Client) GetProfile(ctx context.Context, userID string) (Profile, error) {
	query := url.Values{}
	query.Set("select", "id,avatar,bio,spotify_track_url,created_at")
	query.Set("id", "eq."+userID)
	query.Set("limit", "1")

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/profiles?"+query.Encode(), "", nil, "")
	if err != nil {
		return Profile{}, err
	}
	defer resp.Body.Close()

	var profiles []Profile
	if err := decodeLimited(resp.Body, &profiles); err != nil {
		return Profile{}, fmt.Errorf("supabase: decode profile: %w", err)
	}
	if len(profiles) == 0 {
		return Profile{}, ErrNotFound
	}

	return profiles[0], nil
}

// IsAdmin asks PostgREST to evaluate public.is_admin() with the caller's
// token. The role is never supplied by the client and the function only
// reveals the caller's own role.
func (c *Client) IsAdmin(ctx context.Context, token string) (bool, error) {
	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/is_admin", token, struct{}{}, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	var isAdmin bool
	if err := decodeLimited(resp.Body, &isAdmin); err != nil {
		return false, fmt.Errorf("supabase: decode admin flag: %w", err)
	}

	return isAdmin, nil
}

// IsVerified reports whether the user has a public verification badge.
func (c *Client) IsVerified(ctx context.Context, userID string) (bool, error) {
	query := url.Values{}
	query.Set("select", "user_id")
	query.Set("user_id", "eq."+userID)
	query.Set("limit", "1")

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/verified_users?"+query.Encode(), "", nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	var rows []struct {
		UserID string `json:"user_id"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return false, fmt.Errorf("supabase: decode verified user: %w", err)
	}

	return len(rows) > 0, nil
}

// VerifiedUserIDs returns the verified subset of the supplied author ids so
// the feed can be annotated with one extra query instead of one per post.
func (c *Client) VerifiedUserIDs(ctx context.Context, userIDs []string) (map[string]bool, error) {
	verified := make(map[string]bool)
	if len(userIDs) == 0 {
		return verified, nil
	}

	query := url.Values{}
	query.Set("select", "user_id")
	query.Set("user_id", "in.("+strings.Join(userIDs, ",")+")")
	query.Set("limit", "1000")

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/verified_users?"+query.Encode(), "", nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rows []struct {
		UserID string `json:"user_id"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return nil, fmt.Errorf("supabase: decode verified users: %w", err)
	}
	for _, row := range rows {
		verified[row.UserID] = true
	}

	return verified, nil
}

// GetMyVerificationRequest returns the caller's latest request, if any.
func (c *Client) GetMyVerificationRequest(ctx context.Context, token, userID string) (VerificationRequest, error) {
	query := url.Values{}
	query.Set("select", verificationRequestFields)
	query.Set("user_id", "eq."+userID)
	query.Set("order", "created_at.desc")
	query.Set("limit", "1")

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/verification_requests?"+query.Encode(), token, nil, "")
	if err != nil {
		return VerificationRequest{}, err
	}
	defer resp.Body.Close()

	var rows []VerificationRequest
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return VerificationRequest{}, fmt.Errorf("supabase: decode verification request: %w", err)
	}
	if len(rows) == 0 {
		return VerificationRequest{}, ErrNotFound
	}

	return rows[0], nil
}

// CreateVerificationRequest submits a pending request for the caller. user_id
// and status are still forced by the database trigger.
func (c *Client) CreateVerificationRequest(ctx context.Context, token string) (VerificationRequest, error) {
	query := url.Values{}
	query.Set("select", verificationRequestFields)

	payload := map[string]string{"status": "pending"}

	resp, err := c.request(
		ctx,
		http.MethodPost,
		"/rest/v1/verification_requests?"+query.Encode(),
		token,
		payload,
		"return=representation",
	)
	if err != nil {
		return VerificationRequest{}, err
	}
	defer resp.Body.Close()

	var rows []VerificationRequest
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return VerificationRequest{}, fmt.Errorf("supabase: decode created verification request: %w", err)
	}
	if len(rows) != 1 {
		return VerificationRequest{}, fmt.Errorf("supabase: unexpected verification request insert response: %d rows", len(rows))
	}

	return rows[0], nil
}

// CancelVerificationRequest withdraws the caller's pending request.
func (c *Client) CancelVerificationRequest(ctx context.Context, token, userID string) error {
	query := url.Values{}
	query.Set("user_id", "eq."+userID)
	query.Set("status", "eq.pending")
	query.Set("select", "id")

	resp, err := c.request(
		ctx,
		http.MethodDelete,
		"/rest/v1/verification_requests?"+query.Encode(),
		token,
		nil,
		"return=representation",
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var rows []struct {
		ID string `json:"id"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return fmt.Errorf("supabase: decode cancelled verification request: %w", err)
	}
	if len(rows) == 0 {
		return ErrNotFound
	}

	return nil
}

// ListPendingVerificationRequests is used by the administrator queue. RLS
// limits the rows, and the API additionally checks the administrator role.
func (c *Client) ListPendingVerificationRequests(ctx context.Context, token string) ([]VerificationRequest, error) {
	query := url.Values{}
	query.Set("select", verificationRequestFields)
	query.Set("status", "eq.pending")
	query.Set("order", "created_at.asc")
	query.Set("limit", "100")

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/verification_requests?"+query.Encode(), token, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var requests []VerificationRequest
	if err := decodeLimited(resp.Body, &requests); err != nil {
		return nil, fmt.Errorf("supabase: decode verification requests: %w", err)
	}

	return requests, nil
}

// DecideVerificationRequest calls the security-definer RPC. The function
// repeats the administrator check, so a compromised API check is not enough.
func (c *Client) DecideVerificationRequest(ctx context.Context, token, requestID string, approve bool) (VerificationRequest, error) {
	payload := map[string]any{
		"request_id": requestID,
		"approve":    approve,
	}

	resp, err := c.request(
		ctx,
		http.MethodPost,
		"/rest/v1/rpc/decide_verification_request",
		token,
		payload,
		"",
	)
	if err != nil {
		return VerificationRequest{}, err
	}
	defer resp.Body.Close()

	var request VerificationRequest
	if err := decodeLimited(resp.Body, &request); err != nil {
		return VerificationRequest{}, fmt.Errorf("supabase: decode decided verification request: %w", err)
	}

	return request, nil
}

func (c *Client) ListPosts(ctx context.Context, authorID string) ([]Post, error) {
	query := url.Values{}
	query.Set("select", "*")
	query.Set("order", "created_at.desc")
	query.Set("limit", "50")
	if authorID != "" {
		query.Set("author_id", "eq."+authorID)
	}

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/posts?"+query.Encode(), "", nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var posts []Post
	if err := decodeLimited(resp.Body, &posts); err != nil {
		return nil, fmt.Errorf("supabase: decode posts: %w", err)
	}
	return posts, nil
}

func (c *Client) CreatePost(ctx context.Context, token, content string) (Post, error) {
	payload := map[string]string{"content": content}

	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/posts?select=*", token, payload, "return=representation")
	if err != nil {
		return Post{}, err
	}
	defer resp.Body.Close()

	var posts []Post
	if err := decodeLimited(resp.Body, &posts); err != nil {
		return Post{}, fmt.Errorf("supabase: decode created post: %w", err)
	}
	if len(posts) != 1 {
		return Post{}, fmt.Errorf("supabase: unexpected insert response: %d rows", len(posts))
	}

	return posts[0], nil
}

func (c *Client) UpdatePost(ctx context.Context, token, id, userID, content string) (Post, error) {
	query := url.Values{}
	query.Set("id", "eq."+id)
	query.Set("author_id", "eq."+userID)
	query.Set("select", "*")

	payload := map[string]string{"content": content}

	resp, err := c.request(ctx, http.MethodPatch, "/rest/v1/posts?"+query.Encode(), token, payload, "return=representation")
	if err != nil {
		return Post{}, err
	}
	defer resp.Body.Close()

	var posts []Post
	if err := decodeLimited(resp.Body, &posts); err != nil {
		return Post{}, fmt.Errorf("supabase: decode updated post: %w", err)
	}
	if len(posts) == 0 {
		return Post{}, ErrNotFound
	}
	if len(posts) != 1 {
		return Post{}, fmt.Errorf("supabase: unexpected update response: %d rows", len(posts))
	}

	return posts[0], nil
}

func (c *Client) DeletePost(ctx context.Context, token, id, userID string) error {
	query := url.Values{}
	query.Set("id", "eq."+id)
	query.Set("author_id", "eq."+userID)
	query.Set("select", "id")

	resp, err := c.request(ctx, http.MethodDelete, "/rest/v1/posts?"+query.Encode(), token, nil, "return=representation")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var rows []struct {
		ID string `json:"id"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return fmt.Errorf("supabase: decode deleted post: %w", err)
	}
	if len(rows) == 0 {
		return ErrNotFound
	}

	return nil
}

func (c *Client) UpsertAvatar(ctx context.Context, token, userID, avatar string) error {
	query := url.Values{}
	query.Set("on_conflict", "id")
	query.Set("select", "id,avatar")

	payload := map[string]string{
		"id":     userID,
		"avatar": avatar,
	}

	resp, err := c.request(
		ctx,
		http.MethodPost,
		"/rest/v1/profiles?"+query.Encode(),
		token,
		payload,
		"resolution=merge-duplicates,return=representation",
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var rows []struct {
		ID     string `json:"id"`
		Avatar string `json:"avatar"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return fmt.Errorf("supabase: decode profile: %w", err)
	}
	if len(rows) != 1 || rows[0].ID != userID || rows[0].Avatar != avatar {
		return fmt.Errorf("supabase: unexpected profile response")
	}

	return nil
}

func (c *Client) UpsertProfileDetails(ctx context.Context, token, userID, bio, spotifyTrackURL string) (Profile, error) {
	query := url.Values{}
	query.Set("on_conflict", "id")
	query.Set("select", "id,avatar,bio,spotify_track_url,created_at")

	payload := map[string]any{
		"id":                userID,
		"bio":               bio,
		"spotify_track_url": nil,
	}
	if spotifyTrackURL != "" {
		payload["spotify_track_url"] = spotifyTrackURL
	}

	resp, err := c.request(
		ctx,
		http.MethodPost,
		"/rest/v1/profiles?"+query.Encode(),
		token,
		payload,
		"resolution=merge-duplicates,return=representation",
	)
	if err != nil {
		return Profile{}, err
	}
	defer resp.Body.Close()

	var rows []Profile
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return Profile{}, fmt.Errorf("supabase: decode profile: %w", err)
	}
	if len(rows) != 1 || rows[0].ID != userID {
		return Profile{}, fmt.Errorf("supabase: unexpected profile response")
	}

	return rows[0], nil
}

func (c *Client) request(ctx context.Context, method, path, token string, payload any, prefer string) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("supabase: encode request: %w", err)
		}
		body = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("supabase: build request: %w", err)
	}

	req.Header.Set("apikey", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if prefer != "" {
		req.Header.Set("Prefer", prefer)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("supabase: request failed: %w", err)
	}

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}

	defer resp.Body.Close()

	apiErr := &APIError{Status: resp.StatusCode}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if len(raw) > 0 {
		var parsed struct {
			Code             string `json:"code"`
			Message          string `json:"message"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		if json.Unmarshal(raw, &parsed) == nil {
			apiErr.Code = parsed.Code
			apiErr.Message = parsed.Message
			if apiErr.Message == "" {
				apiErr.Message = parsed.ErrorDescription
			}
			if apiErr.Message == "" {
				apiErr.Message = parsed.Error
			}
		}
	}

	return nil, apiErr
}

func decodeLimited(r io.Reader, dst any) error {
	return json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(dst)
}
