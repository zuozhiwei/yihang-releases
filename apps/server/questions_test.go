package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestQuestionBoard(t *testing.T) {
	a, h := testApp(t)
	owner, peer := account(t, h, "asker"), account(t, h, "helper")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	const path = "/api/questions"
	expect[failure](t, api(h, "GET", path, guest.Token, nil), 403)
	expect[failure](t, api(h, "POST", path, owner.Token, map[string]string{"title": "hi", "body": strings.Repeat("字", 1001)}), 400)
	p := expect[post](t, api(h, "POST", path, owner.Token, map[string]string{"title": "CSS 居中", "body": "怎么做？"}), 201)
	reply := func(id int64, status int) post {
		return expect[post](t, api(h, "POST", path, peer.Token, map[string]any{"parent": id, "body": "flex"}), status)
	}
	r := reply(p.ID, 201)
	reply(r.ID, 404)
	type page struct {
		Question *post
		Items    []post
	}
	list := expect[page](t, api(h, "GET", path+"?q=css", peer.Token, nil), 200)
	if len(list.Items) != 1 || list.Items[0].Body != "" || list.Items[0].Replies != 1 || list.Items[0].Mine {
		t.Fatal(list)
	}
	id := strconv.FormatInt(p.ID, 10)
	detail := expect[page](t, api(h, "GET", path+"?parent="+id, owner.Token, nil), 200)
	if !detail.Question.Mine || detail.Items[0].Body != "flex" {
		t.Fatal(detail)
	}
	expect[failure](t, api(h, "DELETE", path+"/"+id, peer.Token, nil), 404)
	expect[any](t, api(h, "DELETE", path+"/"+id, owner.Token, nil), 200)
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM questions").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestQuestionReplyInbox(t *testing.T) {
	a, h := testApp(t)
	owner, peer := account(t, h, "author"), account(t, h, "responder")
	const path = "/api/questions"
	postTo := func(token string, parent int64, title string) int64 {
		t.Helper()
		return expect[post](t, api(h, "POST", path, token, map[string]any{"parent": parent, "title": title, "body": "不应出现在提醒中的正文"}), 201).ID
	}
	type inbox struct {
		Items                            []notification
		UnreadQuestions, AssignmentCount int
	}
	list := func(token string, summary bool, count, unread int) []notification {
		t.Helper()
		url := "/api/notifications"
		if summary {
			url += "?summary=1"
		}
		result := expect[inbox](t, api(h, "GET", url, token, nil), 200)
		if len(result.Items) != count || result.UnreadQuestions != unread {
			t.Fatalf("unexpected inbox: %+v", result)
		}
		return result.Items
	}
	remove := func(token string, id int64) {
		t.Helper()
		expect[any](t, api(h, "DELETE", path+"/"+strconv.FormatInt(id, 10), token, nil), 200)
	}
	id := postTo(owner.Token, 0, "为什么没有居中？")
	postTo(owner.Token, id, "")
	list(owner.Token, false, 0, 0)
	first := postTo(peer.Token, id, "")
	list(peer.Token, false, 0, 0)
	item := list(owner.Token, false, 1, 1)[0]
	if item.QuestionID != id || item.Kind != "question_reply" || item.ReadAt != nil || !strings.Contains(item.Message, "为什么没有居中") || strings.Contains(item.Message, "正文") {
		t.Fatal(item)
	}
	second := postTo(peer.Token, id, "")
	latest := list(owner.Token, false, 1, 1)[0]
	if latest.ID <= item.ID {
		t.Fatal("expected fresh alert")
	}
	read := func(token string, n notification, status int) {
		t.Helper()
		url := "/api/notifications/" + strconv.FormatInt(n.ID, 10) + "?questionId=" + strconv.FormatInt(id, 10)
		expect[any](t, api(h, "PATCH", url, token, nil), status)
	}
	read(owner.Token, item, 404)
	read(peer.Token, latest, 404)
	remove(peer.Token, second)
	list(owner.Token, true, 0, 1)
	read(owner.Token, latest, 204)
	if list(owner.Token, false, 1, 0)[0].ReadAt == nil {
		t.Fatal("not marked read")
	}
	third := postTo(peer.Token, id, "")
	list(owner.Token, false, 1, 1)
	remove(peer.Token, third)
	list(owner.Token, false, 0, 0)
	remove(peer.Token, first)
	postTo(peer.Token, id, "")
	remove(owner.Token, id)
	list(owner.Token, false, 0, 0)
	if _, err := a.db.Exec("INSERT INTO notifications(user_id,kind,task_id,message) VALUES(?1,'assignment','a','first'),(?1,'assignment','b','second')", owner.User.ID); err != nil {
		t.Fatal(err)
	}
	result := expect[inbox](t, api(h, "GET", "/api/notifications?summary=1", owner.Token, nil), 200)
	if result.AssignmentCount != 2 || len(result.Items) != 1 || result.Items[0].TaskID != "b" {
		t.Fatal(result)
	}
}
