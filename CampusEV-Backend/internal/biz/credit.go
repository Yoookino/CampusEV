package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

var errCreditConflict = fmt.Errorf("credit-conflict")

func shanghaiNow() time.Time {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.Now().In(time.Local)
	}
	return time.Now().In(loc)
}

func creditScoreOf(doc bson.M) int {
	if store.Sub(doc, "credit") == nil {
		return 100
	}
	return int(store.SubInt(doc, "credit", "score"))
}

func EnsureCreditAccount(db *store.DB, uid int64) (score int, err error) {
	now := shanghaiNow()
	year := CurrentAcademicYear(now)
	doc, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return 0, err
	}
	if store.Sub(doc, "credit") == nil {
		n, e := db.SetIfMissing("sys_user", bson.M{"user_id": uid}, "credit", bson.M{
			"score": 100, "academic_year": year, "updated_at": timefmt.Now(),
		})
		if e != nil {
			return 0, e
		}
		if n > 0 {
			return 100, nil
		}
		doc, err = db.FindOne("sys_user", bson.M{"user_id": uid})
		if err != nil {
			return 0, err
		}
	}
	score = creditScoreOf(doc)
	ay := store.SubStr(doc, "credit", "academic_year")
	if ay == year {
		return score, nil
	}
	if err := resetAcademicYear(db, uid, year); err != nil {
		return 0, err
	}
	doc, err = db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return 0, err
	}
	return creditScoreOf(doc), nil
}

func resetAcademicYear(db *store.DB, uid int64, year string) error {
	return db.WithTxn(func(ctx mongo.SessionContext) error {
		doc, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
		if err != nil {
			return err
		}
		ay := store.SubStr(doc, "credit", "academic_year")
		if ay == year {
			return nil
		}
		before := creditScoreOf(doc)
		filter := bson.M{"user_id": uid, "credit.academic_year": ay}
		if ay == "" {
			filter = bson.M{"user_id": uid, "$or": bson.A{
				bson.M{"credit.academic_year": bson.M{"$exists": false}},
				bson.M{"credit.academic_year": ""},
				bson.M{"credit": bson.M{"$exists": false}},
			}}
		}
		n, err := db.SetCtx(ctx, "sys_user", filter, bson.M{
			"credit.score": 100, "credit.academic_year": year, "credit.updated_at": timefmt.Now(),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if err := hitGroup5Failpoint("after_reset_score"); err != nil {
			return err
		}
		if err := db.GuardUserRef(ctx, uid); err != nil {
			return err
		}
		_, err = db.InsertAutoCtx(ctx, "ev_credit_log", "id", bson.M{
			"user_id": uid, "change_amount": 100 - before, "before_score": before, "after_score": 100,
			"type": 3, "reason": "新学年学分重置", "operator": "系统", "create_time": timefmt.Now(),
		})
		if err != nil {
			return err
		}
		return hitGroup5Failpoint("after_reset_log")
	})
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
	return learnPointsTodayMonthCtx(db.Ctx(), db, uid, now)
}

func learnPointsTodayMonthCtx(ctx context.Context, db *store.DB, uid int64, now time.Time) (today, month int, err error) {
	loc := now.Location()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	docs, err := db.FindCtx(ctx, "ev_learning_record", bson.M{"user_id": uid, "create_time": bson.M{"$gte": monthStart}}, nil, 0, 0)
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

// LearningResult 是一次学习完成后的积分结果。
type LearningResult struct {
	Points           int
	Score            int
	TodayLearnPoints int
	MonthLearnPoints int
}

// CompleteLearning 在同一事务里按日/月/总分剩余额度加分，并写信用日志和学习记录。
// 同一视频当天再次完成不拒绝，仍按上限给分。
func CompleteLearning(db *store.DB, uid, videoID int64, title string, videoPoints int) (*LearningResult, error) {
	if _, err := EnsureCreditAccount(db, uid); err != nil {
		return nil, err
	}
	var out *LearningResult
	var bizErr error
	for attempt := 0; attempt < 8; attempt++ {
		out = nil
		bizErr = nil
		err := db.WithTxn(func(ctx mongo.SessionContext) error {
			now := shanghaiNow()
			user, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
			if err != nil {
				return err
			}
			score := creditScoreOf(user)
			today, month, err := learnPointsTodayMonthCtx(ctx, db, uid, now)
			if err != nil {
				return err
			}
			if today >= 5 {
				bizErr = fmt.Errorf("今日学习积分已达上限（5分）")
				return bizErr
			}
			if month >= 20 {
				bizErr = fmt.Errorf("本月学习积分已达上限（20分）")
				return bizErr
			}
			gain := videoPoints
			if room := 5 - today; gain > room {
				gain = room
			}
			if room := 20 - month; gain > room {
				gain = room
			}
			if room := 100 - score; gain > room {
				gain = room
			}
			if gain <= 0 {
				bizErr = fmt.Errorf("当前无需加分")
				return bizErr
			}
			after := score + gain
			n, err := db.SetCtx(ctx, "sys_user", bson.M{"user_id": uid, "credit.score": score}, bson.M{
				"credit.score": after, "credit.updated_at": timefmt.Now(),
			})
			if err != nil {
				return err
			}
			if n == 0 {
				return errCreditConflict
			}
			if err := hitGroup5Failpoint("after_learn_score"); err != nil {
				return err
			}
			if err := db.GuardUserRef(ctx, uid); err != nil {
				return err
			}
			_, err = db.InsertAutoCtx(ctx, "ev_credit_log", "id", bson.M{
				"user_id": uid, "change_amount": gain, "before_score": score, "after_score": after,
				"type": 2, "reason": "完成学习：" + title, "create_time": timefmt.Now(),
			})
			if err != nil {
				return err
			}
			if err := hitGroup5Failpoint("after_learn_log"); err != nil {
				return err
			}
			_, err = db.InsertAutoCtx(ctx, "ev_learning_record", "id", bson.M{
				"user_id": uid, "video_id": videoID, "points": gain, "create_time": now,
			})
			if err != nil {
				return err
			}
			if err := hitGroup5Failpoint("after_learn_record"); err != nil {
				return err
			}
			out = &LearningResult{Points: gain, Score: after, TodayLearnPoints: today + gain, MonthLearnPoints: month + gain}
			return nil
		})
		if err == errCreditConflict {
			continue
		}
		if bizErr != nil {
			return nil, bizErr
		}
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, fmt.Errorf("学习积分更新冲突，请重试")
}

// DeductCredit 按读到的旧分数扣减，最低为 0，并与信用日志同一事务。
func DeductCredit(db *store.DB, uid int64, pts int64, reason, operator string) error {
	if pts < 0 {
		return fmt.Errorf("扣分不能为负数")
	}
	if _, err := EnsureCreditAccount(db, uid); err != nil {
		return err
	}
	for attempt := 0; attempt < 8; attempt++ {
		err := db.WithTxn(func(ctx mongo.SessionContext) error {
			user, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
			if err != nil {
				return err
			}
			before := int64(creditScoreOf(user))
			after := before - pts
			if after < 0 {
				after = 0
			}
			n, err := db.SetCtx(ctx, "sys_user", bson.M{"user_id": uid, "credit.score": before}, bson.M{
				"credit.score": after, "credit.updated_at": timefmt.Now(),
			})
			if err != nil {
				return err
			}
			if n == 0 {
				return errCreditConflict
			}
			if err := hitGroup5Failpoint("after_deduct_score"); err != nil {
				return err
			}
			if err := db.GuardUserRef(ctx, uid); err != nil {
				return err
			}
			_, err = db.InsertAutoCtx(ctx, "ev_credit_log", "id", bson.M{
				"user_id": uid, "change_amount": after - before, "before_score": before, "after_score": after,
				"type": 1, "reason": reason, "operator": operator, "create_time": timefmt.Now(),
			})
			if err != nil {
				return err
			}
			return hitGroup5Failpoint("after_deduct_log")
		})
		if err == errCreditConflict {
			continue
		}
		return err
	}
	return fmt.Errorf("扣分冲突，请重试")
}
