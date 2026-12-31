package main

import (
	"allstack/internal/content"
	"strings"
	"testing"
)

func TestAdminOverviewAndReviewerSearch(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	first := account(t, h, "student_first")
	account(t, h, "student-second")
	const summary = "/api/admin/overview"
	expect[failure](t, api(h, "GET", summary, first.Token, nil), 403)
	lookup := expect[struct{ Items []adminUser }](t, api(h, "GET", "/api/admin/users?q=STUDENT_", admin.Token, nil), 200)
	if len(lookup.Items) != 1 || lookup.Items[0].ID != first.User.ID {
		t.Fatal("account search must treat underscores literally")
	}
	expect[any](t, api(h, "PUT", "/api/admin/review-fallback", admin.Token, map[string]string{"reviewerId": first.User.ID}), 204)
	log := expect[struct{ Items []auditEntry }](t, api(h, "GET", "/api/admin/audit?limit=1", admin.Token, nil), 200)
	if len(log.Items) != 1 || log.Items[0].ActorName != admin.User.Username || log.Items[0].ActorID != admin.User.ID || log.Items[0].Target != first.User.ID {
		t.Fatalf("unexpected operator or target: %+v", log)
	}
	task, err := a.courses.Snapshot(t.Context(), "library-rating", 0)
	if err != nil {
		t.Fatal(err)
	}
	draft := task
	draft.Rubric = task.Rubric[:1]
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/projects/"+draft.ID, admin.Token, draft), 200)
	expect[any](t, api(h, "PUT", "/api/admin/users/"+first.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": {draft.Rubric[0].ID}}), 204)
	result := api(h, "GET", summary, admin.Token, nil)
	if strings.Contains(result.Body.String(), "criteria") || result.Body.Len() > 2000 {
		t.Fatal("overview must omit course bodies")
	}
	overview := expect[adminOverview](t, result, 200)
	if overview.Students != 2 || overview.Fallback != first.User.Username || overview.FallbackRole != "student" || overview.Required != 3 || overview.Drafts != 1 || len(overview.Capacity) != 2 || overview.Capacity[0].Eligible != 0 || overview.Capacity[1].Eligible != 1 || !overview.Capacity[1].Draft {
		t.Fatalf("unexpected counts: %+v", overview)
	}
}

func TestRepositoryChangeGuard(t *testing.T) {
	_, h := testApp(t)
	actor := account(t, h, "author")
	other := account(t, h, "other")
	const route = "/api/repositories/stage/web"
	const original = "https://github.com/example/source"
	const updated = "https://github.com/example/next"
	change := func(path, repo, prev string, status int) {
		data := map[string]string{"repository": repo, "directory": "work"}
		if prev != "" {
			data["previousRepository"] = prev
		}
		if response := api(h, "PUT", path, actor.Token, data); response.Code != status {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	change(route, original, "", 200)
	change(route, updated, original, 200)
	change(route, original, original, 409)
	change("/api/repositories/project/test", updated, "", 409)
	expect[failure](t, api(h, "GET", route, other.Token, nil), 404)
	link := expect[repositoryBinding](t, api(h, "GET", route, actor.Token, nil), 200)
	if link.Repository != updated || link.Directory != "work" {
		t.Fatal("conflict overwrote association")
	}
}
