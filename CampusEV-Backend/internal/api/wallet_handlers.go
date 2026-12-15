package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"net/http"
	"time"
)

func (a *API) WalletGet(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.EnsureWallet(a.DB, uid)
	bal, _ := biz.WalletBalance(a.DB, uid)
	tr, ts, _ := biz.WalletTotals(a.DB, uid)
	response.OK(w, "", map[string]any{"balance": bal, "totalRecharge": tr, "totalSpend": ts})
}

func (a *API) WalletTransactions(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT id,txn_no,txn_type,amount,balance_before,balance_after,channel,remark,create_time FROM ev_wallet_txn WHERE user_id=? ORDER BY id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, tt int64
		var no, ch, remark string
		var amt, bb, ba float64
		var ct time.Time
		_ = rows.Scan(&id, &no, &tt, &amt, &bb, &ba, &ch, &remark, &ct)
		list = append(list, map[string]any{
			"id": id, "txnNo": no, "txnType": tt, "txnTypeLabel": labels.WalletTxnType(int(tt)),
			"amount": amt, "balanceBefore": bb, "balanceAfter": ba,
			"channel": ch, "channelLabel": labels.WalletChannel(ch),
			"remark": remark, "createTime": timefmt.Format(ct),
		})
	}
	response.OK(w, "", list)
}

func (a *API) WalletRecharge(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Amount  float64 `json:"amount"`
		Channel string  `json:"channel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if body.Amount <= 0 || body.Amount > 10000 {
		response.BizErr(w, "充值金额无效")
		return
	}
	ch := body.Channel
	if ch != "WECHAT" && ch != "ALIPAY" && ch != "CAMPUS_CARD" {
		response.BizErr(w, "支付渠道无效")
		return
	}
	bal, txnNo, err := biz.WalletRecharge(a.DB, uid, body.Amount, ch)
	if err != nil {
		response.BizErr(w, "充值失败")
		return
	}
	response.OK(w, "", map[string]any{"balance": bal, "txnNo": txnNo})
}