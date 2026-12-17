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
	ID               string  `json:"id"`
	Email            string  `json:"email"`
	EmailConfirmedAt *string `json:"email_confirmed_at"`
}

// EmailConfirmed reports whether Supabase Auth has confirmed the address.
// With confirmations disabled the field is set at signup, so this check only
// becomes strict once the project enables email confirmation.
func (u User) EmailConfirmed() bool {
	return u.EmailConfirmedAt != nil && strings.TrimSpace(*u.EmailConfirmedAt) != ""
}

type Post struct {
	ID             string  `json:"id"`
	AuthorID       string  `json:"author_id"`
	AuthorName     string  `json:"author_name"`
	AuthorAvatar   string  `json:"-"`
	AuthorVerified bool    `json:"author_verified"`
	Content        string  `json:"content"`
	ImagePath      *string `json:"image_path"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

// postFields lists the columns the API is allowed to read. Selecting `*`
// would silently expose columns added later.
const postFields = "id,author_id,author_name,content,image_path,created_at,updated_at"

type Profile struct {
	ID              string `json:"id"`
	DisplayName     string `json:"display_name"`
	Avatar          string `json:"avatar"`
	Bio             string `json:"bio"`
	SpotifyTrackURL string `json:"spotify_track_url"`
	Verified        bool   `json:"verified"`
	CreatedAt       string `json:"created_at"`
}

// PublicProfile is the minimum another user may see. It never contains the
// email or any private profile data.
type PublicProfile struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar"`
}

const profileFields = "id,display_name,avatar,bio,spotify_track_url,created_at"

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

// GetProfile calls a security-definer RPC that returns only public profile
// fields. Direct SELECT on public.profiles is limited to the owner's row, so a
// publishable key cannot enumerate every user.
func (c *Client) GetProfile(ctx context.Context, userID string) (Profile, error) {
	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/get_public_profile", "", map[string]string{
		"p_id": userID,
	}, "")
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

// GetPublicProfiles resolves avatars and display names for a bounded list of
// authors in one RPC call.
func (c *Client) GetPublicProfiles(ctx context.Context, userIDs []string) (map[string]PublicProfile, error) {
	out := make(map[string]PublicProfile)
	if len(userIDs) == 0 {
		return out, nil
	}
	if len(userIDs) > 100 {
		userIDs = userIDs[:100]
	}

	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/get_public_profiles", "", map[string]any{
		"p_ids": userIDs,
	}, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var profiles []PublicProfile
	if err := decodeLimited(resp.Body, &profiles); err != nil {
		return nil, fmt.Errorf("supabase: decode public profiles: %w", err)
	}
	for _, profile := range profiles {
		out[profile.ID] = profile
	}

	return out, nil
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

// ListPosts returns one page ordered newest first. The API asks for limit+1
// rows to detect whether another page exists.
func (c *Client) ListPosts(ctx context.Context, authorID string, limit, offset int) ([]Post, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 101 {
		limit = 101
	}
	if offset < 0 {
		offset = 0
	}

	query := url.Values{}
	query.Set("select", postFields)
	query.Set("order", "created_at.desc")
	query.Set("limit", fmt.Sprintf("%d", limit))
	query.Set("offset", fmt.Sprintf("%d", offset))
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

	query := url.Values{}
	query.Set("select", postFields)

	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/posts?"+query.Encode(), token, payload, "return=representation")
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
	query.Set("select", postFields)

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

// DeletePost removes the caller's post and returns its stored image path, if
// any, so the API can clean up the Storage object.
func (c *Client) DeletePost(ctx context.Context, token, id, userID string) (string, error) {
	query := url.Values{}
	query.Set("id", "eq."+id)
	query.Set("author_id", "eq."+userID)
	query.Set("select", "id,image_path")

	resp, err := c.request(ctx, http.MethodDelete, "/rest/v1/posts?"+query.Encode(), token, nil, "return=representation")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var rows []struct {
		ID        string  `json:"id"`
		ImagePath *string `json:"image_path"`
	}
	if err := decodeLimited(resp.Body, &rows); err != nil {
		return "", fmt.Errorf("supabase: decode deleted post: %w", err)
	}
	if len(rows) == 0 {
		return "", ErrNotFound
	}
	if rows[0].ImagePath == nil {
		return "", nil
	}

	return *rows[0].ImagePath, nil
}

// GetPost reads a single post through the public read policy.
func (c *Client) GetPost(ctx context.Context, id string) (Post, error) {
	posts, err := c.postsByQuery(ctx, "", url.Values{
		"id":    {"eq." + id},
		"limit": {"1"},
	})
	if err != nil {
		return Post{}, err
	}
	if len(posts) == 0 {
		return Post{}, ErrNotFound
	}
	return posts[0], nil
}

// GetOwnedPost reads a post only when it belongs to the caller. The filter is
// defense in depth: RLS independently restricts the row to auth.uid().
func (c *Client) GetOwnedPost(ctx context.Context, token, id, userID string) (Post, error) {
	posts, err := c.postsByQuery(ctx, token, url.Values{
		"id":        {"eq." + id},
		"author_id": {"eq." + userID},
		"limit":     {"1"},
	})
	if err != nil {
		return Post{}, err
	}
	if len(posts) == 0 {
		return Post{}, ErrNotFound
	}
	return posts[0], nil
}

func (c *Client) postsByQuery(ctx context.Context, token string, query url.Values) ([]Post, error) {
	query.Set("select", postFields)

	resp, err := c.request(ctx, http.MethodGet, "/rest/v1/posts?"+query.Encode(), token, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var posts []Post
	if err := decodeLimited(resp.Body, &posts); err != nil {
		return nil, fmt.Errorf("supabase: decode post: %w", err)
	}
	return posts, nil
}

// AttachPostImage calls the security-definer RPC. The function validates the
// path, sets the GUC that the post trigger requires and updates only the
// caller's own post.
func (c *Client) AttachPostImage(ctx context.Context, token, id, imagePath string) (Post, error) {
	return c.setPostImage(ctx, token, "attach_post_image", map[string]string{
		"p_post_id":    id,
		"p_image_path": imagePath,
	})
}

// ClearPostImage removes the image reference from the caller's post.
func (c *Client) ClearPostImage(ctx context.Context, token, id string) (Post, error) {
	return c.setPostImage(ctx, token, "clear_post_image", map[string]string{
		"p_post_id": id,
	})
}

func (c *Client) setPostImage(ctx context.Context, token, function string, payload map[string]string) (Post, error) {
	resp, err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/"+function, token, payload, "")
	if err != nil {
		return Post{}, err
	}
	defer resp.Body.Close()

	var post Post
	if err := decodeLimited(resp.Body, &post); err != nil {
		return Post{}, fmt.Errorf("supabase: decode post image response: %w", err)
	}
	if post.ID == "" {
		return Post{}, ErrNotFound
	}

	return post, nil
}

const postImageBucket = "post-images"

// UploadPostImage writes an already validated image with the caller's token.
// Storage RLS only accepts objects under the caller's own folder.
func (c *Client) UploadPostImage(ctx context.Context, token, path string, data []byte, contentType string) error {
	if token == "" || path == "" || len(data) == 0 || contentType == "" {
		return errors.New("supabase: invalid image upload")
	}

	headers := map[string]string{
		"Content-Type": contentType,
		"x-upsert":     "false",
	}
	resp, err := c.do(
		ctx,
		http.MethodPost,
		"/storage/v1/object/"+postImageBucket+"/"+path,
		token,
		bytes.NewReader(data),
		headers,
		"application/json",
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return nil
	}

	return statusError(resp)
}

// OpenPostImage downloads a private Storage object with the publishable key.
// The bucket is not public; the Go API proxies the bytes so it can validate
// them again and set strict response headers.
func (c *Client) OpenPostImage(ctx context.Context, path string) (*http.Response, error) {
	resp, err := c.do(
		ctx,
		http.MethodGet,
		"/storage/v1/object/authenticated/"+postImageBucket+"/"+path,
		"",
		nil,
		nil,
		"application/octet-stream",
	)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}

	defer resp.Body.Close()
	return nil, statusError(resp)
}

// DeletePostImage removes an object. The caller's token lets Storage RLS
// reject deletes outside the caller's folder.
func (c *Client) DeletePostImage(ctx context.Context, token, path string) error {
	resp, err := c.request(
		ctx,
		http.MethodDelete,
		"/storage/v1/object/"+postImageBucket,
		token,
		map[string][]string{"prefixes": {path}},
		"",
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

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

func (c *Client) UpsertProfileDetails(ctx context.Context, token, userID, displayName, bio, spotifyTrackURL string) (Profile, error) {
	query := url.Values{}
	query.Set("on_conflict", "id")
	query.Set("select", profileFields)

	payload := map[string]any{
		"id":                userID,
		"display_name":      displayName,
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

	headers := map[string]string{}
	if payload != nil {
		headers["Content-Type"] = "application/json"
	}
	if prefer != "" {
		headers["Prefer"] = prefer
	}

	resp, err := c.do(ctx, method, path, token, body, headers, "application/json")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}

	defer resp.Body.Close()
	return nil, statusError(resp)
}

// do builds and sends a request to Supabase. It deliberately does not treat
// non-2xx responses as transport errors, because Storage downloads stream
// binary bodies and each caller decides how to map a status.
func (c *Client) do(
	ctx context.Context,
	method, path, token string,
	body io.Reader,
	headers map[string]string,
	accept string,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("supabase: build request: %w", err)
	}

	req.Header.Set("apikey", c.apiKey)
	req.Header.Set("Accept", accept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("supabase: request failed: %w", err)
	}

	return resp, nil
}

// statusError converts a non-2xx response body into an APIError. The body is
// already closed by the caller.
func statusError(resp *http.Response) error {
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

	return apiErr
}

func decodeLimited(r io.Reader, dst any) error {
	return json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(dst)
}
