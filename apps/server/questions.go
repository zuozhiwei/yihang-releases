package main

import (
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"
)

type post struct {
	ID      int64  `json:"id"`
	Title   string `json:"title,omitempty"`
	Body    string `json:"body,omitempty"`
	Author  string `json:"author"`
	Created string `json:"created"`
	Mine    bool   `json:"mine"`
	Replies int    `json:"replies"`
}

func (a *app) questionRoutes(m *http.ServeMux) {
	route(m, "GET /api/questions", a.actorLimited("questions-read", 90, a.questions))
	route(m, "POST /api/questions", a.actorLimited("questions-write", 8, a.publishPost))
	route(m, "DELETE /api/questions/{id}", a.secured(a.deletePost))
}

func scanPost(s scanner) (post, error) {
	var p post
	err := s.Scan(&p.ID, &p.Title, &p.Body, &p.Author, &p.Created, &p.Mine, &p.Replies)
	return p, err
}

func (a *app) questions(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	ctx := r.Context()
	q := r.URL.Query()
	_, offset := pagination(r)
	const size = 12
	const source = " FROM questions p JOIN users u ON u.id=p.author "
	const full = "SELECT p.id,p.title,p.body,u.username,p.created_at,p.author=?,0" + source
	var question *post
	var query string
	args := []any{u.ID}
	if id := q.Get("parent"); id != "" {
		p, err := scanPost(a.db.QueryRowContext(ctx, full+" WHERE p.id=? AND p.parent IS NULL", u.ID, id))
		if err != nil {
			return databaseError(err)
		}
		question = &p
		query = full + " WHERE p.parent=? ORDER BY p.id DESC"
		args = append(args, p.ID)
	} else {
		// Only titles and counts travel over the wire until a question is opened.
		query = `SELECT p.id,p.title,'',u.username,p.created_at,p.author=?,
   (SELECT count(*) FROM questions r WHERE r.parent=p.id)` + source + " WHERE p.parent IS NULL"
		if term := strings.TrimSpace(q.Get("q")); term != "" {
			if utf8.RuneCountInString(term) > 80 {
				return bad("关键词过长。")
			}
			query += " AND instr(lower(p.title),lower(?))>0"
			args = append(args, term)
		}
		if q.Get("mine") == "1" {
			query += " AND p.author=?"
			args = append(args, u.ID)
		}
		query += " ORDER BY p.id DESC"
	}
	items, err := readRows(ctx, a.db, query+" LIMIT ? OFFSET ?", func(rows *sql.Rows) (post, error) { return scanPost(rows) }, append(args, size+1, offset)...)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"question": question, "items": items[:min(size, len(items))], "more": len(items) > size})
}

func (a *app) publishPost(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var in struct {
		Parent      int64
		Title, Body string
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := decode(w, r, &in); err != nil {
		return err
	}
	title, body := strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if (in.Parent == 0) != (title != "") || utf8.RuneCountInString(title) > 80 || body == "" || utf8.RuneCountInString(body) > 1000 {
		return bad("标题限 80 字，正文请填写 1 至 1000 字。")
	}
	ctx := r.Context()
	result, err := a.db.ExecContext(ctx, `INSERT INTO questions(parent,author,title,body)
 SELECT nullif(?,0),?,?,? WHERE ?=0 OR EXISTS(SELECT 1 FROM questions WHERE id=? AND parent IS NULL)`, in.Parent, u.ID, title, body, in.Parent, in.Parent)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return missing()
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]int64{"id": id})
}

func (a *app) deletePost(w http.ResponseWriter, r *http.Request, u user) error {
	result, err := a.db.ExecContext(r.Context(), "DELETE FROM questions WHERE id=? AND (author=? OR ?)", r.PathValue("id"), u.ID, u.Role == "admin")
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return missing()
	}
	return respond(w, 200, map[string]bool{"deleted": true})
}
