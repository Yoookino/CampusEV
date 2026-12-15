package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"time"
)

func WalletBalance(db *sql.DB, uid int64) (float64, error) {
	var bal float64
	err := db.QueryRow(`SELECT balance FROM ev_wallet WHERE user_id=?`, uid).Scan(&bal)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return bal, err
}

func EnsureWallet(db *sql.DB, uid int64) error {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_wallet WHERE user_id=?`, uid).Scan(&n)
	if n > 0 {
		return nil
	}
	now := timefmt.Now()
	_, err := db.Exec(`INSERT INTO ev_wallet (user_id,balance,updated_at) VALUES (?,0,?)`, uid, now)
	return err
}

func WalletRecharge(db *sql.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	if err = EnsureWallet(db, uid); err != nil {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	var before float64
	if err = tx.QueryRow(`SELECT balance FROM ev_wallet WHERE user_id=? FOR UPDATE`, uid).Scan(&before); err != nil {
		return
	}
	after := Round2(before + amount)
	now := time.Now().In(time.Local)
	txnNo = fmt.Sprintf("WR%d%d", uid, now.UnixNano())
	_, err = tx.Exec(`INSERT INTO ev_wallet_txn (txn_no,user_id,txn_type,amount,balance_before,balance_after,channel,ref_type,remark,create_time) VALUES (?,?,1,?,?,?,?,?,'余额充值',?)`,
		txnNo, uid, amount, before, after, channel, "", now)
	if err != nil {
		return
	}
	_, err = tx.Exec(`UPDATE ev_wallet SET balance=?, updated_at=? WHERE user_id=?`, after, now, uid)
	if err != nil {
		return
	}
	if err = tx.Commit(); err != nil {
		return
	}
	return after, txnNo, nil
}

// WalletDeduct 消费扣款，amount 为正数
func WalletDeduct(db *sql.DB, uid int64, amount float64, refType string, refID int64, remark string) error {
	if err := EnsureWallet(db, uid); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var before float64
	if err = tx.QueryRow(`SELECT balance FROM ev_wallet WHERE user_id=? FOR UPDATE`, uid).Scan(&before); err != nil {
		return err
	}
	if before < amount {
		return fmt.Errorf("余额不足")
	}
	after := Round2(before - amount)
	now := time.Now().In(time.Local)
	txnNo := fmt.Sprintf("WD%d%d", uid, now.UnixNano())
	neg := -amount
	_, err = tx.Exec(`INSERT INTO ev_wallet_txn (txn_no,user_id,txn_type,amount,balance_before,balance_after,channel,ref_type,ref_id,remark,create_time) VALUES (?,?,2,?,?,?,?,?,?,?,?)`,
		txnNo, uid, neg, before, after, "SYSTEM", refType, refID, remark, now)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE ev_wallet SET balance=?, updated_at=? WHERE user_id=?`, after, now, uid)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func WalletTotals(db *sql.DB, uid int64) (totalRecharge, totalSpend float64, err error) {
	_ = db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM ev_wallet_txn WHERE user_id=? AND txn_type=1`, uid).Scan(&totalRecharge)
	_ = db.QueryRow(`SELECT COALESCE(SUM(ABS(amount)),0) FROM ev_wallet_txn WHERE user_id=? AND txn_type=2`, uid).Scan(&totalSpend)
	return Round2(totalRecharge), Round2(totalSpend), nil
}