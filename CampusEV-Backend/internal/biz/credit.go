package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func EnsureCreditAccount(db *store.DB, uid int64) (score int, err error) {
	now := time.Now().In(time.Local)
	year := CurrentAcademicYear(now)
	doc, err := db.FindOne("ev_credit_account", bson.M{"user_id": uid})
	if err == store.ErrNoDocuments {
		err = db.Insert("ev_credit_account", bson.M{"_id": uid, "user_id": uid, "score": 100, "academic_year": year, "updated_at": timefmt.Now()})
		return 100, err
	}
	if err != nil {
		return
	}
	score = int(store.Int64(doc, "score"))
	ay := store.Str(doc, "academic_year")
	if ay != year {
		before := score
		score = 100
		_, _ = db.Set("ev_credit_account", bson.M{"user_id": uid}, bson.M{"score": 100, "academic_year": year, "updated_at": timefmt.Now()})
		_, _ = db.InsertAuto("ev_credit_log", "id", bson.M{
			"user_id": uid, "change_amount": score - before, "before_score": before, "after_score": score,
			"type": 3, "reason": "新学年学分重置", "operator": "系统", "create_time": timefmt.Now(),
		})
	}
	return score, nil
}

func CreditStatus(score int) (status, statusLabel string) {
	if score < 40 {
		return "banned", "禁用"
	}
	if score < 60 {
		return "limited", "限速"
	}
	return "normal", "正常"
}

func LearnPointsTodayMonth(db *store.DB, uid int64, now time.Time) (today, month int, err error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	docs, err := db.Find("ev_learning_record", bson.M{"user_id": uid, "create_time": bson.M{"$gte": monthStart}}, nil, 0, 0)
	if err != nil {
		return 0, 0, err
	}
	for _, doc := range docs {
		p := int(store.Int64(doc, "points"))
		month += p
		if t, ok := store.TimeVal(doc, "create_time"); ok && !t.Before(dayStart) {
			today += p
		}
	}
	return
}

func VideoLearnedToday(db *store.DB, uid, videoID int64, now time.Time) bool {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	n, _ := db.Count("ev_learning_record", bson.M{"user_id": uid, "video_id": videoID, "create_time": bson.M{"$gte": dayStart}})
	return n > 0
}
