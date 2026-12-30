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
