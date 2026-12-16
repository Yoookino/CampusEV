package db

import (
	"database/sql"
	"fmt"
)

func EnsureV5(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS ev_schema_flag (
			k VARCHAR(32) PRIMARY KEY,
			v VARCHAR(64) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS ev_swap_cabinet (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			cabinet_no VARCHAR(32) NOT NULL,
			name VARCHAR(128) NOT NULL,
			campus_id BIGINT NOT NULL DEFAULT 1,
			station_id BIGINT NULL,
			address VARCHAR(256) NOT NULL DEFAULT '',
			longitude DECIMAL(10,6) NOT NULL DEFAULT 0,
			latitude DECIMAL(10,6) NOT NULL DEFAULT 0,
			status TINYINT NOT NULL DEFAULT 1,
			create_time DATETIME NOT NULL,
			UNIQUE KEY uk_cabinet_no (cabinet_no),
			KEY idx_campus (campus_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS ev_brake_rating (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			car_id BIGINT NOT NULL,
			ride_id BIGINT NOT NULL,
			score TINYINT NOT NULL,
			comment VARCHAR(255) NOT NULL DEFAULT '',
			create_time DATETIME NOT NULL,
			UNIQUE KEY uk_ride (ride_id),
			KEY idx_car (car_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	alters := [][3]string{
		{"ev_station", "covered", "TINYINT NOT NULL DEFAULT 0"},
		{"ev_vehicle", "health_score", "INT NOT NULL DEFAULT 80"},
		{"ev_vehicle", "health_label", "VARCHAR(16) NOT NULL DEFAULT '良好'"},
		{"ev_vehicle", "brake_score", "INT NOT NULL DEFAULT 80"},
		{"ev_vehicle", "battery_soc", "INT NOT NULL DEFAULT 80"},
		{"ev_battery", "health", "INT NOT NULL DEFAULT 100"},
		{"ev_battery", "cabinet_id", "BIGINT NULL"},
		{"ev_battery_swap", "cabinet_id", "BIGINT NULL"},
		{"ev_battery_swap", "amount", "DECIMAL(10,2) NOT NULL DEFAULT 0"},
		{"ev_battery_swap", "payment_method", "VARCHAR(32) NOT NULL DEFAULT ''"},
		{"ev_battery_swap", "status", "TINYINT NOT NULL DEFAULT 1"},
		{"ev_maintenance_appointment", "plan_id", "BIGINT NULL"},
		{"ev_maintenance_appointment", "payment_method", "VARCHAR(32) NOT NULL DEFAULT ''"},
		{"ev_maintenance_appointment", "payment_time", "DATETIME NULL"},
		{"ev_maintenance_appointment", "repair_note", "VARCHAR(255) NOT NULL DEFAULT ''"},
	}
	for _, a := range alters {
		if err := addColumnIfMissing(db, a[0], a[1], a[2]); err != nil {
			return err
		}
	}
	return migrateMaintStatusV5(db)
}

func addColumnIfMissing(db *sql.DB, table, column, def string) error {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?`, table, column).Scan(&n)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, def))
	return err
}

func migrateMaintStatusV5(db *sql.DB) error {
	var v string
	err := db.QueryRow(`SELECT v FROM ev_schema_flag WHERE k='maint_status_v5'`).Scan(&v)
	if err == nil && v == "1" {
		return nil
	}
	_, _ = db.Exec(`UPDATE ev_maintenance_appointment SET status=4 WHERE status=3`)
	_, _ = db.Exec(`UPDATE ev_maintenance_appointment SET status=3 WHERE status=2`)
	_, _ = db.Exec(`UPDATE ev_maintenance_appointment SET status=2 WHERE status=0 AND total_price>0`)
	_, err = db.Exec(`INSERT INTO ev_schema_flag (k,v) VALUES ('maint_status_v5','1') ON DUPLICATE KEY UPDATE v='1'`)
	return err
}
