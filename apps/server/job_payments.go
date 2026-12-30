package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// Payments are an offline ledger. The server records reports from two
// independent actors. It never initiates a transfer or asks for account data.
type jobSettlement struct {
	Status         string `json:"status"`
	TotalCount     int    `json:"totalCount"`
	ConfirmedCount int    `json:"confirmedCount"`
	RecordedFen    int64  `json:"recordedFen"`
	ConfirmedFen   int64  `json:"confirmedFen"`
}

type jobPayout struct {
	UserID    string          `json:"userId"`
	Username  string          `json:"username"`
	AmountFen int64           `json:"amountFen"`
	Status    string          `json:"status"`
	History   []paymentRecord `json:"history"`
}

type paymentRecord struct {
	Attempt     int    `json:"attempt"`
	Method      string `json:"method"`
	PaidAt      string `json:"paidAt"`
	Note        string `json:"note,omitempty"`
	RecordedAt  string `json:"recordedAt"`
	Status      string `json:"status"`
	RespondedAt string `json:"respondedAt,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// Reject unrelated fields, in particular a payee ID on a member response.
// The logged-in identity is the only possible recipient for these requests.
type paymentRegistration struct {
	Revision  int    `json:"revision"`
	UserID    string `json:"userId"`
	AmountFen int64  `json:"amountFen"`
	Method    string `json:"method"`
	PaidAt    string `json:"paidAt"`
	Note      string `json:"note"`
}
type receiptResponse struct {
	Revision  int    `json:"revision"`
	Attempt   int    `json:"attempt"`
	AmountFen int64  `json:"amountFen"`
	Reason    string `json:"reason"`
}

func readJobCommand(w http.ResponseWriter, r *http.Request, action string, c *jobCommand) error {
	if strings.HasPrefix(action, "invite_") {
		return readInviteCommand(w, r, action, c)
	}
	switch action {
	case "record_payment":
		if err := decode(w, r, &c.payment); err != nil {
			return err
		}
		c.Revision = c.payment.Revision
	case "confirm_receipt", "dispute_payment":
		if err := decode(w, r, &c.receipt); err != nil {
			return err
		}
		c.Revision = c.receipt.Revision
	default:
		return decode(w, r, c)
	}
	return nil
}

func freezePayouts(ctx context.Context, tx *sql.Tx, j jobSummary) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team_payouts(job_id,version,user_id,amount_fen)
    SELECT job_id,version,user_id,amount_fen FROM accepted_team_shares WHERE job_id=? AND version=?`, j.ID, j.DeliveryCount)
	if err != nil {
		return err
	}
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount_fen),0) FROM team_payouts WHERE job_id=?`, j.ID).Scan(&total); err != nil {
		return err
	}
	if j.BudgetFen == nil || total != *j.BudgetFen {
		return conflict("验收版本的分配合计与预算不一致，无法完成验收。")
	}
	return nil
}

// Use only the latest attempt per person. In particular, disputed or replaced
// registrations never increase the total. This same query powers list and detail.
const settlementField = `CASE WHEN j.status='accepted' THEN
    (SELECT json_object(
      'status', CASE WHEN max(status='disputed') THEN 'disputed'
                     WHEN max(status='pending') THEN 'pending'
                     WHEN max(status='recorded') THEN 'recorded'
                     ELSE 'settled' END,
      'totalCount', count(*), 'confirmedCount', sum(status='confirmed'),
      'recordedFen', sum(CASE WHEN status IN ('recorded','confirmed') THEN amount_fen ELSE 0 END),
      'confirmedFen', sum(CASE WHEN status='confirmed' THEN amount_fen ELSE 0 END))
    FROM team_payout_progress WHERE job_id=j.id HAVING count(*)>0)
    END`

func payoutActions(ctx context.Context, q arQuery, j jobSummary, u user) ([]string, error) {
	actions := []string{}
	if j.Settlement == nil || j.Settlement.Status == "settled" {
		return actions, nil
	}
	if j.PublisherID == u.ID {
		if j.Settlement.Status == "pending" || j.Settlement.Status == "disputed" {
			actions = append(actions, "record_payment")
		}
		return actions, nil
	}
	var waiting bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM team_payout_progress WHERE job_id=? AND user_id=? AND status='recorded')`, j.ID, u.ID).Scan(&waiting)
	if waiting {
		actions = append(actions, "confirm_receipt", "dispute_payment")
	}
	return actions, err
}

func visiblePayouts(ctx context.Context, tx *sql.Tx, j jobSummary, u user) ([]jobPayout, error) {
	out := []jobPayout{}
	if j.Settlement == nil {
		return out, nil
	}
	// Do not grant other administrators or team leaders access to payment notes.
	rows, err := tx.QueryContext(ctx, `SELECT p.user_id,u.username,p.amount_fen,coalesce(t.attempt,0),
    coalesce(t.method,''),coalesce(t.paid_at,''),coalesce(t.note,''),coalesce(t.recorded_at,''),
    coalesce(r.status,'recorded'),coalesce(r.responded_at,''),coalesce(r.reason,'')
    FROM team_payouts p JOIN users u ON u.id=p.user_id
    LEFT JOIN team_payments t ON t.job_id=p.job_id AND t.user_id=p.user_id
    LEFT JOIN team_receipts r ON r.job_id=t.job_id AND r.user_id=t.user_id AND r.attempt=t.attempt
    WHERE p.job_id=? AND (? OR p.user_id=?) ORDER BY p.rowid,t.attempt`, j.ID, u.ID == j.PublisherID, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p jobPayout
		var v paymentRecord
		err = rows.Scan(&p.UserID, &p.Username, &p.AmountFen, &v.Attempt, &v.Method, &v.PaidAt, &v.Note, &v.RecordedAt, &v.Status, &v.RespondedAt, &v.Reason)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].UserID != p.UserID {
			p.History = []paymentRecord{}
			p.Status = "pending"
			out = append(out, p)
		}
		if v.Attempt > 0 {
			last := &out[len(out)-1]
			last.History = append(last.History, v)
			last.Status = v.Status
		}
	}
	return out, rows.Err()
}

// Authorize against the accepted roster and current attempt inside the same
// transaction as the job revision check, audit row and private notification.
func applyPayment(ctx context.Context, tx *sql.Tx, j jobSummary, u user, action string, c jobCommand) (string, error) {
	payee := u.ID
	if action == "record_payment" {
		if u.ID != j.PublisherID {
			return "", denied()
		}
		payee = c.payment.UserID
	}
	var amount int64
	var attempt int
	var status string
	err := tx.QueryRowContext(ctx, `SELECT amount_fen,attempt,status FROM team_payout_progress WHERE job_id=? AND user_id=?`, j.ID, payee).Scan(&amount, &attempt, &status)
	if err == sql.ErrNoRows {
		return "", bad("请选择验收版本中有应收金额的成员。")
	}
	if err != nil {
		return "", err
	}
	if action == "record_payment" {
		p := c.payment
		if status != "pending" && status != "disputed" {
			return "", conflict("该笔付款已登记，请勿重复登记。")
		}
		if p.AmountFen != amount {
			return "", bad("登记金额必须与已确认的分配金额一致。")
		}
		switch p.Method {
		case "bank", "wechat", "alipay", "cash", "other":
		default:
			return "", bad("请选择实际使用的线下付款方式。")
		}
		paid, err := time.Parse(time.RFC3339, p.PaidAt)
		if err != nil || paid.After(time.Now()) || paid.UTC().Year() < 1 {
			return "", bad("请填写真实的付款时间，不能晚于当前时间。")
		}
		p.Note = strings.TrimSpace(p.Note)
		if p.Note != "" && !jobText(&p.Note, 200) {
			return "", bad("付款备注最多 200 字。")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO team_payments(job_id,user_id,attempt,method,paid_at,note,recorded_at)
            VALUES(?,?,?,?,?,?,?)`, j.ID, payee, attempt+1, p.Method, paid.UTC().Format(time.RFC3339Nano), p.Note, j.UpdatedAt)
		if attempt > 0 {
			return "已更新线下付款登记，请核对到账情况", err
		}
		return "已登记线下付款，请核对到账情况", err
	}
	r := c.receipt
	if status != "recorded" || r.Attempt != attempt {
		return "", conflict("付款登记已变化，请刷新后再核对。")
	}
	result, message := "confirmed", "已确认收款"
	if action == "dispute_payment" {
		if !jobText(&r.Reason, 500) || r.AmountFen != 0 {
			return "", bad("请填写 1 至 500 字的异议说明。")
		}
		result, message = "disputed", "对付款登记提出异议，请核对后处理"
	} else if action != "confirm_receipt" || r.AmountFen != amount || r.Reason != "" {
		return "", bad("请核对当前应收金额，全额到账后再确认。")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO team_receipts(job_id,user_id,attempt,status,reason,responded_at)
        VALUES(?,?,?,?,?,?)`, j.ID, payee, attempt, result, r.Reason, j.UpdatedAt)
	return message, err
}

func notifyPayment(ctx context.Context, tx *sql.Tx, j jobSummary, u user, action string, c jobCommand, message string) error {
	recipient := j.PublisherID
	if action == "record_payment" {
		recipient = c.payment.UserID
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,job_id,organization_id)
        VALUES(?,'job',?,?,?)`, recipient, "「"+j.Title+"」"+u.Username+" "+message, j.ID, j.GroupID)
	return err
}
