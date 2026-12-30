package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClassroomSharedIP(t *testing.T) {
	_, h := testApp(t)
	first := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	for i := 1; i < 120; i++ {
		guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
		if i <= 32 {
			// Invalid payloads exercise the per-learner quota without creating
			// submissions or contacting any external endpoint.
			expect[failure](t, api(h, "POST", "/api/submissions", guest.Token, map[string]any{}), 400)
		}
	}
	blocked := api(h, "POST", "/api/auth/guest", "", nil)
	if blocked.Code != 429 || blocked.Header().Get("Retry-After") == "" {
		t.Fatal("missing guest rate limit")
	}
	for i := 0; i < 24; i++ {
		expect[failure](t, api(h, "POST", "/api/submissions", first.Token, map[string]any{}), 400)
	}
	expect[failure](t, api(h, "POST", "/api/submissions", first.Token, map[string]any{}), 429)
	second := account(t, h, "classmate")
	expect[failure](t, api(h, "POST", "/api/submissions", second.Token, map[string]any{}), 400)
}

func TestCredentialIPAndNameLimit(t *testing.T) {
	a, h := testApp(t)
	// Same address as the API request recorder, same case-insensitive username.
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	for range 20 {
		if err := a.consume(httptest.NewRecorder(), "credentials:"+a.clientIP(req)+":owner", 20); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"login", "register"} {
		expect[failure](t, api(h, "POST", "/api/auth/"+path, "", credentials{Username: "OWNER", Password: testPassword}), 429)
	}
	_ = account(t, h, "unrelated")
}

func TestExpiredGuestCannotClaimRemoteProgress(t *testing.T) {
	a, h := testApp(t)
	_ = account(t, h, "active-account")
	g := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	if _, err := a.db.Exec("UPDATE sessions SET expires_at=0 WHERE user_id=?", g.User.ID); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		path, name string
		status     int
	}{{"login", "active-account", 200}, {"register", "new-account", 201}} {
		c := credentials{Username: v.name, Password: testPassword, GuestToken: g.Token}
		expired := expect[failure](t, api(h, "POST", "/api/auth/"+v.path, "", c), 400)
		if expired.Code != "GUEST_SESSION_EXPIRED" {
			t.Fatalf("wrong error %s", expired.Code)
		}
		c.GuestToken = ""
		_ = expect[loginResult](t, api(h, "POST", "/api/auth/"+v.path, "", c), v.status)
	}
	var claimed bool
	if err := a.db.QueryRow("SELECT merged_into IS NOT NULL FROM users WHERE id=?", g.User.ID).Scan(&claimed); err != nil || claimed {
		t.Fatalf("expired guest should not be claimed %t %v", claimed, err)
	}
}
