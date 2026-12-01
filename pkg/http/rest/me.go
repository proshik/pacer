package rest

import (
	"net/http"
	"time"

	"gorun/pkg/miniapp"
)

// initDataMaxAge is how long Mini App launch data stays valid. Telegram signs
// it when the app opens, so a session left open all day keeps working, while a
// leaked string stops working by the next day.
const initDataMaxAge = 24 * time.Hour

type meResponse struct {
	User miniapp.User `json:"user"`
}

// handleMe GET /api/v1/me answers who the caller is: the Mini App user when
// opened inside Telegram, or the Telegram-login session in a plain browser.
func handleMe(botToken string, sessionKey []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := currentUser(w, r, botToken, sessionKey)
		if !ok {
			return
		}

		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, meResponse{User: user})
	}
}
