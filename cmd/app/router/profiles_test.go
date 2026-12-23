package router

import (
	"context"
	"encoding/json"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestReaderAdministration(t *testing.T) {
	ctx := context.Background()
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "profiles.db")
	service, e := svc.NewServiceContext(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer service.Close()
	owner, e := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"forest", "ocean"} {
		if e := service.Identity.RegisterReader(ctx, name, name+"@example.com", "Long!ReaderPass97"); e != nil {
			t.Fatal(e)
		}
	}
	router, e := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if e != nil {
		t.Fatal(e)
	}
	login := func(name, password string) identity.AuthenticationResult {
		t.Helper()
		r, e := service.Identity.Login(ctx, identity.LoginCommand{Identifier: name, Password: password})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	admin := login("owner", "Long!LocalOwner97")
	reader := login("forest", "Long!ReaderPass97")
	peer := login("ocean", "Long!ReaderPass97")
	call := func(u identity.AuthenticationResult, method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Origin", cfg.Identity.WebBaseURL)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", u.CSRFToken)
		if u.SessionToken != "" {
			req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: u.SessionToken})
			req.AddCookie(&http.Cookie{Name: middleware.CSRFCookie, Value: u.CSRFToken})
		}
		w := httptest.NewRecorder()
		router.Engine.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s expected %d got %d %s", path, status, w.Code, w.Body)
		}
		return w.Body.String()
	}
	base := "admin/users/" + reader.User.ID
	call(reader, "GET", "admin/users", "", 403)
	call(admin, "POST", "admin/users/"+owner.UserID+"/disable", "", 404)
	if !strings.Contains(call(admin, "GET", "admin/users?q=FORE", "", 200), "forest@example.com") {
		t.Fatal("search")
	}
	call(reader, "PUT", "users/me/profile", `{"version":1,"info":{"bio":"secret","bio_visibility":"private","website":"https://example.org","website_visibility":"members","links":[{"label":"隐私","url":"https://private.example","platform":"custom","visibility":"private"},{"label":"开放","platform":"custom","url":"https://example.net","visibility":"public"}]}}`, 200)
	path := "blog/users/forest"
	for _, viewer := range []identity.AuthenticationResult{peer, reader} {
		body := call(viewer, "GET", path+"?view=public", "", 200)
		if strings.Contains(body, "secret") || strings.Contains(body, "example.org") || strings.Contains(body, "private.example") || !strings.Contains(body, "开放") {
			t.Fatal(body)
		}
	}
	authors, e := service.Identity.CommentAuthors(ctx, []string{reader.User.ID})
	if e != nil || authors[reader.User.ID].Website != "" || authors[reader.User.ID].WebsiteName != "" {
		t.Fatal("restricted website", e)
	}
	for i, u := range []identity.AuthenticationResult{{}, peer, reader} {
		body := call(u, "GET", path, "", 200)
		if strings.Contains(body, "secret") != (i == 2) || strings.Contains(body, "example.org") != (i > 0) || !strings.Contains(body, "开放") || strings.Contains(body, "@example.com") {
			t.Fatal(body)
		}
	}
	if body := call(admin, "GET", base, "", 200); strings.Contains(body, "private.example") || strings.Contains(body, "secret") {
		t.Fatal(body)
	}
	call(admin, "PATCH", base, `{"version":1,"username":"forest","display_name":"新","email":"forest@example.com"}`, 409)
	call(admin, "PATCH", base, `{"remove_bio":true,"version":2,"username":"grove","email":"grove@example.com","display_name":"树林","remove_links":[0]}`, 200)
	call(reader, "GET", "users/me", "", 401)
	call(peer, "GET", path, "", 404)
	if body := call(peer, "GET", "blog/users/grove", "", 200); strings.Contains(body, "开放") || strings.Contains(body, "secret") {
		t.Fatal(body)
	}
	reader = login("grove", "Long!ReaderPass97")
	if body := call(reader, "GET", "users/me/profile", "", 200); !strings.Contains(body, "private.example") || !strings.Contains(body, "secret") {
		t.Fatal(body)
	}
	call(admin, "POST", base+"/disable", "", 200)
	call(reader, "GET", "users/me", "", 401)
	call(peer, "GET", "blog/users/grove", "", 404)
	call(admin, "POST", base+"/enable", "", 200)
	call(reader, "GET", "users/me", "", 401)
	reader = login("grove", "Long!ReaderPass97")
	call(admin, "POST", base+"/logout-all", "", 200)
	call(reader, "GET", "users/me", "", 401)
	issue := func() string {
		var r struct{ Data struct{ Link string } }
		if err := json.Unmarshal([]byte(call(admin, "POST", base+"/reset-password", "", 200)), &r); err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(r.Data.Link, "/reset-password#token=")
	}
	first, next := issue(), issue()
	reset := func(token string) error {
		return service.Identity.ResetPassword(ctx, identity.ResetPasswordCommand{Token: token, Password: "New!ReaderPass97"})
	}
	if reset(first) == nil || reset(next) != nil || reset(next) == nil {
		t.Fatal("reset token lifecycle")
	}
	login("grove", "New!ReaderPass97")
}
