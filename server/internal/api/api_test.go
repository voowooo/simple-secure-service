package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"simple-secure-service/server/internal/config"
	"simple-secure-service/server/internal/supabase"
)

const (
	testUserID     = "11111111-1111-4111-8111-111111111111"
	testEmail      = "alice@example.com"
	testToken      = "valid-user-token"
	testAPIKey     = "publishable-key"
	testPostID     = "22222222-2222-4222-8222-222222222222"
	testSpotifyURL = "https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?si=849329e6551f4c54"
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

	userID string
	email  string
	token  string
	posts  []supabase.Post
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

	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.URL.Path == "/auth/v1/user":
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"invalid token"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": f.userID, "email": f.email})

	case r.URL.Path == "/rest/v1/posts" && r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(f.posts)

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
			"avatar":            avatar,
			"bio":               bio,
			"spotify_track_url": link,
			"created_at":        "2026-12-01T10:00:00Z",
		}})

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

func newTestServer(t *testing.T) (*httptest.Server, *fakeUpstream) {
	t.Helper()

	fake := &fakeUpstream{
		t:      t,
		userID: testUserID,
		email:  testEmail,
		token:  testToken,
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
	server, _ := newTestServer(t)

	resp := doRequest(t, server, http.MethodGet, "/api/me", testToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	payload := decodeMap(t, resp)
	if payload["id"] != testUserID || payload["email"] != testEmail {
		t.Fatalf("payload = %#v", payload)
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
	insert := calls[len(calls)-1]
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
	calls := fake.snapshot()
	update := calls[len(calls)-1]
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
	calls = fake.snapshot()
	del := calls[len(calls)-1]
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
	if !strings.Contains(list.Query, "id=eq."+testUserID) {
		t.Fatalf("profile query = %s", list.Query)
	}

	// A user without a profile row still gets public defaults, not an error.
	otherID := "33333333-3333-4333-8333-333333333333"
	resp = doRequest(t, server, http.MethodGet, "/api/profiles/"+otherID, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("missing profile status = %d, want 200", resp.StatusCode)
	}
	if payload := decodeMap(t, resp); payload["profile"].(map[string]any)["id"] != otherID {
		t.Fatalf("default profile payload = %#v", payload)
	}

	before := fake.count(http.MethodGet, "/rest/v1/profiles")
	resp = doRequest(t, server, http.MethodGet, "/api/profiles/not-a-uuid", "", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("malformed profile status = %d, want 404", resp.StatusCode)
	}
	if got := fake.count(http.MethodGet, "/rest/v1/profiles"); got != before {
		t.Fatalf("malformed profile id reached the database")
	}
}

func TestUpdateProfileValidatesBioAndSpotifyURL(t *testing.T) {
	server, fake := newTestServer(t)

	resp := doRequest(t, server, http.MethodPut, "/api/me/profile", testToken, map[string]string{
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
	if strings.Contains(upsert.Body, `"avatar"`) {
		t.Fatalf("profile details call must not overwrite the avatar: %s", upsert.Body)
	}

	before := fake.count(http.MethodPost, "/rest/v1/profiles")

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

	calls := fake.snapshot()
	list := calls[len(calls)-1]
	if list.Authorization != "Bearer "+testAPIKey {
		t.Fatalf("public read used %q, want the publishable key", list.Authorization)
	}
	if !strings.Contains(list.Query, "limit=50") || !strings.Contains(list.Query, "order=created_at.desc") {
		t.Fatalf("list query = %s", list.Query)
	}

	resp = doRequest(t, server, http.MethodGet, "/api/posts?author_id="+testUserID, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("filtered status = %d, want 200", resp.StatusCode)
	}
	calls = fake.snapshot()
	list = calls[len(calls)-1]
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
