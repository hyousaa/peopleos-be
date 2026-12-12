package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hyousaa/peopleos-be/internal/platform/config"
)

func TestPasswordResetFlow(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session", ExposeResetToken: true}
	f := newAuthFixture(t, cfg)
	cookie := f.login(t)

	rec := postJSON(f.router, "/api/v1/auth/password-reset", `{"email":"http@example.test"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("reset issue status = %d body = %s", rec.Code, rec.Body.String())
	}
	var issueBody struct {
		ResetToken string `json:"reset_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issueBody); err != nil {
		t.Fatal(err)
	}
	if issueBody.ResetToken == "" {
		t.Fatal("development reset must expose the token")
	}

	rec = postJSON(f.router, "/api/v1/auth/password-reset/confirm", `{"token":"`+issueBody.ResetToken+`","new_password":"new-long-passphrase"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("reset confirm status = %d body = %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(cookie)
	f.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("session after reset = %d", rec.Code)
	}

	rec = postJSON(f.router, "/api/v1/auth/login", `{"email":"http@example.test","password":"new-long-passphrase"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new password = %d body = %s", rec.Code, rec.Body.String())
	}

	rec = postJSON(f.router, "/api/v1/auth/password-reset/confirm", `{"token":"`+issueBody.ResetToken+`","new_password":"another-passphrase"}`)
	if rec.Code == http.StatusNoContent {
		t.Fatal("reset token must be single use")
	}

	rec = postJSON(f.router, "/api/v1/auth/password-reset", `{"email":"unknown@example.test"}`)
	if rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), "reset_token") {
		t.Fatalf("unknown email = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestConcurrentResetConfirmUsesTokenOnce(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session", ExposeResetToken: true}
	f := newAuthFixture(t, cfg)
	rec := postJSON(f.router, "/api/v1/auth/password-reset", `{"email":"http@example.test"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("reset issue status = %d", rec.Code)
	}
	var issued struct {
		ResetToken string `json:"reset_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	body := `{"token":"` + issued.ResetToken + `","new_password":"new-long-passphrase"}`

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = postJSON(f.router, "/api/v1/auth/password-reset/confirm", body).Code
		}(i)
	}
	wg.Wait()

	successes := 0
	for _, code := range codes {
		if code == http.StatusNoContent {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent confirm statuses = %v, want exactly one 204", codes)
	}
}

func TestProductionDoesNotExposeToken(t *testing.T) {
	cfg := config.Config{DatabaseURL: TestDBURL(), SessionCookieName: "peopleos_session", ExposeResetToken: false}
	f := newAuthFixture(t, cfg)
	rec := postJSON(f.router, "/api/v1/auth/password-reset", `{"email":"http@example.test"}`)
	if rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), "reset_token") {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func postJSON(router http.Handler, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	return rec
}
