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

func (a *API) CreditMe(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now().In(time.Local)
	score, _ := biz.EnsureCreditAccount(a.DB, uid)
	st, stLabel := biz.CreditStatus(score)
	today, month, _ := biz.LearnPointsTodayMonth(a.DB, uid, now)
	year := biz.CurrentAcademicYear(now)
	response.OK(w, "", map[string]any{
		"score": score, "status": st, "statusLabel": stLabel, "academicYear": year,
		"todayLearnPoints": today, "monthLearnPoints": month,
		"dailyLimit": 5, "monthlyLimit": 20, "nextResetDate": biz.NextResetDate(now),
	})
}

func (a *API) CreditLogs(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT id,change_amount,before_score,after_score,type,reason,create_time FROM ev_credit_log WHERE user_id=? ORDER BY id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var chg, before, after, typ int
		var reason string
		var ct time.Time
		_ = rows.Scan(&id, &chg, &before, &after, &typ, &reason, &ct)
		list = append(list, map[string]any{
			"id": id, "changeAmount": chg, "beforeScore": before, "afterScore": after,
			"type": typ, "typeLabel": labels.CreditLogType(typ), "reason": reason, "createTime": timefmt.Format(ct),
		})
	}
	response.OK(w, "", list)
}

func (a *API) CreditRules(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = uid
	rows, err := a.DB.Query(`SELECT id,code,name,category,points,description FROM ev_credit_rule WHERE enabled=1 ORDER BY id`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var cat, pts int
		var code, name, desc string
		_ = rows.Scan(&id, &code, &name, &cat, &pts, &desc)
		list = append(list, map[string]any{
			"id": id, "code": code, "name": name, "category": cat, "categoryLabel": labels.CreditCategory(cat),
			"points": pts, "description": desc,
		})
	}
	response.OK(w, "", list)
}

func (a *API) CreditLearningVideos(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now().In(time.Local)
	rows, err := a.DB.Query(`SELECT id,title,description,duration_sec,points,cover FROM ev_learning_video WHERE enabled=1 ORDER BY sort, id`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var dur, pts int
		var title, desc, cover string
		_ = rows.Scan(&id, &title, &desc, &dur, &pts, &cover)
		list = append(list, map[string]any{
			"id": id, "title": title, "description": desc, "durationSec": dur, "points": pts, "cover": cover,
			"learnedToday": biz.VideoLearnedToday(a.DB, uid, id, now),
		})
	}
	response.OK(w, "", list)
}

func (a *API) CreditLearningComplete(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		VideoID int64 `json:"videoId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.VideoID == 0 {
		response.BizErr(w, "参数错误")
		return
	}
	now := time.Now().In(time.Local)
	var title string
	var vpts int
	err := a.DB.QueryRow(`SELECT title, points FROM ev_learning_video WHERE id=? AND enabled=1`, body.VideoID).Scan(&title, &vpts)
	if err != nil {
		response.BizErr(w, "视频不存在")
		return
	}
	score, _ := biz.EnsureCreditAccount(a.DB, uid)
	today, month, _ := biz.LearnPointsTodayMonth(a.DB, uid, now)
	if today >= 5 {
		response.BizErr(w, "今日学习积分已达上限（5分）")
		return
	}
	if month >= 20 {
		response.BizErr(w, "本月学习积分已达上限（20分）")
		return
	}
	roomToday := 5 - today
	roomMonth := 20 - month
	roomScore := 100 - score
	gain := vpts
	if gain > roomToday {
		gain = roomToday
	}
	if gain > roomMonth {
		gain = roomMonth
	}
	if gain > roomScore {
		gain = roomScore
	}
	if gain <= 0 {
		response.BizErr(w, "当前无需加分")
		return
	}
	after := score + gain
	_, _ = a.DB.Exec(`UPDATE ev_credit_account SET score=?, updated_at=? WHERE user_id=?`, after, timefmt.Now(), uid)
	_, _ = a.DB.Exec(`INSERT INTO ev_credit_log (user_id,change_amount,before_score,after_score,type,reason,create_time) VALUES (?,?,?,?,2,?,?)`,
		uid, gain, score, after, "完成学习："+title, timefmt.Now())
	_, _ = a.DB.Exec(`INSERT INTO ev_learning_record (user_id,video_id,points,create_time) VALUES (?,?,?,?)`, uid, body.VideoID, gain, now)
	today += gain
	month += gain
	response.OK(w, "", map[string]any{"points": gain, "score": after, "todayLearnPoints": today, "monthLearnPoints": month})
}