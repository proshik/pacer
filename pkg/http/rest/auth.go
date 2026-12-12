package rest

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorun/pkg/miniapp"
	"gorun/pkg/telegramauth"
)

// registerAuthRoutes wires the Telegram OAuth browser login. When no OIDC
// client is configured (no TELEGRAM_CLIENT_ID/TELEGRAM_CLIENT_SECRET) the login
// entry points answer 503 so the page can fall back to showing that login is
// not configured; logout still clears any stale cookies.
func registerAuthRoutes(
	mux *http.ServeMux,
	client *telegramauth.OIDCClient,
	sessionKey []byte,
	sessionTTL time.Duration,
	secureCookies bool,
) {
	if client == nil {
		mux.HandleFunc("GET /auth/telegram", func(w http.ResponseWriter, r *http.Request) {
			telegramauth.ClearSession(w)
			redirectLoginFailed(w, r, "notconfigured")
		})
		mux.HandleFunc("GET /auth/telegram/callback", func(w http.ResponseWriter, r *http.Request) {
			telegramauth.ClearSession(w)
			telegramauth.ClearOIDCCookies(w)
			redirectLoginFailed(w, r, "notconfigured")
		})
		mux.HandleFunc("POST /api/v1/auth/logout", clearSessionHandler)
		return
	}

	mux.HandleFunc("GET /auth/telegram", func(w http.ResponseWriter, r *http.Request) {
		state, err := telegramauth.GenerateState()
		if err != nil {
			slog.Error("generate oidc state failed", "err", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		verifier, err := telegramauth.GenerateVerifier()
		if err != nil {
			slog.Error("generate pkce verifier failed", "err", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		telegramauth.SetOIDCCookies(w, state, verifier, secureCookies)
		http.Redirect(w, r,
			client.AuthorizationURL(state, telegramauth.ComputeChallenge(verifier)),
			http.StatusFound)
	})

	mux.HandleFunc("GET /auth/telegram/callback", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		// The user refused consent, or Telegram itself reported an error.
		if errParam := query.Get("error"); errParam != "" {
			telegramauth.ClearOIDCCookies(w)
			redirectLoginFailed(w, r, "denied")
			return
		}

		state, verifier, ok := telegramauth.OIDCStateAndVerifier(r)
		if !ok || query.Get("state") != state {
			telegramauth.ClearOIDCCookies(w)
			redirectLoginFailed(w, r, "state")
			return
		}
		telegramauth.ClearOIDCCookies(w)

		user, err := client.Exchange(r.Context(), query.Get("code"), verifier)
		if err != nil {
			slog.Debug("oidc exchange failed", "err", err)
			redirectLoginFailed(w, r, "error")
			return
		}

		telegramauth.IssueSession(w, *user, sessionKey, secureCookies, sessionTTL)
		http.Redirect(w, r, "/", http.StatusFound)
	})

	mux.HandleFunc("POST /api/v1/auth/logout", clearSessionHandler)
}

func clearSessionHandler(w http.ResponseWriter, r *http.Request) {
	telegramauth.ClearSession(w)
	telegramauth.ClearOIDCCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func redirectLoginFailed(w http.ResponseWriter, r *http.Request, reason string) {
	http.Redirect(w, r, "/?login="+url.QueryEscape(reason), http.StatusFound)
}

// currentUser resolves the caller from the Mini App init data (Telegram-opened
// sessions) or the browser session cookie (Telegram login). The Mini App path
// wins when both are present. A nil sessionKey disables the cookie path, which
// keeps the no-login deployment exactly as it was.
func currentUser(w http.ResponseWriter, r *http.Request, botToken string, sessionKey []byte) (miniapp.User, bool) {
	if raw, found := strings.CutPrefix(r.Header.Get("Authorization"), "tma "); found && raw != "" {
		data, err := miniapp.ValidateInitData(raw, botToken, initDataMaxAge, time.Now())
		switch {
		case err == nil:
			values, _ := url.ParseQuery(raw)
			slog.Debug("mini app sign-in", "language_code", data.User.LanguageCode, "signature", values.Has("signature"))
			return data.User, true
		case errors.Is(err, miniapp.ErrExpired):
			writeJSONError(w, http.StatusUnauthorized, "init data expired, reopen the app", nil)
		default:
			slog.Debug("mini app init data rejected", "err", err)
			writeJSONError(w, http.StatusUnauthorized, "invalid init data", nil)
		}
		return miniapp.User{}, false
	}

	if sessionKey != nil {
		if u, ok := telegramauth.SessionUserFromRequest(r, sessionKey); ok {
			return miniapp.User{ID: u.ID, FirstName: u.FirstName, Username: u.Username, PhotoURL: u.Picture}, true
		}
	}

	writeJSONError(w, http.StatusUnauthorized, "not signed in", nil)
	return miniapp.User{}, false
}
