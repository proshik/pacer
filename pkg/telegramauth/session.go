package telegramauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// The session travels as a signed cookie, so the server keeps no session state:
// login works without DB_PATH (history is in SQLite, the identity isn't).
//
// Cookie rules mirror the Krill deployment (https, SameSite=Lax so the top-level
// callback redirect carries it; Chrome and Firefox accept a Secure cookie on
// http://localhost, Safari does not — the flag follows the server's debug mode).
const (
	sessionCookieName   = "pacer_session"
	stateCookieName     = "pacer_oidc_state"
	verifierCookieName  = "pacer_oidc_verifier"
	DefaultSessionTTL   = 30 * 24 * time.Hour
	authCookieMaxAgeSec = 600
)

// SessionUser is what the cookie resolves to. Username and Picture may be
// empty — Telegram accounts without them are normal.
type SessionUser struct {
	ID        int64
	FirstName string
	Username  string
	Picture   string
}

// sessionPayload is what gets signed. exp is checked on every read.
type sessionPayload struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
	Picture  string `json:"pic,omitempty"`
	Exp      int64  `json:"exp"`
}

// DeriveSessionKey turns the configured secret into bytes. An empty secret falls
// back to a key derived from the bot token: Krill keeps env in plaintext anyway,
// and the token already equals full bot compromise. A dedicated SESSION_SECRET is
// still the documented way.
func DeriveSessionKey(secret, telegramToken string) []byte {
	if strings.TrimSpace(secret) != "" {
		sum := sha256.Sum256([]byte(secret))
		return sum[:]
	}
	sum := sha256.Sum256([]byte("pacer-session-v1:" + telegramToken))
	return sum[:]
}

func signPayload(payload []byte, key []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func splitSigned(value string) (payload []byte, mac []byte, err error) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return nil, nil, errors.New("malformed signed cookie")
	}
	payload, err = base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, nil, errors.New("malformed signed cookie payload")
	}
	mac, err = base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, nil, errors.New("malformed signed cookie mac")
	}
	return payload, mac, nil
}

// IssueSession writes the session cookie for user on w. ttl is how long the
// session (and the cookie) lives.
func IssueSession(w http.ResponseWriter, user TelegramUser, key []byte, secure bool, ttl time.Duration) {
	expires := time.Now().Add(ttl)
	payload, _ := json.Marshal(sessionPayload{
		ID:       user.ID,
		Name:     user.FirstName,
		Username: user.Username,
		Picture:  user.PhotoURL,
		Exp:      expires.Unix(),
	})
	value := signPayload(payload, key)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

// SessionUserFromRequest resolves the session cookie. A missing, tampered or
// expired cookie is a plain "not signed in", never an error for the caller.
func SessionUserFromRequest(r *http.Request, key []byte) (SessionUser, bool) {
	user := SessionUser{}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return user, false
	}
	payload, mac, err := splitSigned(cookie.Value)
	if err != nil {
		return user, false
	}
	expected := hmac.New(sha256.New, key)
	expected.Write(payload)
	if !hmac.Equal(mac, expected.Sum(nil)) {
		return user, false
	}
	var p sessionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return user, false
	}
	if time.Now().After(time.Unix(p.Exp, 0)) {
		return user, false
	}
	user.ID = p.ID
	user.FirstName = p.Name
	user.Username = p.Username
	user.Picture = p.Picture
	return user, true
}

// ClearSession removes the session cookie.
func ClearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false,
	})
}

func setAuthCookie(w http.ResponseWriter, name, value string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   authCookieMaxAgeSec,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func clearAuthCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false,
	})
}

// SetOIDCCookies stores the PKCE verifier and the state for the callback leg.
func SetOIDCCookies(w http.ResponseWriter, state, verifier string, secure bool) {
	setAuthCookie(w, stateCookieName, state, secure)
	setAuthCookie(w, verifierCookieName, verifier, secure)
}

// OIDCStateAndVerifier reads the state and verifier cookies back. ok is false
// when either cookie is missing.
func OIDCStateAndVerifier(r *http.Request) (state, verifier string, ok bool) {
	if c, err := r.Cookie(stateCookieName); err == nil {
		state = c.Value
	}
	if c, err := r.Cookie(verifierCookieName); err == nil {
		verifier = c.Value
	}
	return state, verifier, state != "" && verifier != ""
}

// ClearOIDCCookies removes the flow cookies (consumed on the callback).
func ClearOIDCCookies(w http.ResponseWriter) {
	clearAuthCookie(w, stateCookieName)
	clearAuthCookie(w, verifierCookieName)
}
