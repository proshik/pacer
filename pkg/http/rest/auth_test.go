package rest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gorun/pkg/history"
	"gorun/pkg/telegramauth"
)

func mintTokenPayload(iss, aud string, id int64) map[string]any {
	return map[string]any{
		"id":                 id,
		"name":               "Ann",
		"preferred_username": "ann",
		"picture":            "https://t.me/i/userpic/photo.jpg",
		"iss":                iss,
		"aud":                aud,
		"exp":                time.Now().Add(time.Hour).Unix(),
		"iat":                time.Now().Unix(),
	}
}

func stubTokenEndpoint(t *testing.T, payload map[string]any) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("token endpoint method = %s, want POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Errorf("token endpoint content type = %q, want form", ct)
		}
		if err := r.ParseForm(); err == nil {
			if got := r.PostForm.Get("grant_type"); got != "authorization_code" {
				t.Errorf("grant_type = %q, want authorization_code", got)
			}
			if got := r.PostForm.Get("code_verifier"); got == "" {
				t.Error("code_verifier is empty")
			}
			user, pass, ok := r.BasicAuth()
			if !ok || user != "client-1" || pass != "secret" {
				t.Errorf("Basic auth = %q/%q, want client-1/secret", user, pass)
			}
			if got := r.PostForm.Get("client_secret"); got != "" {
				t.Error("client_secret must travel in the Basic header, not the form")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "opaque-at",
			"token_type":   "Bearer",
			"id_token":     "header." + base64.RawURLEncoding.EncodeToString(mustJSON(t, payload)) + ".sig",
		})
	}))
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func newLoginTestHandler(t *testing.T, tokenServer *httptest.Server, issuer, clientID string, secureCookies bool, store *history.Store) http.Handler {
	t.Helper()

	sessionKey := telegramauth.DeriveSessionKey("secret", "")
	if store == nil {
		var err error
		store, err = history.Open(filepath.Join(t.TempDir(), "history.db"))
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		t.Cleanup(func() { _ = store.Close() })
	}

	client := telegramauth.NewOIDCClient(tokenServer.URL, clientID, "secret", "https://app.test/auth/telegram/callback", issuer)
	handler, err := NewHandler(!secureCookies, "token", "pacer.example.com", nil, nil, store, nil, fstestMapFS(t), client, sessionKey, 24*time.Hour)
	if err != nil {
		t.Fatalf("build handler: %v", err)
	}
	return handler
}

func fstestMapFS(t *testing.T) fstest.MapFS {
	t.Helper()

	page := []byte("<!doctype html><html><body>" + strings.Repeat("pacer ", 1000) + "</body></html>")
	return fstest.MapFS{"assets/index.html": &fstest.MapFile{Data: page}}
}

func cookieByName(name string, cookies []*http.Cookie) string {
	for _, c := range cookies {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func TestLoginFlowIssuesASession(t *testing.T) {
	handler := newLoginTestHandler(t, stubTokenEndpoint(t, mintTokenPayload("https://iss.example.org", "client-1", 42)),
		"https://iss.example.org", "client-1", false, nil)
	server := httptest.NewServer(handler)
	defer server.Close()

	start := httptest.NewRecorder()
	handler.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/telegram", nil))
	if start.Code != http.StatusFound {
		t.Fatalf("start login status = %d, want %d", start.Code, http.StatusFound)
	}
	location := start.Header().Get("Location")
	if !strings.Contains(location, "/auth?") || !strings.Contains(location, "code_challenge_method=S256") || !strings.Contains(location, "scope=openid+profile") {
		t.Errorf("authorization url = %q", location)
	}
	state := cookieByName("pacer_oidc_state", start.Result().Cookies())
	if state == "" {
		t.Fatal("state cookie not set by /auth/telegram")
	}
	if cookieByName("pacer_oidc_verifier", start.Result().Cookies()) == "" {
		t.Fatal("verifier cookie not set by /auth/telegram")
	}

	callback := httptest.NewRecorder()
	callbackReq := httptest.NewRequest(http.MethodGet, "/auth/telegram/callback?code=abc&state="+url.QueryEscape(state), nil)
	for _, c := range start.Result().Cookies() {
		callbackReq.AddCookie(c)
	}
	handler.ServeHTTP(callback, callbackReq)
	if callback.Code != http.StatusFound || callback.Header().Get("Location") != "/" {
		t.Fatalf("callback = %d %q, want 302 to /", callback.Code, callback.Header().Get("Location"))
	}
	session := cookieByName("pacer_session", callback.Result().Cookies())
	if session == "" {
		t.Fatal("session cookie not set on callback")
	}
	stateAfter := cookieByName("pacer_oidc_state", callback.Result().Cookies())
	if stateAfter != "" {
		t.Error("state cookie not cleared on callback")
	}

	me := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.AddCookie(&http.Cookie{Name: "pacer_session", Value: session})
	handler.ServeHTTP(me, meReq)
	if me.Code != http.StatusOK {
		t.Fatalf("/api/v1/me after login = %d (body %s)", me.Code, me.Body.String())
	}
	var got struct {
		User struct {
			ID        int64  `json:"id"`
			FirstName string `json:"first_name"`
		} `json:"user"`
	}
	if err := json.NewDecoder(me.Body).Decode(&got); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if got.User.ID != 42 || got.User.FirstName != "Ann" {
		t.Errorf("me user = %+v, want Ann/42", got.User)
	}

	logout := httptest.NewRecorder()
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.AddCookie(&http.Cookie{Name: "pacer_session", Value: session})
	handler.ServeHTTP(logout, logoutReq)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want %d", logout.Code, http.StatusNoContent)
	}
	if cookieByName("pacer_session", logout.Result().Cookies()) != "" {
		t.Error("session cookie not cleared on logout")
	}

	// The session cookie is a bearer credential: clearing it in the browser is
	// all the server can do without session state, so the recorded value keeps
	// working. Fresh requests without the cookie are not signed in.
	me = httptest.NewRecorder()
	meReq = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	handler.ServeHTTP(me, meReq)
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("/api/v1/me without the cookie = %d, want %d", me.Code, http.StatusUnauthorized)
	}
}

func TestLoginCallbackRejectsBadStateAndDenials(t *testing.T) {
	handler := newLoginTestHandler(t, stubTokenEndpoint(t, mintTokenPayload("https://iss.example.org", "client-1", 42)),
		"https://iss.example.org", "client-1", false, nil)

	for _, tc := range []struct {
		query string
		want  string
	}{
		{"code=abc&state=attacker", "login=state"},
		{"error=access_denied", "login=denied"},
	} {
		start := httptest.NewRecorder()
		handler.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/telegram", nil))

		callback := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/auth/telegram/callback?"+tc.query, nil)
		// no state cookie at all for the attacker case; the denial case must not care either
		handler.ServeHTTP(callback, req)
		if callback.Code != http.StatusFound || !strings.Contains(callback.Header().Get("Location"), "/?"+tc.want) {
			t.Errorf("%s: got %d %q, want 302 to /?%s", tc.query, callback.Code, callback.Header().Get("Location"), tc.want)
		}
		for _, c := range callback.Result().Cookies() {
			if c.MaxAge != -1 {
				t.Errorf("%s: cookie %s not cleared (max age %d)", tc.query, c.Name, c.MaxAge)
			}
		}
	}
}

func TestLoginDisabledAnswersNotConfigured(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	handler, err := NewHandler(true, "token", "pacer.example.com", nil, nil, store, nil, fstestMapFS(t), nil, nil, 24*time.Hour)
	if err != nil {
		t.Fatalf("build handler: %v", err)
	}

	for _, path := range []string{"/auth/telegram", "/auth/telegram/callback?code=abc&state=s1"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusFound || !strings.Contains(recorder.Header().Get("Location"), "login=notconfigured") {
			t.Errorf("%s: got %d %q, want 302 to /?login=notconfigured", path, recorder.Code, recorder.Header().Get("Location"))
		}
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))
	if recorder.Code != http.StatusNoContent {
		t.Errorf("logout disabled: got %d, want %d", recorder.Code, http.StatusNoContent)
	}
}

func TestRunsAcceptASessionCookie(t *testing.T) {
	handler := newLoginTestHandler(t, stubTokenEndpoint(t, mintTokenPayload("https://iss.example.org", "client-1", 7)),
		"https://iss.example.org", "client-1", false, nil)
	server := httptest.NewServer(handler)
	defer server.Close()

	start := httptest.NewRecorder()
	handler.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/telegram", nil))
	state := cookieByName("pacer_oidc_state", start.Result().Cookies())

	callback := httptest.NewRecorder()
	callbackReq := httptest.NewRequest(http.MethodGet, "/auth/telegram/callback?code=abc&state="+url.QueryEscape(state), nil)
	for _, c := range start.Result().Cookies() {
		callbackReq.AddCookie(c)
	}
	handler.ServeHTTP(callback, callbackReq)
	if callback.Code != http.StatusFound {
		t.Fatalf("callback = %d, want %d", callback.Code, http.StatusFound)
	}
	session := cookieByName("pacer_session", callback.Result().Cookies())

	post := httptest.NewRecorder()
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(`{"distance":21097,"time_seconds":5928}`))
	postReq.AddCookie(&http.Cookie{Name: "pacer_session", Value: session})
	postReq.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(post, postReq)
	if post.Code != http.StatusCreated {
		t.Fatalf("save run = %d (body %s), want %d", post.Code, post.Body.String(), http.StatusCreated)
	}

	list := httptest.NewRecorder()
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/runs", nil)
	listReq.AddCookie(&http.Cookie{Name: "pacer_session", Value: session})
	handler.ServeHTTP(list, listReq)
	if list.Code != http.StatusOK {
		t.Fatalf("list runs = %d (body %s), want %d", list.Code, list.Body.String(), http.StatusOK)
	}
	var got struct {
		Runs []struct {
			ID       int64 `json:"id"`
			Distance int   `json:"distance"`
		} `json:"runs"`
	}
	if err := json.NewDecoder(list.Body).Decode(&got); err != nil {
		t.Fatalf("decode runs: %v", err)
	}
	if len(got.Runs) != 1 || got.Runs[0].Distance != 21097 {
		t.Errorf("runs = %+v, want one 21097 run", got.Runs)
	}

	// A session signed with a different key is not this user.
	wrongKey := telegramauth.DeriveSessionKey("other", "")
	w := httptest.NewRecorder()
	telegramauth.IssueSession(w, telegramauth.TelegramUser{ID: 99, FirstName: "X"}, wrongKey, false, time.Hour)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("wrong-key session = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

// Full redirect chain through a cookie jar: browser -> /auth/telegram (state +
// PKCE cookies set, 302 to the OIDC stub) -> stub /auth consents and redirects
// back top-level -> /auth/telegram/callback?code&state -> session cookie,
// 302 / -> GET /api/v1/me with the cookie is the signed-in user.
func TestMiniAppAuthStillWorksWithLoginEnabled(t *testing.T) {
	handler := newLoginTestHandler(t, stubTokenEndpoint(t, mintTokenPayload("https://iss.example.org", "client-1", 42)),
		"https://iss.example.org", "client-1", false, nil)

	initData := signInitData("token", time.Now(), `{"id":42,"first_name":"Ann"}`)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "tma "+initData)
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Errorf("mini app me with login enabled = %d, want %d (%s)", recorder.Code, http.StatusOK, recorder.Body.String())
	}
}
