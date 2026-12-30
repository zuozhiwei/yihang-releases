package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestLoginErrorsDistinguishCredentialsFromSession(t *testing.T) {
	_, h := testApp(t)
	for _, c := range []credentials{
		{Username: "a", Password: testPassword},
		{Username: "owner", Password: "short"},
		{Username: "owner", Password: "incorrect-password"},
		{Username: "unknown", Password: testPassword},
	} {
		got := expect[failure](t, api(h, "POST", "/api/auth/login", "", c), http.StatusUnauthorized)
		if got.Code != "INVALID_CREDENTIALS" || got.Message != "用户名或密码不正确。" {
			t.Fatalf("misleading login error for %q: %+v", c.Username, got)
		}
	}
	got := expect[failure](t, api(h, "GET", "/api/me", "", nil), http.StatusUnauthorized)
	if got.Code != "AUTH_REQUIRED" {
		t.Fatalf("missing session should still require authentication: %+v", got)
	}
}

func TestRegistrationExplainsInvalidField(t *testing.T) {
	_, h := testApp(t)
	for _, tc := range []struct {
		input credentials
		hint  string
	}{
		{credentials{Username: "_name", Password: testPassword}, "以英文字母或数字开头"},
		{credentials{Username: "student", Password: "short"}, "12 至 256 字节"},
	} {
		got := expect[failure](t, api(h, "POST", "/api/auth/register", "", tc.input), http.StatusBadRequest)
		if got.Code != "INVALID_INPUT" || !strings.Contains(got.Message, tc.hint) {
			t.Fatalf("registration error lacks field guidance: %+v", got)
		}
	}
}

func TestChangeCredentials(t *testing.T) {
	_, h := testApp(t)
	const path = "/api/me/credentials"
	who := account(t, h, "student1")
	peer := account(t, h, "student2")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	login := func(name, pass string, status int) loginResult {
		return expect[loginResult](t, api(h, "POST", "/api/auth/login", "", credentials{Username: name, Password: pass}), status)
	}
	other := login("student1", testPassword, 200)
	const updated = "new-password-for-test"
	change := func(token, current, key, value string, status int) {
		t.Helper()
		expect[any](t, api(h, "PATCH", path, token, map[string]string{"currentPassword": current, key: value}), status)
	}
	change(guest.Token, testPassword, "username", "guestnew", 403)
	change(who.Token, "wrong-password", "newPassword", updated, 400)
	change(who.Token, testPassword, "newPassword", "short", 400)
	change(who.Token, testPassword, "newPassword", testPassword, 400)
	change(who.Token, testPassword, "username", "STUDENT2", 409)
	expect[any](t, api(h, "GET", "/api/me", other.Token, nil), 200)
	change(who.Token, testPassword, "newPassword", updated, 200)
	expect[failure](t, api(h, "GET", "/api/me", other.Token, nil), 401)
	login("student1", testPassword, 401)
	second := login("student1", updated, 200)
	change(who.Token, updated, "username", "student3", 200)
	expect[failure](t, api(h, "GET", "/api/me", second.Token, nil), 401)
	login("student1", updated, 401)
	if login("student3", updated, 200).User.ID != who.User.ID {
		t.Fatal("account changed")
	}
	change(peer.Token, testPassword, "username", "Student1", 409)
	expect[failure](t, api(h, "POST", "/api/auth/register", "", credentials{Username: "student1", Password: testPassword}), 409)
	change(second.Token, updated, "username", "student1", 401)
}
