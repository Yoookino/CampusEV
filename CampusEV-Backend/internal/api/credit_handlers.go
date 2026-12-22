package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/bson"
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
	docs, err := a.DB.Find("ev_credit_log", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		typ := int(store.Int64(doc, "type"))
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "changeAmount": store.Int64(doc, "change_amount"),
			"beforeScore": store.Int64(doc, "before_score"), "afterScore": store.Int64(doc, "after_score"),
			"type": typ, "typeLabel": labels.CreditLogType(typ), "reason": store.Str(doc, "reason"),
			"createTime": fmtDocTime(doc, "create_time"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) CreditRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	docs, err := a.DB.Find("ev_credit_rule", bson.M{"enabled": 1}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		cat := int(store.Int64(doc, "category"))
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "code": store.Str(doc, "code"), "name": store.Str(doc, "name"),
			"category": cat, "categoryLabel": labels.CreditCategory(cat),
			"points": store.Int64(doc, "points"), "description": store.Str(doc, "description"),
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
	docs, err := a.DB.Find("ev_learning_video", bson.M{"enabled": 1}, bson.D{{Key: "sort", Value: 1}, {Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		id := store.Int64(doc, "id")
		list = append(list, map[string]any{
			"id": id, "title": store.Str(doc, "title"), "description": store.Str(doc, "description"),
			"durationSec": store.Int64(doc, "duration_sec"), "points": store.Int64(doc, "points"), "cover": store.Str(doc, "cover"),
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
	video, found := a.one("ev_learning_video", bson.M{"id": body.VideoID, "enabled": 1})
	if !found {
		response.BizErr(w, "视频不存在")
		return
	}
	title := store.Str(video, "title")
	vpts := int(store.Int64(video, "points"))
	result, err := biz.CompleteLearning(a.DB, uid, body.VideoID, title, vpts)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "", map[string]any{"points": result.Points, "score": result.Score, "todayLearnPoints": result.TodayLearnPoints, "monthLearnPoints": result.MonthLearnPoints})
}
