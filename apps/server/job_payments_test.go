package main

import (
	"maps"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// These are wire views, deliberately independent of the persistence model.
type settlementView struct {
	Status                                                string
	TotalCount, ConfirmedCount, RecordedFen, ConfirmedFen int
}
type paymentAttemptView struct {
	Attempt                                                       int
	Method, PaidAt, Note, RecordedAt, Status, RespondedAt, Reason string
}
type payoutView struct {
	UserID, Username, Status string
	AmountFen                int
	History                  []paymentAttemptView
}
type paymentJobView struct {
	jobView
	Settlement *settlementView
	Payouts    []payoutView
}

func paymentFor(person loginResult, fen int, note string) jobPayload {
	return jobPayload{"userId": person.User.ID, "amountFen": fen, "method": "bank", "paidAt": time.Now().UTC().Format(time.RFC3339Nano), "note": note}
}

func (w *jobWorkspace) paymentDetail(t *testing.T, actor loginResult) paymentJobView {
	t.Helper()
	return expect[paymentJobView](t, api(w.h, "GET", w.path(), actor.Token, nil), 200)
}

func (j paymentJobView) checkTotals(t *testing.T, want settlementView) {
	t.Helper()
	if j.Status != "accepted" || j.Settlement == nil || *j.Settlement != want {
		t.Fatalf("status %s settlement %+v, want accepted %+v", j.Status, j.Settlement, want)
	}
}

func (j paymentJobView) payout(t *testing.T, person loginResult, amount int, status string) []paymentAttemptView {
	t.Helper()
	for _, p := range j.Payouts {
		if p.UserID == person.User.ID {
			if p.Username != person.User.Username || p.Status != status || p.AmountFen != amount {
				t.Fatalf("incorrect payout: %+v", p)
			}
			return p.History
		}
	}
	t.Fatalf("missing payout for %s", person.User.Username)
	return nil
}

// Each fixture has one job. Summaries must never include payment history.
func (w *jobWorkspace) checkSettlementScope(t *testing.T, actors ...loginResult) {
	t.Helper()
	for _, actor := range []loginResult{w.publisher, w.leader, w.member, w.admin, w.outsider} {
		list := expect[struct {
			Total int
			Items []paymentJobView
		}](t, api(w.h, "GET", "/api/jobs?scope=settlement", actor.Token, nil), 200)
		want := 0
		if slices.Contains(actors, actor) {
			want = 1
		}
		if list.Total != want || len(list.Items) != want {
			t.Fatalf("settlement scope %s: %d/%d, want %d", actor.User.Username, len(list.Items), list.Total, want)
		}
		if want == 1 {
			j := list.Items[0]
			if j.ID != w.job.ID || j.Settlement == nil || j.Settlement.Status == "settled" || len(j.Payouts) != 0 {
				t.Fatalf("bad summary: %+v", j)
			}
		}
	}
}

// Check the POST response as well as the later GET. The action result is
// returned to the caller, which is not necessarily the publisher.
func (w *jobWorkspace) paymentStep(t *testing.T, actor loginResult, action string, body jobPayload, recipient loginResult) paymentJobView {
	t.Helper()
	var previous int64
	if err := w.a.db.QueryRow("SELECT COALESCE(max(id),0) FROM notifications").Scan(&previous); err != nil {
		t.Fatal(err)
	}
	next := expect[paymentJobView](t, w.post(actor, action, body), 200)
	if next.ID != w.job.ID || next.Status != "accepted" || next.Revision <= w.job.Revision ||
		!reflect.DeepEqual(w.job.Deliveries, next.Deliveries) || !reflect.DeepEqual(w.job.Events, next.Events) {
		t.Fatalf("%s changed the accepted delivery or public timeline, or failed to advance the revision", action)
	}
	w.job = next.jobView
	if later := w.paymentDetail(t, actor); !reflect.DeepEqual(next, later) {
		t.Fatalf("%s response differs from caller's view", action)
	}
	var count int
	if err := w.a.db.QueryRow("SELECT count(*) FROM notifications WHERE id > ?", previous).Scan(&count); err != nil {
		t.Fatal(err)
	}
	notices := expect[struct{ Items []notification }](t, api(w.h, "GET", "/api/notifications", recipient.Token, nil), 200)
	if count != 1 || len(notices.Items) == 0 || notices.Items[0].ID <= previous || notices.Items[0].JobID != w.job.ID || notices.Items[0].Kind != "job" {
		t.Fatalf("%s must notify only %s", action, recipient.User.Username)
	}
	return next
}

func (w *jobWorkspace) firstTeamDelivery(t *testing.T) {
	t.Helper()
	w.step(t, w.leader, "contribute", jobProof("页面演示"), "working")
	w.step(t, w.member, "contribute", jobProof("接口测试"), "working")
	w.step(t, w.leader, "deliver", jobRevision(testCommit), "submitted")
}

func TestJobPaymentOnlyAfterFinalAcceptance(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	noPayment := func() {
		t.Helper()
		j := w.paymentDetail(t, w.publisher)
		if j.Settlement != nil || len(j.Payouts) > 0 || slices.Contains(j.Actions, "record_payment") {
			t.Fatal("payouts exist before acceptance")
		}
		w.reject(t, w.publisher, "record_payment", paymentFor(w.leader, 7501, ""), 403, 409)
		w.checkSettlementScope(t)
	}
	noPayment()
	w.firstTeamDelivery(t)
	noPayment()
	w.step(t, w.publisher, "review", jobAssessment(1, false), "changes_requested")
	noPayment()
	w.step(t, w.member, "contribute", jobProof("修订版测试"), "changes_requested")
	w.step(t, w.leader, "deliver", jobRevision(strings.Repeat("a", 40)), "submitted")
	noPayment()
	w.step(t, w.publisher, "review", jobAssessment(2, true), "accepted")
	// A later change to the live organization must not reassign anyone's share.
	expect[any](t, api(w.h, "PUT", "/api/organizations/"+w.group.ID+"/members/"+w.leader.User.ID, w.publisher.Token, jobPayload{"role": "member", "duty": "下一项目职责"}), 204)
	j := w.paymentDetail(t, w.publisher)
	j.checkTotals(t, settlementView{"pending", 2, 0, 0, 0})
	if len(j.Deliveries) != 2 || j.Deliveries[1].Review == nil || j.Deliveries[1].Review.Decision != "accepted" || len(j.Payouts) != 2 {
		t.Fatal("wrong final version or payout count")
	}
	for _, p := range j.Payouts {
		if !slices.ContainsFunc(j.Deliveries[1].Members, func(m jobMemberView) bool { return m.UserID == p.UserID && m.ShareFen == p.AmountFen }) || p.Status != "pending" || len(p.History) > 0 {
			t.Fatalf("payout not frozen to the accepted allocation: %+v", p)
		}
	}
	w.checkSettlementScope(t, w.publisher, w.leader, w.member)
}

func TestJobPaymentValidationAndPermissions(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	record := paymentFor(w.member, 7500, "")
	if !slices.Equal(w.job.Actions, []string{"record_payment"}) {
		t.Fatalf("publisher actions after approval: %v", w.job.Actions)
	}
	for _, actor := range []loginResult{w.member, w.leader, w.admin, w.outsider} {
		w.reject(t, actor, "record_payment", record, 403)
	}
	for _, override := range []jobPayload{
		{"amountFen": 7501}, {"amountFen": -1}, {"amountFen": 0}, {"amountFen": 7500.5}, {"amountFen": nil},
		{"method": "token"}, {"method": ""}, {"paidAt": "today"}, {"paidAt": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)},
		{"note": strings.Repeat("注", 201)}, {"userId": w.outsider.User.ID}, {"userId": w.publisher.User.ID},
	} {
		body := maps.Clone(record)
		maps.Copy(body, override)
		w.reject(t, w.publisher, "record_payment", body, 400)
	}
	before := w.job.Revision
	w.paymentStep(t, w.publisher, "record_payment", record, w.member)
	actions := w.paymentDetail(t, w.member).Actions
	if len(actions) != 2 || !slices.Contains(actions, "confirm_receipt") || !slices.Contains(actions, "dispute_payment") {
		t.Fatalf("payee actions after registration: %v", actions)
	}
	if len(w.paymentDetail(t, w.leader).Actions) != 0 || len(w.paymentDetail(t, w.admin).Actions) != 0 {
		t.Fatal("other viewers should not see another person's receipt actions")
	}
	stale := maps.Clone(record)
	stale["revision"] = before
	w.reject(t, w.publisher, "record_payment", stale, 409)
	w.reject(t, w.publisher, "record_payment", record, 403, 409)
	confirm := jobPayload{"amountFen": 7500, "attempt": 1}
	for _, actor := range []loginResult{w.publisher, w.leader, w.admin, w.outsider} {
		w.reject(t, actor, "confirm_receipt", confirm, 403)
		w.reject(t, actor, "dispute_payment", jobPayload{"attempt": 1, "reason": "不能代他人提出异议"}, 403)
	}
	w.reject(t, w.member, "confirm_receipt", jobPayload{"attempt": 1, "amountFen": 7500, "userId": w.leader.User.ID}, 400)
	w.reject(t, w.member, "dispute_payment", jobPayload{"attempt": 1, "reason": "冒名异议", "userId": w.leader.User.ID}, 400)
	w.reject(t, w.member, "confirm_receipt", jobPayload{"attempt": 1, "amountFen": 7501}, 400)
	w.reject(t, w.member, "confirm_receipt", jobPayload{"attempt": 2, "amountFen": 7500}, 409)
	for _, reason := range []string{"  ", strings.Repeat("字", 501)} {
		w.reject(t, w.member, "dispute_payment", jobPayload{"attempt": 1, "reason": reason}, 400)
	}
	// Retried requests, including simultaneous requests from two tabs, record just one response.
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- w.post(w.member, "confirm_receipt", confirm) }()
	}
	codes := []int{(<-responses).Code, (<-responses).Code}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatalf("competing receipts: %v", codes)
	}
	j := w.paymentDetail(t, w.member)
	j.checkTotals(t, settlementView{"pending", 2, 1, 7500, 7500})
	if len(j.payout(t, w.member, 7500, "confirmed")) != 1 {
		t.Fatal("duplicate payment history")
	}
	w.job = j.jobView
	w.reject(t, w.member, "confirm_receipt", confirm, 403, 409)
	w.reject(t, w.member, "dispute_payment", jobPayload{"attempt": 1, "reason": "已确认的收款不能改写"}, 403, 409)
}

func TestJobPaymentDisputeCorrectionAndSettlement(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	const firstNote = "第一笔组长专属备注"
	const secondNote = "重新登记的组长专属备注"
	const reason = "组长异议只供本人和发布人核实"
	const memberNote = "组员个人备注"
	leaderPayment := paymentFor(w.leader, 7501, firstNote)
	p := w.paymentStep(t, w.publisher, "record_payment", leaderPayment, w.leader)
	p.checkTotals(t, settlementView{"pending", 2, 0, 7501, 0})
	p = w.paymentStep(t, w.publisher, "record_payment", paymentFor(w.member, 7500, memberNote), w.member)
	p.checkTotals(t, settlementView{"recorded", 2, 0, 15001, 0})
	own := w.paymentStep(t, w.leader, "dispute_payment", jobPayload{"attempt": 1, "reason": reason}, w.publisher)
	own.checkTotals(t, settlementView{"disputed", 2, 0, 7500, 0})
	history := own.payout(t, w.leader, 7501, "disputed")
	if len(own.Payouts) != 1 || len(history) != 1 || len(own.Actions) > 0 {
		t.Fatal("a disputed payout must show only my first attempt and wait for a correction")
	}
	old := history[0]
	if old.Status != "disputed" || old.Attempt != 1 || old.Method != "bank" || old.Note != firstNote || old.Reason != reason || old.RespondedAt == "" || old.RecordedAt == "" || old.PaidAt == "" {
		t.Fatalf("invalid dispute: %+v", old)
	}
	w.checkSettlementScope(t, w.publisher, w.member, w.leader)
	oldConfirm := jobPayload{"attempt": 1, "amountFen": 7501}
	w.reject(t, w.leader, "confirm_receipt", oldConfirm, 403, 409)
	w.reject(t, w.leader, "dispute_payment", jobPayload{"attempt": 1, "reason": "试图重写"}, 403, 409)
	correction := paymentFor(w.leader, 7501, secondNote)
	correction["method"] = "wechat"
	p = w.paymentStep(t, w.publisher, "record_payment", correction, w.leader)
	p.checkTotals(t, settlementView{"recorded", 2, 0, 15001, 0})
	// A fresh job revision is insufficient if the receipt refers to a superseded attempt.
	w.reject(t, w.leader, "confirm_receipt", oldConfirm, 409)
	w.reject(t, w.leader, "dispute_payment", jobPayload{"attempt": 1, "reason": "旧轮次"}, 409)
	own = w.paymentStep(t, w.leader, "confirm_receipt", jobPayload{"attempt": 2, "amountFen": 7501}, w.publisher)
	own.checkTotals(t, settlementView{"recorded", 2, 1, 15001, 7501})
	w.checkSettlementScope(t, w.publisher, w.member)
	own = w.paymentStep(t, w.member, "confirm_receipt", jobPayload{"attempt": 1, "amountFen": 7500}, w.publisher)
	own.checkTotals(t, settlementView{"settled", 2, 2, 15001, 15001})
	w.checkSettlementScope(t)
	p = w.paymentDetail(t, w.publisher)
	p.checkTotals(t, settlementView{"settled", 2, 2, 15001, 15001})
	history = p.payout(t, w.leader, 7501, "confirmed")
	other := p.payout(t, w.member, 7500, "confirmed")
	if len(p.Payouts) != 2 || len(history) != 2 || history[0] != old || history[1].Attempt != 2 || history[1].Method != "wechat" ||
		history[1].Status != "confirmed" || history[1].Note != secondNote || history[1].RespondedAt == "" || history[1].Reason != "" ||
		len(other) != 1 || other[0].Status != "confirmed" || other[0].Note != memberNote {
		t.Fatalf("incorrect payment history after correction: %+v", p.Payouts)
	}
	w.reject(t, w.publisher, "record_payment", correction, 403, 409)
	w.reject(t, w.member, "confirm_receipt", jobPayload{"attempt": 1, "amountFen": 7500}, 403, 409)
	for _, actor := range []loginResult{w.leader, w.member, w.admin} {
		view := w.paymentDetail(t, actor)
		if len(view.Actions) > 0 {
			t.Fatal("settled payment still actionable")
		}
		if actor == w.admin {
			if len(view.Payouts) != 0 {
				t.Fatal("non-publishing administrator saw private details")
			}
		} else if len(view.Payouts) != 1 || view.Payouts[0].UserID != actor.User.ID {
			t.Fatal("participant saw someone else's payout")
		}
	}
	// Look for private text even in extra fields omitted by the test DTOs.
	for _, actor := range []loginResult{w.publisher, w.leader, w.member, w.admin} {
		for _, path := range []string{w.path(), "/api/jobs", "/api/notifications?limit=100", "/api/admin/audit?limit=100"} {
			if path == "/api/admin/audit?limit=100" && actor != w.admin {
				continue
			}
			res := api(w.h, "GET", path, actor.Token, nil)
			if res.Code != 200 {
				t.Fatalf("%s: HTTP %d", path, res.Code)
			}
			for _, text := range []string{firstNote, secondNote, memberNote, reason} {
				authorized := path == w.path() && (actor == w.publisher || actor == w.member && text == memberNote || actor == w.leader && text != memberNote)
				if strings.Contains(res.Body.String(), text) != authorized {
					t.Fatalf("unexpected visibility of %q on %s for %s", text, path, actor.User.Username)
				}
			}
		}
	}
}

func TestJobPaymentPracticeAndZeroShare(t *testing.T) {
	for _, fen := range []int{0, 15001} {
		t.Run(map[int]string{0: "practice", 15001: "one payee"}[fen], func(t *testing.T) {
			w := setupJobWorkspace(t)
			terms := bookJob()
			terms["budgetFen"] = fen
			w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, terms), 201)
			w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
			duties := w.duties()
			duties[0]["shareFen"], duties[1]["shareFen"] = 0, fen
			w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
			w.step(t, w.member, "confirm", nil, "planning")
			w.step(t, w.leader, "confirm", nil, "working")
			w.firstTeamDelivery(t)
			w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
			j := w.paymentDetail(t, w.publisher)
			if len(w.paymentDetail(t, w.leader).Payouts) != 0 {
				t.Fatal("zero share received a payout")
			}
			w.reject(t, w.publisher, "record_payment", paymentFor(w.leader, 0, ""), 400, 403, 409)
			if fen == 0 {
				if j.Settlement != nil || len(j.Payouts) != 0 || slices.Contains(j.Actions, "record_payment") {
					t.Fatal("practice created payment obligations")
				}
				w.checkSettlementScope(t)
				return
			}
			j.checkTotals(t, settlementView{"pending", 1, 0, 0, 0})
			if len(j.Payouts) != 1 || j.Payouts[0].UserID != w.member.User.ID {
				t.Fatal("wrong payee")
			}
			w.checkSettlementScope(t, w.publisher, w.member)
			w.paymentStep(t, w.publisher, "record_payment", paymentFor(w.member, fen, ""), w.member)
			w.paymentStep(t, w.member, "confirm_receipt", jobPayload{"attempt": 1, "amountFen": fen}, w.publisher).checkTotals(t, settlementView{"settled", 1, 1, fen, fen})
			w.checkSettlementScope(t)
		})
	}
}
