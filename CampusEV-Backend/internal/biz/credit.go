package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"time"
)

func EnsureCreditAccount(db *sql.DB, uid int64) (score int, err error) {
	now := time.Now().In(time.Local)
	year := CurrentAcademicYear(now)
	var ay string
	err = db.QueryRow(`SELECT score, academic_year FROM ev_credit_account WHERE user_id=?`, uid).Scan(&score, &ay)
	if err == sql.ErrNoRows {
		_, err = db.Exec(`INSERT INTO ev_credit_account (user_id,score,academic_year,updated_at) VALUES (?,100,?,?)`, uid, year, timefmt.Now())
		return 100, err
	}
	if err != nil {
		return
	}
	if ay != year {
		before := score
		score = 100
		_, _ = db.Exec(`UPDATE ev_credit_account SET score=100, academic_year=?, updated_at=? WHERE user_id=?`, year, timefmt.Now(), uid)
		_, _ = db.Exec(`INSERT INTO ev_credit_log (user_id,change_amount,before_score,after_score,type,reason,operator,create_time) VALUES (?,?,?,?,3,'新学年学分重置','系统',?)`,
			uid, score-before, before, score, timefmt.Now())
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

func LearnPointsTodayMonth(db *sql.DB, uid int64, now time.Time) (today, month int, err error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	_ = db.QueryRow(`SELECT COALESCE(SUM(points),0) FROM ev_learning_record WHERE user_id=? AND create_time>=?`, uid, dayStart).Scan(&today)
	_ = db.QueryRow(`SELECT COALESCE(SUM(points),0) FROM ev_learning_record WHERE user_id=? AND create_time>=?`, uid, monthStart).Scan(&month)
	return
}

func VideoLearnedToday(db *sql.DB, uid, videoID int64, now time.Time) bool {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_learning_record WHERE user_id=? AND video_id=? AND create_time>=?`, uid, videoID, dayStart).Scan(&n)
	return n > 0
}