package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCookieNames(t *testing.T) {
	if CookieName(AppRestaurant) != "__Host-menuly_app" || CookieName(AppAdmin) != "__Host-menuly_admin" {
		t.Fatalf("names: %q %q", CookieName(AppRestaurant), CookieName(AppAdmin))
	}
}

func TestCookieAttributes(t *testing.T) {
	exp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		app  App
		name string
		same http.SameSite
	}{
		{AppRestaurant, "__Host-menuly_app", http.SameSiteLaxMode},
		{AppAdmin, "__Host-menuly_admin", http.SameSiteStrictMode},
	} {
		w := httptest.NewRecorder()
		SetSessionCookie(w, tc.app, "tok", exp)
		cs := w.Result().Cookies()
		if len(cs) != 1 {
			t.Fatalf("%s: %d cookies", tc.app, len(cs))
		}
		c := cs[0]
		if c.Name != tc.name || c.Value != "tok" || !c.Secure || !c.HttpOnly || c.Path != "/" ||
			c.Domain != "" || c.SameSite != tc.same || !c.Expires.Equal(exp) {
			t.Errorf("%s: %+v", tc.app, c)
		}
		raw := w.Header().Get("Set-Cookie")
		if strings.Contains(strings.ToLower(raw), "domain") || strings.Contains(raw, "SameSite=None") {
			t.Errorf("%s: header %q", tc.app, raw)
		}
	}
}

func TestClearSessionCookie(t *testing.T) {
	w := httptest.NewRecorder()
	ClearSessionCookie(w, AppAdmin)
	c := w.Result().Cookies()[0]
	if c.Name != "__Host-menuly_admin" || c.Value != "" || c.MaxAge >= 0 || !c.Secure || !c.HttpOnly ||
		c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("%+v", c)
	}
}

func req(cookieHeaders ...string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	for _, h := range cookieHeaders {
		r.Header.Add("Cookie", h)
	}
	return r
}

func TestReadSessionCookie(t *testing.T) {
	raw, ok, dup := ReadSessionCookie(req("a=b; __Host-menuly_app=tok1; c=d"), AppRestaurant)
	if raw != "tok1" || !ok || dup {
		t.Errorf("single: %q %v %v", raw, ok, dup)
	}
	if _, ok, dup := ReadSessionCookie(req("a=b"), AppRestaurant); ok || dup {
		t.Errorf("none: %v %v", ok, dup)
	}
	// The other app's cookie is not read.
	if _, ok, _ := ReadSessionCookie(req("__Host-menuly_admin=x"), AppRestaurant); ok {
		t.Error("read the other app's cookie")
	}
}

func TestDuplicateSessionCookieIsUnauthenticated(t *testing.T) {
	for name, r := range map[string]*http.Request{
		"one header":  req("__Host-menuly_app=one; __Host-menuly_app=two"),
		"two headers": req("__Host-menuly_app=one", "__Host-menuly_app=two"),
		"same value":  req("__Host-menuly_app=one; __Host-menuly_app=one"),
		"empty twin":  req("__Host-menuly_app=one; __Host-menuly_app="),
	} {
		raw, ok, dup := ReadSessionCookie(r, AppRestaurant)
		if ok || !dup || raw != "" {
			t.Errorf("%s: %q ok=%v dup=%v", name, raw, ok, dup)
		}
	}
}

func TestOnlyExactHostCookieNameIsRead(t *testing.T) {
	for _, name := range []string{"menuly_app", "__Secure-menuly_app", "__host-menuly_app", "__Host-Menuly_app", "x__Host-menuly_app"} {
		raw, ok, dup := ReadSessionCookie(req(name+"=evil"), AppRestaurant)
		if ok || dup || raw != "" {
			t.Errorf("%s read: %q %v %v", name, raw, ok, dup)
		}
	}
	// A look-alike next to the real cookie neither replaces it nor makes a duplicate.
	raw, ok, dup := ReadSessionCookie(req("menuly_app=evil; __Host-menuly_app=good; __Secure-menuly_app=evil"), AppRestaurant)
	if raw != "good" || !ok || dup {
		t.Errorf("%q %v %v", raw, ok, dup)
	}
}

func TestSessionLifetimesFollowD100(t *testing.T) {
	if i, a := lifetimes(AppAdmin); i != 2*time.Hour || a != 12*time.Hour {
		t.Errorf("admin %v %v", i, a)
	}
	if i, a := lifetimes(AppRestaurant); i != 7*24*time.Hour || a != 30*24*time.Hour {
		t.Errorf("restaurant %v %v", i, a)
	}
}

func TestDeviceClass(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1": "mobile",
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36":            "mobile",
		"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1":          "tablet",
		"Mozilla/5.0 (Linux; Android 13; SM-X700) AppleWebKit/537.36 Chrome/120 Safari/537.36":                   "tablet",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120 Safari/537.36":                            "desktop",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:120.0) Gecko/20100101 Firefox/120.0":                       "desktop",
		"": "desktop",
	} {
		if got := DeviceClass(ua); got != want {
			t.Errorf("%q: got %s want %s", ua, got, want)
		}
	}
}

func TestCSRFTokenBoundToSession(t *testing.T) {
	k := testKeys()
	a, b := uuid.New(), uuid.New()
	ta := CSRFToken(k, a)
	if ta == "" || ta != CSRFToken(k, a) {
		t.Fatal("not deterministic")
	}
	if ta == CSRFToken(k, b) {
		t.Fatal("same token for two sessions")
	}
	if !CheckCSRF(k, a, ta) {
		t.Error("own token refused")
	}
	for name, got := range map[string]string{"other session": CSRFToken(k, b), "empty": "", "garbage": "x", "truncated": ta[:len(ta)-1]} {
		if CheckCSRF(k, a, got) {
			t.Errorf("%s accepted", name)
		}
	}
	other := DeriveKeys("CHANGE_ME_other_session_key_0123456789", "CHANGE_ME_totp_key_0123456789abcdefgh")
	if CheckCSRF(other, a, ta) {
		t.Error("token valid under another key")
	}
}
