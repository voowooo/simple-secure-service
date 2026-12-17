package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"simple-secure-service/server/internal/config"
	"simple-secure-service/server/internal/supabase"
)

const (
	testUserID         = "11111111-1111-4111-8111-111111111111"
	testEmail          = "alice@example.com"
	testToken          = "valid-user-token"
	testAPIKey         = "publishable-key"
	testPostID         = "22222222-2222-4222-8222-222222222222"
	testVerificationID = "44444444-4444-4444-8444-444444444444"
	testSpotifyURL     = "https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?si=849329e6551f4c54"
)

type upstreamRequest struct {
	Method        string
	Path          string
	Query         string
	Authorization string
	APIKey        string
	Body          string
}

type fakeUpstream struct {
	t     *testing.T
	mu    sync.Mutex
	calls []upstreamRequest

	userID         string
	email          string
	emailConfirmed bool
	token          string
	posts          []supabase.Post
	postImagePath  *string
	objects        map[string][]byte

	isAdmin              bool
	verified             map[string]bool
	verificationRequests []supabase.VerificationRequest
}

func (f *fakeUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	f.mu.Lock()
	f.calls = append(f.calls, upstreamRequest{
		Method:        r.Method,
		Path:          r.URL.Path,
		Query:         r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"),
		APIKey:        r.Header.Get("apikey"),
		Body:          string(body),
	})
	f.mu.Unlock()

	f.mu.Lock()
	isAdmin := f.isAdmin
	verified := make(map[string]bool, len(f.verified))
	for id, value := range f.verified {
		verified[id] = value
	}
	requests := append([]supabase.VerificationRequest(nil), f.verificationRequests...)
	emailConfirmed := f.emailConfirmed
	var imagePath *string
	if f.postImagePath != nil {
		value := *f.postImagePath
		imagePath = &value
	}
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.URL.Path == "/auth/v1/user":
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"invalid token"}`))
			return
		}
		confirmedAt := any(nil)
		if emailConfirmed {
			confirmedAt = "2026-01-01T00:00:00Z"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                 f.userID,
			"email":              f.email,
			"email_confirmed_at": confirmedAt,
		})

	case r.URL.Path == "/rest/v1/posts" && r.Method == http.MethodGet:
		authorFilter := strings.TrimPrefix(r.URL.Query().Get("author_id"), "eq.")
		out := make([]supabase.Post, 0, len(f.posts))
		for _, post := range f.posts {
			if authorFilter != "" && post.AuthorID != authorFilter {
				continue
			}
			if post.ID == testPostID {
				post.ImagePath = imagePath
			}
			out = append(out, post)
		}
		_ = json.NewEncoder(w).Encode(out)

	case r.URL.Path == "/rest/v1/posts" && r.Method == http.MethodPost:
		var payload map[string]string
		_ = json.Unmarshal(body, &payload)
		post := supabase.Post{
			ID:         testPostID,
			AuthorID:   f.userID,
			AuthorName: "alice",
			Content:    payload["content"],
			CreatedAt:  "2026-12-12T10:00:00Z",
			UpdatedAt:  "2026-12-12T10:00:00Z",
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode([]supabase.Post{post})

	case r.URL.Path == "/rest/v1/posts" && r.Method == http.MethodPatch:
		var payload map[string]string
		_ = json.Unmarshal(body, &payload)
		post := supabase.Post{
			ID:         strings.TrimPrefix(r.URL.Query().Get("id"), "eq."),
			AuthorID:   f.userID,
			AuthorName: "alice",
			Content:    payload["content"],
			CreatedAt:  "2026-12-12T10:00:00Z",
			UpdatedAt:  "2026-12-12T11:00:00Z",
		}
		_ = json.NewEncoder(w).Encode([]supabase.Post{post})

	case r.URL.Path == "/rest/v1/posts" && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(r.URL.Query().Get("id"), "eq.")
		_ = json.NewEncoder(w).Encode([]map[string]string{{"id": id}})

	case r.URL.Path == "/rest/v1/profiles" && r.Method == http.MethodGet:
		id := strings.TrimPrefix(r.URL.Query().Get("id"), "eq.")
		if id != f.userID {
			_ = json.NewEncoder(w).Encode([]supabase.Profile{})
			return
		}
		_ = json.NewEncoder(w).Encode([]supabase.Profile{{
			ID:              f.userID,
			Avatar:          "😎",
			Bio:             "Люблю музыку",
			SpotifyTrackURL: testSpotifyURL,
			CreatedAt:       "2026-12-01T10:00:00Z",
		}})

	case r.URL.Path == "/rest/v1/profiles" && r.Method == http.MethodPost:
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)

		id, _ := payload["id"].(string)
		avatar, _ := payload["avatar"].(string)
		bio, _ := payload["bio"].(string)
		displayName, _ := payload["display_name"].(string)
		spotifyTrackURL, _ := payload["spotify_track_url"].(string)
		if avatar == "" {
			avatar = "🙂"
		}

		var link any
		if spotifyTrackURL != "" {
			link = spotifyTrackURL
		}

		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"id":                id,
			"display_name":      displayName,
			"avatar":            avatar,
			"bio":               bio,
			"spotify_track_url": link,
			"created_at":        "2026-12-01T10:00:00Z",
		}})

	case r.URL.Path == "/rest/v1/rpc/get_public_profile":
		var payload struct {
			ID string `json:"p_id"`
		}
		_ = json.Unmarshal(body, &payload)
		if payload.ID != f.userID {
			_ = json.NewEncoder(w).Encode([]supabase.Profile{})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"id":                f.userID,
			"display_name":      "alice",
			"avatar":            "😎",
			"bio":               "Люблю музыку",
			"spotify_track_url": testSpotifyURL,
			"created_at":        "2026-12-01T10:00:00Z",
			"verified":          verified[f.userID],
		}})

	case r.URL.Path == "/rest/v1/rpc/get_public_profiles":
		var payload struct {
			IDs []string `json:"p_ids"`
		}
		_ = json.Unmarshal(body, &payload)
		out := []map[string]any{}
		for _, id := range payload.IDs {
			if id != f.userID {
				continue
			}
			out = append(out, map[string]any{
				"id":           f.userID,
				"display_name": "alice",
				"avatar":       "😎",
			})
		}
		_ = json.NewEncoder(w).Encode(out)

	case r.URL.Path == "/rest/v1/rpc/attach_post_image":
		var payload struct {
			PostID string `json:"p_post_id"`
			Path   string `json:"p_image_path"`
		}
		_ = json.Unmarshal(body, &payload)
		f.mu.Lock()
		f.postImagePath = &payload.Path
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(supabase.Post{
			ID:         payload.PostID,
			AuthorID:   f.userID,
			AuthorName: "alice",
			Content:    "hello",
			ImagePath:  &payload.Path,
			CreatedAt:  "2026-12-12T10:00:00Z",
			UpdatedAt:  "2026-12-12T10:00:00Z",
		})

	case r.URL.Path == "/rest/v1/rpc/clear_post_image":
		var payload struct {
			PostID string `json:"p_post_id"`
		}
		_ = json.Unmarshal(body, &payload)
		f.mu.Lock()
		f.postImagePath = nil
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(supabase.Post{
			ID:         payload.PostID,
			AuthorID:   f.userID,
			AuthorName: "alice",
			Content:    "hello",
			CreatedAt:  "2026-12-12T10:00:00Z",
			UpdatedAt:  "2026-12-12T10:00:00Z",
		})

	case strings.HasPrefix(r.URL.Path, "/storage/v1/object/post-images/") && r.Method == http.MethodPost:
		path := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/post-images/")
		f.mu.Lock()
		f.objects[path] = append([]byte(nil), body...)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]string{"Key": path})

	case strings.HasPrefix(r.URL.Path, "/storage/v1/object/authenticated/post-images/") && r.Method == http.MethodGet:
		path := strings.TrimPrefix(r.URL.Path, "/storage/v1/object/authenticated/post-images/")
		f.mu.Lock()
		data, ok := f.objects[path]
		f.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
			return
		}
		_, _ = w.Write(data)

	case r.URL.Path == "/storage/v1/object/post-images" && r.Method == http.MethodDelete:
		var payload struct {
			Prefixes []string `json:"prefixes"`
		}
		_ = json.Unmarshal(body, &payload)
		f.mu.Lock()
		for _, path := range payload.Prefixes {
			delete(f.objects, path)
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode([]map[string]string{})

	case r.URL.Path == "/rest/v1/rpc/is_admin":
		_ = json.NewEncoder(w).Encode(isAdmin)

	case r.URL.Path == "/rest/v1/verified_users" && r.Method == http.MethodGet:
		filter := r.URL.Query().Get("user_id")
		ids := make([]string, 0, len(verified))
		switch {
		case strings.HasPrefix(filter, "eq."):
			id := strings.TrimPrefix(filter, "eq.")
			if verified[id] {
				ids = append(ids, id)
			}
		case strings.HasPrefix(filter, "in.(") && strings.HasSuffix(filter, ")"):
			for _, id := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(filter, "in.("), ")"), ",") {
				if verified[id] {
					ids = append(ids, id)
				}
			}
		default:
			for id, value := range verified {
				if value {
					ids = append(ids, id)
				}
			}
		}

		rows := make([]map[string]string, 0, len(ids))
		for _, id := range ids {
			rows = append(rows, map[string]string{"user_id": id})
		}
		_ = json.NewEncoder(w).Encode(rows)

	case r.URL.Path == "/rest/v1/verification_requests" && r.Method == http.MethodGet:
		statusFilter := strings.TrimPrefix(r.URL.Query().Get("status"), "eq.")
		userFilter := strings.TrimPrefix(r.URL.Query().Get("user_id"), "eq.")
		out := make([]supabase.VerificationRequest, 0, len(requests))
		for _, request := range requests {
			if statusFilter != "" && request.Status != statusFilter {
				continue
			}
			if userFilter != "" && request.UserID != userFilter {
				continue
			}
			out = append(out, request)
		}
		_ = json.NewEncoder(w).Encode(out)

	case r.URL.Path == "/rest/v1/verification_requests" && r.Method == http.MethodPost:
		var payload map[string]string
		_ = json.Unmarshal(body, &payload)
		status := payload["status"]
		if status == "" {
			status = "pending"
		}
		request := supabase.VerificationRequest{
			ID:        testVerificationID,
			UserID:    f.userID,
			Status:    status,
			CreatedAt: "2026-12-13T10:00:00Z",
			UpdatedAt: "2026-12-13T10:00:00Z",
		}
		f.mu.Lock()
		f.verificationRequests = append(f.verificationRequests, request)
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode([]supabase.VerificationRequest{request})

	case r.URL.Path == "/rest/v1/verification_requests" && r.Method == http.MethodDelete:
		_ = json.NewEncoder(w).Encode([]map[string]string{{"id": testVerificationID}})

	case r.URL.Path == "/rest/v1/rpc/decide_verification_request":
		var payload struct {
			RequestID string `json:"request_id"`
			Approve   bool   `json:"approve"`
		}
		_ = json.Unmarshal(body, &payload)

		status := "rejected"
		if payload.Approve {
			status = "approved"
		}
		_ = json.NewEncoder(w).Encode(supabase.VerificationRequest{
			ID:        payload.RequestID,
			UserID:    f.userID,
			Status:    status,
			CreatedAt: "2026-12-13T10:00:00Z",
			UpdatedAt: "2026-12-13T11:00:00Z",
			DecidedAt: "2026-12-13T11:00:00Z",
			DecidedBy: f.userID,
		})

	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}
}

func (f *fakeUpstream) snapshot() []upstreamRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]upstreamRequest, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeUpstream) count(method, path string) int {
	total := 0
	for _, call := range f.snapshot() {
		if call.Method == method && call.Path == path {
			total++
		}
	}
	return total
}

func (f *fakeUpstream) lastCall(method, path string) (upstreamRequest, bool) {
	calls := f.snapshot()
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Method == method && calls[i].Path == path {
			return calls[i], true
		}
	}
	return upstreamRequest{}, false
}

func (f *fakeUpstream) setAdmin(value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isAdmin = value
}

func (f *fakeUpstream) setVerified(userID string, value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verified[userID] = value
}

func (f *fakeUpstream) setEmailConfirmed(value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.emailConfirmed = value
}

func (f *fakeUpstream) setVerificationRequests(requests []supabase.VerificationRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verificationRequests = requests
}

func newTestServer(t *testing.T) (*httptest.Server, *fakeUpstream) {
	t.Helper()

	fake := &fakeUpstream{
		t:              t,
		userID:         testUserID,
		email:          testEmail,
		emailConfirmed: true,
		token:          testToken,
		verified:       map[string]bool{},
		objects:        map[string][]byte{},
		posts: []supabase.Post{{
			ID:         testPostID,
			AuthorID:   testUserID,
			AuthorName: "alice",
			Content:    "hello",
			CreatedAt:  "2026-12-12T10:00:00Z",
			UpdatedAt:  "2026-12-12T10:00:00Z",
		}},
	}

	upstream := httptest.NewServer(fake)
	t.Cleanup(upstream.Close)

	cfg := config.Config{
		SupabaseURL:    upstream.URL,
		PublishableKey: testAPIKey,
		CORSOrigin:     "http://localhost:5173",
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(cfg, supabase.New(upstream.URL, testAPIKey), logger).Handler()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server, fake
}

func doRequest(t *testing.T, server *httptest.Server, method, path, token string, body any) *http.Response {
	t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, server.URL+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

func decodeMap(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload
}

func doMultipartRequest(t *testing.T, server *httptest.Server, path, token, field, filename string, data []byte) *http.Response {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, server.URL+path, &body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

func testPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 120, B: 200, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestHealthAndAvatarsArePublic(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/healthz", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["status"] != "ok" {
		t.Fatalf("health payload = %#v", payload)
	}

	resp = doRequest(t, server, http.MethodGet, "/api/avatars", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("avatars status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	list, ok := payload["avatars"].([]any)
	if !ok || len(list) == 0 {
		t.Fatalf("avatars payload = %#v", payload)
	}
	if payload["default"] != "🙂" {
		t.Fatalf("default avatar = %#v", payload["default"])
	}
	if got := fake.count(http.MethodGet, "/auth/v1/user"); got != 0 {
		t.Fatalf("public route called auth endpoint %d times", got)
	}
}

func TestProtectedRoutesRejectMissingToken(t *testing.T) {
	server, fake := newTestServer(t)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/me"},
		{http.MethodPost, "/api/posts"},
		{http.MethodPatch, "/api/posts/" + testPostID},
		{http.MethodDelete, "/api/posts/" + testPostID},
		{http.MethodPut, "/api/me/avatar"},
		{http.MethodPut, "/api/me/profile"},
		{http.MethodGet, "/api/me/verification"},
		{http.MethodPost, "/api/me/verification"},
		{http.MethodDelete, "/api/me/verification"},
		{http.MethodGet, "/api/admin/verification-requests"},
		{http.MethodPost, "/api/admin/verification-requests/" + testVerificationID + "/approve"},
		{http.MethodPost, "/api/admin/verification-requests/" + testVerificationID + "/reject"},
	}

	for _, route := range routes {
		resp := doRequest(t, server, route.method, route.path, "", map[string]string{"content": "x"})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d, want 401", route.method, route.path, resp.StatusCode)
		}
		if payload := decodeMap(t, resp); payload["error"] != "unauthorized" {
			t.Fatalf("%s %s payload = %#v", route.method, route.path, payload)
		}
	}

	if calls := fake.snapshot(); len(calls) != 0 {
		t.Fatalf("unauthenticated requests reached upstream: %#v", calls)
	}
}

func TestInvalidTokenIsRejected(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/me", "forged-token", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	calls := fake.snapshot()
	if len(calls) != 1 || calls[0].Path != "/auth/v1/user" {
		t.Fatalf("expected exactly one auth check, got %#v", calls)
	}
	if calls[0].Authorization != "Bearer forged-token" {
		t.Fatalf("auth header = %q", calls[0].Authorization)
	}
}

func TestMeReturnsVerifiedIdentity(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/me", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	if payload["id"] != testUserID || payload["email"] != testEmail {
		t.Fatalf("payload = %#v", payload)
	}
	if payload["is_admin"] != false || payload["verified"] != false {
		t.Fatalf("default flags = %#v", payload)
	}

	fake.setAdmin(true)
	fake.setVerified(testUserID, true)

	resp = doRequest(t, server, http.MethodGet, "/api/me", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload = decodeMap(t, resp)
	if payload["is_admin"] != true || payload["verified"] != true {
		t.Fatalf("flags = %#v", payload)
	}
}

func TestVerificationRequestUsesVerifiedIdentity(t *testing.T) {
	server, fake := newTestServer(t)

	// A client must not be able to choose whose request is created.
	resp := doRequest(t, server, http.MethodPost, "/api/me/verification", testToken, map[string]string{
		"user_id": "99999999-9999-4999-8999-999999999999",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("forged user_id status = %d, want 400", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "invalid_request" {
		t.Fatalf("forged payload = %#v", payload)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/verification_requests"); got != 0 {
		t.Fatalf("forged request reached the database %d times", got)
	}

	resp = doRequest(t, server, http.MethodPost, "/api/me/verification", testToken, struct{}{})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	request, ok := payload["request"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v", payload)
	}
	if request["user_id"] != testUserID || request["status"] != "pending" {
		t.Fatalf("request = %#v", request)
	}

	insert, ok := fake.lastCall(http.MethodPost, "/rest/v1/verification_requests")
	if !ok {
		t.Fatalf("request insert was not forwarded: %#v", fake.snapshot())
	}
	if insert.Authorization != "Bearer "+testToken {
		t.Fatalf("insert used %q, want the user token", insert.Authorization)
	}
	if strings.Contains(insert.Body, "user_id") || strings.Contains(insert.Body, `"status":"approved"`) {
		t.Fatalf("client-supplied identity or decision leaked to database: %s", insert.Body)
	}

	resp = doRequest(t, server, http.MethodGet, "/api/me/verification", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["request"] == nil {
		t.Fatalf("own request was not returned: %#v", payload)
	}

	resp = doRequest(t, server, http.MethodDelete, "/api/me/verification", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel status = %d, want 200", resp.StatusCode)
	}
}

func TestVerifiedUserCannotSubmitVerificationRequest(t *testing.T) {
	server, fake := newTestServer(t)
	fake.setVerified(testUserID, true)

	resp := doRequest(t, server, http.MethodPost, "/api/me/verification", testToken, struct{}{})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "already_verified" {
		t.Fatalf("payload = %#v", payload)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/verification_requests"); got != 0 {
		t.Fatalf("verified user reached the insert %d times", got)
	}
}

func TestAdminRoutesRejectNonAdmin(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/admin/verification-requests", testToken, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("list status = %d, want 403", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "forbidden" {
		t.Fatalf("list payload = %#v", payload)
	}

	for _, action := range []string{"approve", "reject"} {
		resp := doRequest(
			t,
			server,
			http.MethodPost,
			"/api/admin/verification-requests/"+testVerificationID+"/"+action,
			testToken,
			struct{}{},
		)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s status = %d, want 403", action, resp.StatusCode)
		}
	}

	if got := fake.count(http.MethodGet, "/rest/v1/verification_requests"); got != 0 {
		t.Fatalf("non-admin reached the request list %d times", got)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/rpc/decide_verification_request"); got != 0 {
		t.Fatalf("non-admin reached the decision function %d times", got)
	}
}

func TestAdminVerificationQueueAndDecision(t *testing.T) {
	server, fake := newTestServer(t)
	fake.setAdmin(true)
	fake.setVerificationRequests([]supabase.VerificationRequest{{
		ID:        testVerificationID,
		UserID:    "99999999-9999-4999-8999-999999999999",
		Status:    "pending",
		CreatedAt: "2026-12-13T10:00:00Z",
		UpdatedAt: "2026-12-13T10:00:00Z",
	}})

	resp := doRequest(t, server, http.MethodGet, "/api/admin/verification-requests", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	list, ok := payload["requests"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("list payload = %#v", payload)
	}

	listCall, ok := fake.lastCall(http.MethodGet, "/rest/v1/verification_requests")
	if !ok {
		t.Fatalf("admin list was not forwarded: %#v", fake.snapshot())
	}
	if listCall.Authorization != "Bearer "+testToken {
		t.Fatalf("admin list used %q, want the user token", listCall.Authorization)
	}
	if !strings.Contains(listCall.Query, "status=eq.pending") {
		t.Fatalf("admin list query = %s", listCall.Query)
	}

	for _, decision := range []struct {
		action string
		status string
		body   string
	}{
		{"approve", "approved", `"approve":true`},
		{"reject", "rejected", `"approve":false`},
	} {
		resp := doRequest(
			t,
			server,
			http.MethodPost,
			"/api/admin/verification-requests/"+testVerificationID+"/"+decision.action,
			testToken,
			struct{}{},
		)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", decision.action, resp.StatusCode)
		}
		payload := decodeMap(t, resp)
		request, ok := payload["request"].(map[string]any)
		if !ok {
			t.Fatalf("%s payload = %#v", decision.action, payload)
		}
		if request["status"] != decision.status || request["decided_by"] != testUserID {
			t.Fatalf("%s request = %#v", decision.action, request)
		}

		call, ok := fake.lastCall(http.MethodPost, "/rest/v1/rpc/decide_verification_request")
		if !ok {
			t.Fatalf("%s decision was not forwarded: %#v", decision.action, fake.snapshot())
		}
		if call.Authorization != "Bearer "+testToken {
			t.Fatalf("%s used %q, want the user token", decision.action, call.Authorization)
		}
		if !strings.Contains(call.Body, `"request_id":"`+testVerificationID+`"`) ||
			!strings.Contains(call.Body, decision.body) {
			t.Fatalf("%s body = %s", decision.action, call.Body)
		}
	}

	before := fake.count(http.MethodPost, "/rest/v1/rpc/decide_verification_request")
	resp = doRequest(
		t,
		server,
		http.MethodPost,
		"/api/admin/verification-requests/not-a-uuid/approve",
		testToken,
		struct{}{},
	)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("malformed id status = %d, want 404", resp.StatusCode)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/rpc/decide_verification_request"); got != before {
		t.Fatalf("malformed id reached the decision function")
	}
}

func TestPostsAndProfileExposeVerifiedBadge(t *testing.T) {
	server, fake := newTestServer(t)
	fake.setVerified(testUserID, true)

	resp := doRequest(t, server, http.MethodGet, "/api/posts", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("posts status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	posts, ok := payload["posts"].([]any)
	if !ok || len(posts) != 1 {
		t.Fatalf("posts payload = %#v", payload)
	}
	post, ok := posts[0].(map[string]any)
	if !ok || post["author_verified"] != true {
		t.Fatalf("post = %#v", posts[0])
	}

	resp = doRequest(t, server, http.MethodGet, "/api/profiles/"+testUserID, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("profile status = %d, want 200", resp.StatusCode)
	}
	payload = decodeMap(t, resp)
	profile, ok := payload["profile"].(map[string]any)
	if !ok || profile["verified"] != true {
		t.Fatalf("profile = %#v", payload)
	}
}

func TestCreatePostUsesVerifiedIdentity(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{
		"content": "  hello  ",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}

	payload := decodeMap(t, resp)
	post, ok := payload["post"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v", payload)
	}
	if post["author_id"] != testUserID {
		t.Fatalf("author_id = %#v, want %q", post["author_id"], testUserID)
	}
	if post["content"] != "hello" {
		t.Fatalf("content = %#v, want trimmed value", post["content"])
	}

	calls := fake.snapshot()
	if len(calls) < 2 {
		t.Fatalf("expected auth and insert calls, got %#v", calls)
	}
	insert, ok := fake.lastCall(http.MethodPost, "/rest/v1/posts")
	if !ok {
		t.Fatalf("post insert was not forwarded: %#v", calls)
	}
	if insert.Path != "/rest/v1/posts" || insert.Method != http.MethodPost {
		t.Fatalf("unexpected last call %#v", insert)
	}
	if insert.Authorization != "Bearer "+testToken {
		t.Fatalf("database call used %q, want the user token", insert.Authorization)
	}
	if insert.APIKey != testAPIKey {
		t.Fatalf("apikey = %q", insert.APIKey)
	}
	if strings.Contains(insert.Body, "author_id") || strings.Contains(insert.Body, "author_name") {
		t.Fatalf("client-supplied identity leaked to database: %s", insert.Body)
	}
}

func TestCreatePostRejectsInjectedAuthorFields(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{
		"content":   "hello",
		"author_id": "99999999-9999-4999-8999-999999999999",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "invalid_request" {
		t.Fatalf("payload = %#v", payload)
	}

	if got := fake.count(http.MethodPost, "/rest/v1/posts"); got != 0 {
		t.Fatalf("rejected request still reached the database %d times", got)
	}
}

func TestOwnershipFiltersOnUpdateAndDelete(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPatch, "/api/posts/"+testPostID, testToken, map[string]string{
		"content": "updated",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d, want 200", resp.StatusCode)
	}
	update, ok := fake.lastCall(http.MethodPatch, "/rest/v1/posts")
	if !ok {
		t.Fatalf("post update was not forwarded: %#v", fake.snapshot())
	}
	if update.Method != http.MethodPatch || update.Path != "/rest/v1/posts" {
		t.Fatalf("unexpected update call %#v", update)
	}
	if !strings.Contains(update.Query, "author_id=eq."+testUserID) {
		t.Fatalf("update query is missing the owner filter: %s", update.Query)
	}
	if !strings.Contains(update.Query, "id=eq."+testPostID) {
		t.Fatalf("update query is missing the id filter: %s", update.Query)
	}

	resp = doRequest(t, server, http.MethodDelete, "/api/posts/"+testPostID, testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", resp.StatusCode)
	}
	del, ok := fake.lastCall(http.MethodDelete, "/rest/v1/posts")
	if !ok {
		t.Fatalf("post delete was not forwarded: %#v", fake.snapshot())
	}
	if del.Method != http.MethodDelete || del.Path != "/rest/v1/posts" {
		t.Fatalf("unexpected delete call %#v", del)
	}
	if !strings.Contains(del.Query, "author_id=eq."+testUserID) {
		t.Fatalf("delete query is missing the owner filter: %s", del.Query)
	}
	if !strings.Contains(del.Query, "id=eq."+testPostID) {
		t.Fatalf("delete query is missing the id filter: %s", del.Query)
	}
}

func TestMalformedIdentifiersNeverReachDatabase(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPatch, "/api/posts/not-a-uuid", testToken, map[string]string{
		"content": "updated",
	})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("patch status = %d, want 404", resp.StatusCode)
	}

	resp = doRequest(t, server, http.MethodDelete, "/api/posts/not-a-uuid", testToken, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete status = %d, want 404", resp.StatusCode)
	}

	resp = doRequest(t, server, http.MethodGet, "/api/posts?author_id=not-a-uuid", "", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("list status = %d, want 400", resp.StatusCode)
	}

	if got := fake.count(http.MethodPatch, "/rest/v1/posts") + fake.count(http.MethodDelete, "/rest/v1/posts"); got != 0 {
		t.Fatalf("malformed identifiers reached the database %d times", got)
	}
}

func TestAvatarWhitelist(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPut, "/api/me/avatar", testToken, map[string]string{
		"avatar": "🚀",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed avatar status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["avatar"] != "🚀" {
		t.Fatalf("payload = %#v", payload)
	}

	calls := fake.snapshot()
	save := calls[len(calls)-1]
	if save.Path != "/rest/v1/profiles" || save.Method != http.MethodPost {
		t.Fatalf("unexpected profile call %#v", save)
	}
	if !strings.Contains(save.Body, `"id":"`+testUserID+`"`) {
		t.Fatalf("profile call does not use the verified user id: %s", save.Body)
	}
	if !strings.Contains(save.Body, `"avatar":"🚀"`) {
		t.Fatalf("profile call does not contain the avatar: %s", save.Body)
	}
	if strings.Contains(save.Body, `"bio"`) || strings.Contains(save.Body, `"spotify_track_url"`) {
		t.Fatalf("avatar call must not overwrite profile details: %s", save.Body)
	}
	if save.Authorization != "Bearer "+testToken {
		t.Fatalf("profile call used %q, want the user token", save.Authorization)
	}

	before := fake.count(http.MethodPost, "/rest/v1/profiles")
	rejected := []map[string]string{
		{"avatar": "💀"},
		{"avatar": ""},
		{"avatar": "🙂🙂"},
		{"avatar": "not an emoji"},
	}
	for _, body := range rejected {
		resp := doRequest(t, server, http.MethodPut, "/api/me/avatar", testToken, body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("avatar %q status = %d, want 400", body["avatar"], resp.StatusCode)
		}
		payload := decodeMap(t, resp)
		if payload["error"] != "invalid_request" || len(payload) != 1 {
			t.Fatalf("rejection must not explain why, got %#v", payload)
		}
	}

	if got := fake.count(http.MethodPost, "/rest/v1/profiles"); got != before {
		t.Fatalf("rejected avatars reached the database: %d new calls", got-before)
	}

	resp = doRequest(t, server, http.MethodPut, "/api/me/avatar", testToken, map[string]string{
		"avatar": "🚀",
		"role":   "admin",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("extra field status = %d, want 400", resp.StatusCode)
	}
}

func TestAvatarAcceptsJSONSurrogatePair(t *testing.T) {
	server, fake := newTestServer(t)

	// Firefox "Copy as cURL" escapes the emoji as a JSON surrogate pair.
	// The backslashes must stay literal; zsh $'...' would turn them into
	// invalid CESU-8 bytes instead of a single code point.
	raw := `{"avatar":"\ud83d\ude0e"}`
	req, err := http.NewRequest(http.MethodPut, server.URL+"/api/me/avatar", strings.NewReader(raw))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["avatar"] != "😎" {
		t.Fatalf("payload = %#v", payload)
	}

	calls := fake.snapshot()
	save := calls[len(calls)-1]
	if !strings.Contains(save.Body, `"avatar":"😎"`) {
		t.Fatalf("decoded avatar was not forwarded correctly: %s", save.Body)
	}
}

func TestPublicProfile(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/profiles/"+testUserID, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	saved, ok := payload["profile"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v", payload)
	}
	if saved["bio"] != "Люблю музыку" || saved["spotify_track_url"] != testSpotifyURL {
		t.Fatalf("profile = %#v", saved)
	}

	calls := fake.snapshot()
	list := calls[len(calls)-1]
	if list.Authorization != "Bearer "+testAPIKey {
		t.Fatalf("public profile read used %q, want the publishable key", list.Authorization)
	}
	if list.Path != "/rest/v1/rpc/get_public_profile" {
		t.Fatalf("profile path = %s, want the public RPC", list.Path)
	}
	if !strings.Contains(list.Body, `"p_id":"`+testUserID+`"`) {
		t.Fatalf("profile body = %s", list.Body)
	}

	// An unknown profile is an honest 404 instead of a synthetic success that
	// hides whether the row exists.
	otherID := "33333333-3333-4333-8333-333333333333"
	resp = doRequest(t, server, http.MethodGet, "/api/profiles/"+otherID, "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing profile status = %d, want 404", resp.StatusCode)
	}

	before := fake.count(http.MethodPost, "/rest/v1/rpc/get_public_profile")
	resp = doRequest(t, server, http.MethodGet, "/api/profiles/not-a-uuid", "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("malformed profile status = %d, want 404", resp.StatusCode)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/rpc/get_public_profile"); got != before {
		t.Fatalf("malformed profile id reached the database")
	}
}

func TestUpdateProfileValidatesBioAndSpotifyURL(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
		"display_name":      "  Алиса  ",
		"bio":               "  Люблю музыку  ",
		"spotify_track_url": testSpotifyURL,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	saved, ok := payload["profile"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v", payload)
	}
	if saved["display_name"] != "Алиса" {
		t.Fatalf("display_name = %#v, want trimmed value", saved["display_name"])
	}
	if saved["bio"] != "Люблю музыку" {
		t.Fatalf("bio = %#v, want trimmed value", saved["bio"])
	}
	if saved["spotify_track_url"] != testSpotifyURL {
		t.Fatalf("spotify link = %#v", saved["spotify_track_url"])
	}

	calls := fake.snapshot()
	upsert := calls[len(calls)-1]
	if upsert.Path != "/rest/v1/profiles" || upsert.Method != http.MethodPost {
		t.Fatalf("unexpected profile call %#v", upsert)
	}
	if !strings.Contains(upsert.Query, "on_conflict=id") {
		t.Fatalf("upsert query = %s", upsert.Query)
	}
	if upsert.Authorization != "Bearer "+testToken {
		t.Fatalf("profile call used %q, want the user token", upsert.Authorization)
	}
	if !strings.Contains(upsert.Body, `"id":"`+testUserID+`"`) {
		t.Fatalf("profile call does not use the verified user id: %s", upsert.Body)
	}
	if !strings.Contains(upsert.Body, `"spotify_track_url":"`+testSpotifyURL+`"`) {
		t.Fatalf("profile call does not contain the link: %s", upsert.Body)
	}
	if !strings.Contains(upsert.Body, `"display_name":"Алиса"`) {
		t.Fatalf("profile call does not contain the display name: %s", upsert.Body)
	}
	if strings.Contains(upsert.Body, `"avatar"`) {
		t.Fatalf("profile details call must not overwrite the avatar: %s", upsert.Body)
	}

	before := fake.count(http.MethodPost, "/rest/v1/profiles")

	resp = doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
		"display_name": strings.Repeat("я", 41),
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("long display name status = %d, want 400", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "invalid_display_name" {
		t.Fatalf("long display name payload = %#v", payload)
	}

	invalidBio := strings.Repeat("я", 101)
	resp = doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
		"bio": invalidBio,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("long bio status = %d, want 400", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "invalid_bio" {
		t.Fatalf("long bio payload = %#v", payload)
	}

	invalidLinks := []string{
		"http://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com/album/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com/track/short",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F/extra",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?si=abc&si=def",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?utm_source=copy-link",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F#fragment",
		"https://example.com/track/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com.evil.example/track/14rFTLv2L9tZ0CdOIiMX6F",
	}
	for _, link := range invalidLinks {
		resp := doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
			"spotify_track_url": link,
		})
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("link %q status = %d, want 400", link, resp.StatusCode)
		}
		if payload := decodeMap(t, resp); payload["error"] != "invalid_spotify_url" {
			t.Fatalf("link %q payload = %#v", link, payload)
		}
	}

	if got := fake.count(http.MethodPost, "/rest/v1/profiles"); got != before {
		t.Fatalf("invalid profile data reached the database: %d new calls", got-before)
	}

	// Empty values clear both fields and are valid.
	resp = doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
		"bio":               "",
		"spotify_track_url": "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("empty profile status = %d, want 200", resp.StatusCode)
	}

	resp = doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
		"bio":               "ok",
		"spotify_track_url": testSpotifyURL,
		"role":              "admin",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("extra field status = %d, want 400", resp.StatusCode)
	}
}

func TestPublicPostList(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/posts", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	posts, ok := payload["posts"].([]any)
	if !ok || len(posts) != 1 {
		t.Fatalf("payload = %#v", payload)
	}

	list, ok := fake.lastCall(http.MethodGet, "/rest/v1/posts")
	if !ok {
		t.Fatalf("post list was not forwarded: %#v", fake.snapshot())
	}
	if list.Authorization != "Bearer "+testAPIKey {
		t.Fatalf("public read used %q, want the publishable key", list.Authorization)
	}
	if !strings.Contains(list.Query, "limit=31") || !strings.Contains(list.Query, "offset=0") || !strings.Contains(list.Query, "order=created_at.desc") {
		t.Fatalf("list query = %s", list.Query)
	}

	resp = doRequest(t, server, http.MethodGet, "/api/posts?author_id="+testUserID, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("filtered status = %d, want 200", resp.StatusCode)
	}
	list, ok = fake.lastCall(http.MethodGet, "/rest/v1/posts")
	if !ok {
		t.Fatalf("filtered post list was not forwarded: %#v", fake.snapshot())
	}
	if !strings.Contains(list.Query, "author_id=eq."+testUserID) {
		t.Fatalf("filtered query = %s", list.Query)
	}
}

func TestPostContentValidation(t *testing.T) {
	server, fake := newTestServer(t)

	for _, content := range []string{"", "   ", strings.Repeat("я", maxPostLength+1)} {
		resp := doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{
			"content": content,
		})
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("content length %d status = %d, want 400", len(content), resp.StatusCode)
		}
	}

	if got := fake.count(http.MethodPost, "/rest/v1/posts"); got != 0 {
		t.Fatalf("invalid content reached the database %d times", got)
	}
}

func TestCORSPreflight(t *testing.T) {
	server, _ := newTestServer(t)

	req, err := http.NewRequest(http.MethodOptions, server.URL+"/api/posts", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
		t.Fatalf("allow headers = %q", got)
	}
}

func TestSecurityHeadersAreSet(t *testing.T) {
	server, _ := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/posts", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Cache-Control":                "no-store",
		"Cross-Origin-Resource-Policy": "cross-origin",
	}
	for name, value := range want {
		if got := resp.Header.Get(name); got != value {
			t.Fatalf("%s = %q, want %q", name, got, value)
		}
	}
	if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("CSP = %q", got)
	}
	if got := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=") {
		t.Fatalf("HSTS = %q", got)
	}
}

func TestJSONContentTypeIsRequired(t *testing.T) {
	server, fake := newTestServer(t)

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/posts", strings.NewReader(`{"content":"hello"}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "unsupported_media_type" {
		t.Fatalf("payload = %#v", payload)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/posts"); got != 0 {
		t.Fatalf("request without a JSON content type reached the database")
	}
}

func TestUnconfirmedEmailCannotWrite(t *testing.T) {
	server, fake := newTestServer(t)
	fake.setEmailConfirmed(false)

	resp := doRequest(t, server, http.MethodGet, "/api/me", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read status = %d, want 200", resp.StatusCode)
	}

	resp = doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{"content": "hello"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write status = %d, want 403", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "email_not_confirmed" {
		t.Fatalf("payload = %#v", payload)
	}
	if got := fake.count(http.MethodPost, "/rest/v1/posts"); got != 0 {
		t.Fatalf("unconfirmed account reached the database")
	}
}

func TestPostPagination(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/posts?limit=10&offset=20", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	list, ok := fake.lastCall(http.MethodGet, "/rest/v1/posts")
	if !ok {
		t.Fatalf("post list was not forwarded")
	}
	if !strings.Contains(list.Query, "limit=11") || !strings.Contains(list.Query, "offset=20") {
		t.Fatalf("list query = %s", list.Query)
	}

	for _, query := range []string{"limit=0", "limit=51", "limit=abc", "offset=-1", "offset=abc"} {
		resp := doRequest(t, server, http.MethodGet, "/api/posts?"+query, "", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", query, resp.StatusCode)
		}
	}
}

func TestPostImageLifecycle(t *testing.T) {
	server, fake := newTestServer(t)

	pngData := testPNG(t)
	resp := doMultipartRequest(t, server, "/api/posts/"+testPostID+"/image", testToken, "image", "photo.png", pngData)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d, want 200", resp.StatusCode)
	}

	payload := decodeMap(t, resp)
	post, ok := payload["post"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v", payload)
	}
	imageURL, ok := post["image_url"].(string)
	if !ok || !strings.HasPrefix(imageURL, "/api/posts/"+testPostID+"/image?v=") {
		t.Fatalf("image_url = %#v", post["image_url"])
	}
	for key := range post {
		if strings.Contains(key, "image_path") {
			t.Fatalf("internal image_path leaked: %#v", post)
		}
	}

	attach, ok := fake.lastCall(http.MethodPost, "/rest/v1/rpc/attach_post_image")
	if !ok {
		t.Fatalf("attach RPC was not called: %#v", fake.snapshot())
	}
	if !strings.Contains(attach.Body, `"p_post_id":"`+testPostID+`"`) {
		t.Fatalf("attach body = %s", attach.Body)
	}
	if !strings.Contains(attach.Body, `"p_image_path":"`+testUserID+`/`+testPostID+`/`) {
		t.Fatalf("image is not stored in the caller's folder: %s", attach.Body)
	}

	resp = doRequest(t, server, http.MethodGet, imageURL, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("proxy status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("content type = %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("cache control = %q", got)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatalf("missing ETag")
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read image: %v", err)
	}
	if len(body) == 0 || !bytes.Equal(body[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		t.Fatalf("proxy did not return the stored PNG")
	}

	req, err := http.NewRequest(http.MethodGet, server.URL+imageURL, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("If-None-Match", etag)
	notModified, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("conditional request: %v", err)
	}
	defer notModified.Body.Close()
	if notModified.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want 304", notModified.StatusCode)
	}

	resp = doRequest(t, server, http.MethodDelete, "/api/posts/"+testPostID+"/image", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["post"].(map[string]any)["image_url"] != nil {
		t.Fatalf("image_url was not cleared: %#v", payload)
	}

	resp = doRequest(t, server, http.MethodGet, imageURL, "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted image status = %d, want 404", resp.StatusCode)
	}
}

func TestPostImageRejectsNonImageBytes(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doMultipartRequest(t, server, "/api/posts/"+testPostID+"/image", testToken, "image", "payload.svg", []byte(`<svg onload="alert(1)"/>`))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "invalid_image" {
		t.Fatalf("payload = %#v", payload)
	}
	for _, call := range fake.snapshot() {
		if strings.HasPrefix(call.Path, "/storage/v1/object/post-images/") {
			t.Fatalf("unsupported image reached Storage: %#v", call)
		}
	}
}

func TestPostCreationRateLimit(t *testing.T) {
	server, _ := newTestServer(t)

	for i := 0; i < 10; i++ {
		resp := doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{"content": "hello"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("request %d status = %d, want 201", i+1, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	resp := doRequest(t, server, http.MethodPost, "/api/posts", testToken, map[string]string{"content": "hello"})
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("rate limited status = %d, want 429", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["error"] != "rate_limited" {
		t.Fatalf("payload = %#v", payload)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatalf("missing Retry-After header")
	}
}
