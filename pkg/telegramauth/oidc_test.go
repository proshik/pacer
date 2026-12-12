package telegramauth

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mintIDToken(t *testing.T, claims map[string]any) string {
	t.Helper()

	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func idTokenClaims(iss, aud string, id int64) map[string]any {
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

func stubTokenEndpoint(t *testing.T, idToken string) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("token endpoint method = %s, want POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Errorf("token endpoint content type = %q, want form", ct)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if got := r.PostForm.Get("grant_type"); got != "authorization_code" {
			t.Errorf("grant_type = %q, want authorization_code", got)
		}
		if got := r.PostForm.Get("code_verifier"); got == "" {
			t.Errorf("code_verifier is empty")
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "client-1" || pass != "secret" {
			t.Errorf("Basic auth = %q/%q, want client-1/secret", user, pass)
		}
		if got := r.PostForm.Get("client_secret"); got != "" {
			t.Errorf("client_secret in body = %q, want empty (credentials go in the header)", got)
		}

		w.Header().Set("Content-Type", "application/json")
		// Exactly the three keys consumers read; no expires_in (broker contract).
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "opaque-at",
			"token_type":   "Bearer",
			"id_token":     idToken,
		})
	}))
}

func TestOIDCClientHappyPath(t *testing.T) {
	iss := "https://oauth.telegram.org"
	srv := stubTokenEndpoint(t, mintIDToken(t, idTokenClaims(iss, "client-1", 42)))
	defer srv.Close()

	client := NewOIDCClient(srv.URL, "client-1", "secret", "https://app.test/auth/telegram/callback", iss)

	state, err := GenerateState()
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	verifier, err := GenerateVerifier()
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	challenge := ComputeChallenge(verifier)

	url := client.AuthorizationURL(state, challenge)
	if !strings.Contains(url, srv.URL+"/auth?") {
		t.Errorf("authorization url = %q, want %s/auth?…", url, srv.URL)
	}
	for _, want := range []string{"response_type=code", "scope=openid+profile", "code_challenge_method=S256", "state=" + state, "code_challenge=" + challenge} {
		if !strings.Contains(url, want) {
			t.Errorf("authorization url misses %q", want)
		}
	}

	user, err := client.Exchange(context.Background(), "abc", verifier)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if user.ID != 42 || user.FirstName != "Ann" || user.Username != "ann" || user.PhotoURL != "https://t.me/i/userpic/photo.jpg" {
		t.Errorf("user = %+v, want Ann/ann", user)
	}
}

func TestOIDCClientStrictClaims(t *testing.T) {
	iss := "https://oauth.telegram.org"
	tests := []struct {
		name   string
		claims map[string]any
		err    string
	}{
		{"wrong issuer", idTokenClaims("https://broker.example.org", "client-1", 42), `id_token iss is "https://broker.example.org", want "https://oauth.telegram.org"`},
		{"wrong audience string", idTokenClaims(iss, "other", 42), `id_token aud is "other", want "client-1"`},
		{"aud array containing client id", func() map[string]any {
			c := idTokenClaims(iss, "client-1", 42)
			c["aud"] = []any{"other", "client-1"}
			return c
		}(), ""},
		{"aud array without client id", func() map[string]any { c := idTokenClaims(iss, "client-1", 42); c["aud"] = []any{"other"}; return c }(), `id_token aud [other] does not contain "client-1"`},
		{"missing aud", func() map[string]any { c := idTokenClaims(iss, "client-1", 42); delete(c, "aud"); return c }(), "id_token has no aud claim"},
		{"missing id", func() map[string]any { c := idTokenClaims(iss, "client-1", 42); delete(c, "id"); return c }(), "id_token 'id' claim: missing or of unexpected type"},
		{"string id", func() map[string]any { c := idTokenClaims(iss, "client-1", 42); c["id"] = "42"; return c }(), ""},
		{"expired", func() map[string]any {
			c := idTokenClaims(iss, "client-1", 42)
			c["exp"] = time.Now().Add(-time.Hour).Unix()
			return c
		}(), "id_token has expired"},
		{"iat in the future", func() map[string]any {
			c := idTokenClaims(iss, "client-1", 42)
			c["iat"] = time.Now().Add(2 * time.Hour).Unix()
			return c
		}(), "id_token iat is"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := stubTokenEndpoint(t, mintIDToken(t, tt.claims))
			defer srv.Close()

			client := NewOIDCClient(srv.URL, "client-1", "secret", "https://app.test/auth/telegram/callback", iss)
			_, err := client.Exchange(context.Background(), "abc", "verifier")
			if tt.err == "" {
				if err != nil {
					t.Errorf("exchange error = %v, want none", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("exchange error = %q, want containing %q", err, tt.err)
			}
		})
	}
}

func TestOIDCClientRejectsMalformedTokenAndRedirects(t *testing.T) {
	client := NewOIDCClient("https://oauth.example.org", "client-1", "secret", "https://app.test/cb", "https://oauth.example.org")

	if _, err := client.Exchange(context.Background(), "abc", "v"); err == nil {
		t.Error("exchange with malformed token: want error")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": "a.b"})
	}))
	defer srv.Close()
	client = NewOIDCClient(srv.URL, "client-1", "secret", "https://app.test/cb", "https://oauth.example.org")
	if _, err := client.Exchange(context.Background(), "abc", "v"); err == nil {
		t.Error("exchange with two-segment token: want error")
	}

	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/cb", http.StatusFound)
	}))
	defer redirecting.Close()
	client = NewOIDCClient(redirecting.URL, "client-1", "secret", "https://app.test/cb", "https://oauth.example.org")
	if _, err := client.Exchange(context.Background(), "abc", "v"); err == nil {
		t.Error("exchange followed a redirect: want error")
	}
}

func TestPKCEPair(t *testing.T) {
	verifier, err := GenerateVerifier()
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	if len(verifier) != 43 {
		t.Errorf("verifier length = %d, want 43 (32 bytes base64url)", len(verifier))
	}
	if strings.Contains(verifier, "=") {
		t.Errorf("verifier must not contain padding: %q", verifier)
	}
	challenge := ComputeChallenge(verifier)
	if challenge == verifier {
		t.Error("challenge must differ from the verifier")
	}
	if strings.Contains(challenge, "=") {
		t.Errorf("challenge must not contain padding: %q", challenge)
	}
}

func TestSessionCookieRoundTrip(t *testing.T) {
	key := DeriveSessionKey("secret", "")
	secureCases := []bool{true, false}

	for _, secure := range secureCases {
		w := httptest.NewRecorder()
		IssueSession(w, TelegramUser{ID: 42, FirstName: "Ann", Username: "ann"}, key, secure, DefaultSessionTTL)

		cookie := w.Result().Cookies()
		var session *http.Cookie
		for _, c := range cookie {
			if c.Name == sessionCookieName {
				session = c
				break
			}
		}
		if session == nil {
			t.Fatal("session cookie was not set")
		}
		if session.HttpOnly != true || session.SameSite != http.SameSiteLaxMode || session.Secure != secure {
			t.Errorf("cookie attrs = %+v, want HttpOnly, SameSiteLax, Secure=%v", cookieAttrs(session), secure)
		}
		if session.MaxAge != int(DefaultSessionTTL.Seconds()) {
			t.Errorf("cookie max age = %d, want %d", session.MaxAge, int(DefaultSessionTTL.Seconds()))
		}

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(session)
		user, ok := SessionUserFromRequest(req, key)
		if !ok || user.ID != 42 || user.FirstName != "Ann" || user.Username != "ann" {
			t.Errorf("resolved user = %+v, ok=%v, want Ann/ann", user, ok)
		}
	}
}

func TestSessionRejectsTamperingAndExpiry(t *testing.T) {
	goodKey := DeriveSessionKey("secret", "")
	wrongKey := DeriveSessionKey("other", "")

	w := httptest.NewRecorder()
	IssueSession(w, TelegramUser{ID: 7, FirstName: "Bohdan"}, goodKey, false, DefaultSessionTTL)
	cookie := w.Result().Cookies()[0]

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookie)
	if _, ok := SessionUserFromRequest(req, wrongKey); ok {
		t.Error("wrong key accepted the session")
	}

	value := cookie.Value
	macStart := strings.LastIndex(value, ".")
	if macStart < 0 {
		t.Fatal("malformed test cookie")
	}
	tampered := value[:macStart] + ".AAAA"
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: tampered})
	if _, ok := SessionUserFromRequest(req, goodKey); ok {
		t.Error("tampered payload was accepted")
	}

	expired := sessionPayload{ID: 1, Name: "old", Exp: time.Now().Add(-time.Hour).Unix()}
	payload, _ := json.Marshal(expired)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: signPayload(payload, goodKey)})
	if _, ok := SessionUserFromRequest(req, goodKey); ok {
		t.Error("expired session was accepted")
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	if _, ok := SessionUserFromRequest(req, goodKey); ok {
		t.Error("missing cookie was accepted")
	}
}

func TestSessionDerivationFallback(t *testing.T) {
	if DeriveSessionKey("secret", "")[0] == DeriveSessionKey("", "token")[0] {
		t.Error("a dedicated secret must not equal the token fallback derivation")
	}
	fallbackOne := DeriveSessionKey("", "token")
	fallbackTwo := DeriveSessionKey("", "token")
	if hmac.Equal(fallbackOne, fallbackTwo) == false {
		t.Error("derivation must be deterministic for the same input")
	}
}

func cookieAttrs(c *http.Cookie) string {
	return fmt.Sprintf("httponly=%v samesite=%v secure=%v", c.HttpOnly, c.SameSite, c.Secure)
}
