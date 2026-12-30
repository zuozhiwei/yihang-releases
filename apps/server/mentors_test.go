package main

import (
	"database/sql"
	"strings"
	"testing"
)

func addMentorTestXP(t *testing.T, a *app, id string, xp int) {
	t.Helper()
	err := mutation(t.Context(), a.db, func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO xp_ledger(user_id,task_id,reward_type,amount,reason) VALUES(?,'','adjustment',?,'test')", id, xp); err != nil {
			return err
		}
		return refreshMentoring(t.Context(), tx, id)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPeerMentoring(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	middle := account(t, h, "middle")
	high := account(t, h, "high_1")
	high2 := account(t, h, "highA1")
	equal := account(t, h, "equal")
	low := account(t, h, "beginner")
	low2 := account(t, h, "new-learner")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	for account, xp := range map[loginResult]int{middle: 20, equal: 20, high: 40, high2: 33, low: 10, guest: 100} {
		addMentorTestXP(t, a, account.User.ID, xp)
	}
	type result struct {
		Items   []mentorCandidate
		HasMore bool
		MyXP    int
	}
	search := func(query string) result {
		t.Helper()
		return expect[result](t, api(h, "GET", "/api/mentors/candidates?"+query, middle.Token, nil), 200)
	}
	req := func(who, other loginResult, student bool, code int) {
		t.Helper()
		expect[any](t, api(h, "POST", "/api/mentors", who.Token, map[string]any{"userId": other.User.ID, "student": student}), code)
	}
	act := func(who, other loginResult, status string, code int) {
		t.Helper()
		expect[any](t, api(h, "PATCH", "/api/mentors/"+other.User.ID, who.Token, map[string]string{"status": status}), code)
	}
	list := func() []mentorRelation {
		return expect[struct{ Items []mentorRelation }](t, api(h, "GET", "/api/mentors?active=1", middle.Token, nil), 200).Items
	}
	expect[failure](t, api(h, "GET", "/api/mentors/candidates", "", nil), 401)
	expect[failure](t, api(h, "GET", "/api/mentors/candidates", guest.Token, nil), 403)
	expect[failure](t, api(h, "POST", "/api/mentors", guest.Token, map[string]any{"userId": middle.User.ID}), 403)
	req(middle, guest, false, 404)
	req(middle, middle, false, 400)
	req(middle, equal, false, 409)
	req(middle, equal, true, 409)
	req(middle, low, false, 409)
	req(middle, high, true, 409)
	req(admin, middle, true, 409)
	req(middle, admin, false, 409)
	expect[failure](t, api(h, "POST", "/api/mentors", middle.Token, map[string]string{"username": high2.User.Username, "userId": high.User.ID}), 404)
	if found := search("q=HiGh_"); len(found.Items) != 1 || found.Items[0].ID != high.User.ID || found.Items[0].XP != 40 {
		t.Fatal(found)
	}
	if found := search("q=%25"); len(found.Items) != 0 {
		t.Fatal("wildcard", found)
	}
	if found := search("limit=1"); found.MyXP != 20 || len(found.Items) != 1 || found.Items[0].ID != high2.User.ID || !found.HasMore {
		t.Fatal(found)
	}
	if found := search("limit=1&offset=1"); len(found.Items) != 1 || found.Items[0].ID != high.User.ID || found.HasMore {
		t.Fatal(found)
	}
	if found := search("student=true&q=learner"); len(found.Items) != 1 || found.Items[0].ID != low2.User.ID {
		t.Fatal(found)
	}
	req(middle, high, false, 201)
	req(middle, high, false, 201)
	act(middle, high, "confirmed", 403)
	if found := search("q=high_"); len(found.Items) != 0 {
		t.Fatal("pending person returned", found)
	}
	act(high, middle, "confirmed", 200)
	req(high2, middle, true, 201)
	act(middle, high2, "confirmed", 200)
	req(middle, low, true, 201)
	expect[failure](t, api(h, "GET", "/api/growth/"+low.User.ID, middle.Token, nil), 403)
	act(low, middle, "confirmed", 200)
	req(low2, middle, false, 201)
	act(middle, low2, "confirmed", 200)
	check := func(mentors, students int) {
		t.Helper()
		var m, s int
		for _, item := range list() {
			if item.Status != "confirmed" {
				t.Fatalf("unexpected status %s", item.Status)
			}
			if item.MentorID == middle.User.ID {
				s++
			} else {
				m++
			}
		}
		if m != mentors || s != students {
			t.Fatalf("got %d mentors, %d apprentices", m, s)
		}
	}
	check(2, 2)
	if found := search(""); len(found.Items) != 0 {
		t.Fatal("confirmed people returned", found)
	}
	if found := search("student=true&q=begin"); len(found.Items) != 0 {
		t.Fatal(found)
	}
	if page := expect[growthProfile](t, api(h, "GET", "/api/growth/"+low.User.ID, middle.Token, nil), 200); page.Scope != "peer" || page.XP != 10 || len(page.Months) != 0 || page.LastActivityAt != "" {
		t.Fatal("invalid scope")
	}
	expect[failure](t, api(h, "POST", "/api/organizations", middle.Token, map[string]string{"title": "demo", "kind": "class"}), 403)
	expect[failure](t, api(h, "GET", "/api/admin/users", middle.Token, nil), 403)
	expect[failure](t, api(h, "GET", "/api/growth/"+high.User.ID, middle.Token, nil), 403)
	for _, role := range []string{"mentor", "student"} {
		expect[any](t, api(h, "PUT", "/api/admin/users/"+middle.User.ID+"/role", admin.Token, map[string]string{"role": role}), 204)
		check(2, 2)
	}
	act(middle, high, "ended", 200)
	act(low, middle, "ended", 200)
	check(1, 1)
	expect[failure](t, api(h, "GET", "/api/growth/"+low.User.ID, middle.Token, nil), 403)
	if found := search("q=high_"); len(found.Items) != 1 {
		t.Fatal("ended link not reusable")
	}
	// When a student's XP changes, a past link must not shadow the active
	// link in the other direction, nor can both be active at once.
	addMentorTestXP(t, a, low.User.ID, 30)
	req(middle, low, false, 201)
	act(low, middle, "confirmed", 200)
	check(2, 1)
	addMentorTestXP(t, a, low.User.ID, -30)
	// XP now favors the other direction and the mentor has no additional skills.
	// The pair graduates before the new request.
	check(1, 1)
	req(middle, low, true, 201)
	addMentorTestXP(t, a, low.User.ID, 10)
	act(low, middle, "confirmed", 409)
	act(low, middle, "ended", 200)
	check(1, 1)
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM notifications WHERE user_id=? AND kind='mentor_request'", high.User.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate notifications: %d %v", count, err)
	}
	if result := api(h, "GET", "/api/mentors/candidates?q=high", middle.Token, nil); strings.Contains(result.Body.String(), "github") || strings.Contains(result.Body.String(), "role") {
		t.Error("private data", result.Body)
	}
}
