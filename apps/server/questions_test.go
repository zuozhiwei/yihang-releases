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
