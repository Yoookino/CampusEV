package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"

	"go.mongodb.org/mongo-driver/bson"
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
	docs, err := a.DB.Find("ev_wallet_txn", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		tt := int(store.Int64(doc, "txn_type"))
		ch := store.Str(doc, "channel")
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "txnNo": store.Str(doc, "txn_no"), "txnType": tt, "txnTypeLabel": labels.WalletTxnType(tt),
			"amount": store.Float(doc, "amount"), "balanceBefore": store.Float(doc, "balance_before"), "balanceAfter": store.Float(doc, "balance_after"),
			"channel": ch, "channelLabel": labels.WalletChannel(ch),
			"remark": store.Str(doc, "remark"), "createTime": fmtDocTime(doc, "create_time"),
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
		msg := "充值失败"
		if err.Error() == "支付处理中，请勿重复提交" {
			msg = err.Error()
		}
		response.BizErr(w, msg)
		return
	}
	response.OK(w, "", map[string]any{"balance": bal, "txnNo": txnNo})
}
