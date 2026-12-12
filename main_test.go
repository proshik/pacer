package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorun/pkg/telegramauth"
	"gorun/pkg/wasmcalc"
)

func TestLoadDotEnvIfExists_MissingFile(t *testing.T) {
	t.Parallel()

	missingPath := filepath.Join(t.TempDir(), ".env")
	if err := loadDotEnvIfExists(missingPath); err != nil {
		t.Fatalf("expected no error for missing file, got %v", err)
	}
}

func TestLoadDotEnvIfExists_LoadsValuesAndPreservesExistingEnv(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")

	content := "GORUN_TEST_FROM_FILE=from_file\nexport GORUN_TEST_KEEP=from_file\n"
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	oldFromFile, hadFromFile := os.LookupEnv("GORUN_TEST_FROM_FILE")
	oldKeep, hadKeep := os.LookupEnv("GORUN_TEST_KEEP")
	t.Cleanup(func() {
		if hadFromFile {
			_ = os.Setenv("GORUN_TEST_FROM_FILE", oldFromFile)
		} else {
			_ = os.Unsetenv("GORUN_TEST_FROM_FILE")
		}

		if hadKeep {
			_ = os.Setenv("GORUN_TEST_KEEP", oldKeep)
		} else {
			_ = os.Unsetenv("GORUN_TEST_KEEP")
		}
	})

	_ = os.Unsetenv("GORUN_TEST_FROM_FILE")
	if err := os.Setenv("GORUN_TEST_KEEP", "from_env"); err != nil {
		t.Fatalf("set env: %v", err)
	}

	if err := loadDotEnvIfExists(envPath); err != nil {
		t.Fatalf("load .env: %v", err)
	}

	if got := os.Getenv("GORUN_TEST_FROM_FILE"); got != "from_file" {
		t.Fatalf("GORUN_TEST_FROM_FILE mismatch: got %q", got)
	}

	if got := os.Getenv("GORUN_TEST_KEEP"); got != "from_env" {
		t.Fatalf("GORUN_TEST_KEEP mismatch: got %q", got)
	}
}

func TestNewCalculationEngineSelection(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		wantWasm  bool
		wantError bool
	}{
		{name: "empty defaults to native", value: "", wantWasm: false},
		{name: "native", value: "native", wantWasm: false},
		{name: "wasm", value: "wasm", wantWasm: true},
		{name: "case and spacing are forgiven", value: "  WASM ", wantWasm: true},
		{name: "unknown value is rejected", value: "quantum", wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine, closeEngine, err := newCalculationEngine(tt.value, nil)

			if tt.wantError {
				if err == nil {
					_ = closeEngine(context.Background())
					t.Fatalf("expected an error for %q, got none", tt.value)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.value, err)
			}
			t.Cleanup(func() {
				if err := closeEngine(context.Background()); err != nil {
					t.Errorf("close engine: %v", err)
				}
			})

			_, isWasm := engine.(*wasmcalc.Engine)
			if isWasm != tt.wantWasm {
				t.Errorf("engine for %q is wasm=%v, want wasm=%v", tt.value, isWasm, tt.wantWasm)
			}

			// Whichever engine is selected, the arithmetic must agree.
			if got, want := engine.Time(10000, 5*time.Minute), 50*time.Minute; got != want {
				t.Errorf("Time(10000, 5m) = %v, want %v", got, want)
			}
		})
	}
}

func TestOpenHistory(t *testing.T) {
	store, err := openHistory("   ")
	if err != nil || store != nil {
		t.Fatalf("blank DB_PATH: store = %v, err = %v; want history disabled", store, err)
	}

	store, err = openHistory(filepath.Join(t.TempDir(), "pacer.db"))
	if err != nil || store == nil {
		t.Fatalf("temp DB_PATH: store = %v, err = %v; want an open store", store, err)
	}

	if err := store.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func TestStartMetricsWithoutAddressListensOnNothing(t *testing.T) {
	for _, addr := range []string{"", "   "} {
		m, server, err := startMetrics(addr, "secret")
		if err != nil {
			t.Fatalf("startMetrics(%q): %v", addr, err)
		}
		if m != nil || server != nil {
			t.Fatalf("startMetrics(%q) = %v, %v; want no metrics and no listener", addr, m, server)
		}
	}
}

func TestStartMetricsListensWhenAddressIsSet(t *testing.T) {
	m, server, err := startMetrics("127.0.0.1:0", "secret")
	if err != nil {
		t.Fatalf("startMetrics: %v", err)
	}
	t.Cleanup(func() { _ = server.Shutdown(context.Background()) })

	if m == nil || server == nil {
		t.Fatal("expected metrics and a listener")
	}

	response, err := http.Get("http://" + server.Addr() + "/metrics")
	if err != nil {
		t.Fatalf("scrape: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("scrape without token: status = %d, want 401", response.StatusCode)
	}
}

func TestParseWebhookCheckInterval(t *testing.T) {
	tests := []struct {
		value   string
		want    time.Duration
		wantErr bool
	}{
		{value: "", want: 5 * time.Minute},
		{value: "  ", want: 5 * time.Minute},
		{value: "90s", want: 90 * time.Second},
		{value: " 10m ", want: 10 * time.Minute},
		{value: "5", want: 5 * time.Minute, wantErr: true},
		{value: "soon", want: 5 * time.Minute, wantErr: true},
		{value: "0s", want: 5 * time.Minute, wantErr: true},
		{value: "-1m", want: 5 * time.Minute, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := parseWebhookCheckInterval(tt.value)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("parseWebhookCheckInterval(%q) = %v, %v; want %v, error %v", tt.value, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestNewTelegramLoginDefaultsAndDisabled(t *testing.T) {
	t.Setenv("TELEGRAM_OAUTH_BASE_URL", "")
	t.Setenv("TELEGRAM_EXPECTED_ISSUER", "")
	t.Setenv("TELEGRAM_CLIENT_ID", "")
	t.Setenv("TELEGRAM_CLIENT_SECRET", "")
	t.Setenv("SESSION_SECRET", "")

	client, key, ttl, err := newTelegramLogin("https://pacer.example.com", "token")
	if err != nil {
		t.Fatalf("login with creds unset: %v", err)
	}
	if client != nil {
		t.Errorf("client = %+v, want nil when client id/secret are unset", client)
	}
	if len(key) != 32 {
		t.Errorf("session key length = %d, want 32 (sha256)", len(key))
	}
	if ttl != telegramauth.DefaultSessionTTL {
		t.Errorf("default session ttl = %s, want %s", ttl, telegramauth.DefaultSessionTTL)
	}

	// Explicit base URL and issuer override the defaults; creds build the client.
	t.Setenv("TELEGRAM_OAUTH_BASE_URL", "https://oauth.local.test")
	t.Setenv("TELEGRAM_EXPECTED_ISSUER", "https://oauth.local.test")
	t.Setenv("TELEGRAM_CLIENT_ID", "client-1")
	t.Setenv("TELEGRAM_CLIENT_SECRET", "secret")
	client, _, _, err = newTelegramLogin("https://pacer.example.com", "token")
	if err != nil {
		t.Fatalf("login with overrides: %v", err)
	}
	if client == nil {
		t.Fatal("client = nil, want built when creds are set")
	}
	if got := client.RedirectURI(); got != "https://pacer.example.com/auth/telegram/callback" {
		t.Errorf("redirect uri = %q", got)
	}
}

func TestNewTelegramLoginHalfCredentialsFail(t *testing.T) {
	t.Setenv("TELEGRAM_CLIENT_ID", "client-1")
	t.Setenv("TELEGRAM_CLIENT_SECRET", "")

	if _, _, _, err := newTelegramLogin("https://pacer.example.com", "token"); err == nil {
		t.Error("half credentials: want error, got nil")
	}
}

func TestParseSessionTTL(t *testing.T) {
	t.Setenv("SESSION_TTL", "")
	tests := []struct {
		value   string
		want    time.Duration
		wantErr bool
	}{
		{value: "", want: telegramauth.DefaultSessionTTL},
		{value: "  ", want: telegramauth.DefaultSessionTTL},
		{value: "720h", want: 720 * time.Hour},
		{value: "30d", want: 30 * 24 * time.Hour},
		{value: "12h", want: 12 * time.Hour},
		{value: "0d", want: telegramauth.DefaultSessionTTL, wantErr: true},
		{value: "-5d", want: telegramauth.DefaultSessionTTL, wantErr: true},
		{value: "soon", want: telegramauth.DefaultSessionTTL, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := parseSessionTTL(tt.value)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("parseSessionTTL(%q) = %s, %v; want %s, err %v", tt.value, got, err, tt.want, tt.wantErr)
			}
		})
	}

	// The parse feeds IssueSession: a custom ttl must land in the cookie.
	w := httptest.NewRecorder()
	telegramauth.IssueSession(w, telegramauth.TelegramUser{ID: 1, FirstName: "T"}, []byte("k"), false, 720*time.Hour)
	for _, c := range w.Result().Cookies() {
		if c.Name == "pacer_session" && c.MaxAge != 720*3600 {
			t.Errorf("cookie max age = %d, want %d", c.MaxAge, 720*3600)
		}
	}
}
