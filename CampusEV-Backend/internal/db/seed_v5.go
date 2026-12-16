package db

import (
	"database/sql"
	"fmt"
	"time"

	"campus-ev/internal/biz"
)

func seedV5(db *sql.DB) error {
	_, _ = db.Exec(`UPDATE ev_station SET covered=1 WHERE station_name LIKE '%东门%' OR station_name LIKE '%图书馆%' OR station_name LIKE '%教学楼%'`)

	var cabN int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_swap_cabinet`).Scan(&cabN)
	if cabN == 0 {
		now := time.Now()
		cabinets := []struct {
			no, name, addr string
			campus         int64
			stationName    string
			lon, lat       float64
		}{
			{"CAB-01", "东门换电柜", "福州市马尾区登龙路99号东门", 1, "阳光学院东门充电站", 119.449500, 26.005500},
			{"CAB-02", "图书馆换电柜", "福州市马尾区登龙路99号图书馆", 1, "图书馆充电站", 119.446500, 26.004500},
			{"CAB-03", "滨海教学楼换电柜", "福州市长乐区古槐镇金滨路999号", 2, "滨海教学楼充电站", 119.564500, 25.899500},
			{"CAB-04", "学生公寓换电柜", "福州市长乐区古槐镇学生公寓", 2, "学生公寓充电站", 119.562000, 25.897500},
		}
		for _, c := range cabinets {
			var sid sql.NullInt64
			_ = db.QueryRow(`SELECT station_id FROM ev_station WHERE station_name=? LIMIT 1`, c.stationName).Scan(&sid)
			_, err := db.Exec(`INSERT INTO ev_swap_cabinet (cabinet_no,name,campus_id,station_id,address,longitude,latitude,status,create_time) VALUES (?,?,?,?,?,?,?,1,?)`,
				c.no, c.name, c.campus, sid, c.addr, c.lon, c.lat, now)
			if err != nil {
				return err
			}
		}
	}

	rows, err := db.Query(`SELECT car_id, battery_capacity, campus_id FROM ev_vehicle`)
	if err != nil {
		return err
	}
	type car struct {
		id, campus int64
		cap        float64
	}
	cars := []car{}
	for rows.Next() {
		var c car
		_ = rows.Scan(&c.id, &c.cap, &c.campus)
		cars = append(cars, c)
	}
	_ = rows.Close()
	for i, c := range cars {
		var n int
		_ = db.QueryRow(`SELECT COUNT(*) FROM ev_battery WHERE vehicle_id=?`, c.id).Scan(&n)
		if n == 0 {
			soc := 28 + (i*7)%70
			_, err := db.Exec(`INSERT INTO ev_battery (battery_no,capacity,soc,health,status,vehicle_id) VALUES (?,?,?,?,2,?)`,
				fmt.Sprintf("BAT-V-%d", c.id), c.cap, soc, 82+(i%18), c.id)
			if err != nil {
				return err
			}
		}
		var soc int
		_ = db.QueryRow(`SELECT COALESCE(soc,80) FROM ev_battery WHERE vehicle_id=? ORDER BY battery_id DESC LIMIT 1`, c.id).Scan(&soc)
		_, _ = db.Exec(`UPDATE ev_vehicle SET battery_soc=? WHERE car_id=?`, soc, c.id)
	}

	cabRows, err := db.Query(`SELECT id, campus_id, station_id FROM ev_swap_cabinet`)
	if err != nil {
		return err
	}
	type cab struct {
		id, campus int64
		station    sql.NullInt64
	}
	cabs := []cab{}
	for cabRows.Next() {
		var c cab
		_ = cabRows.Scan(&c.id, &c.campus, &c.station)
		cabs = append(cabs, c)
	}
	_ = cabRows.Close()
	for _, c := range cabs {
		var ready int
		_ = db.QueryRow(`SELECT COUNT(*) FROM ev_battery WHERE cabinet_id=? AND status IN (1,3) AND soc>=80`, c.id).Scan(&ready)
		need := 4 - ready
		for i := 0; i < need; i++ {
			_, err := db.Exec(`INSERT INTO ev_battery (battery_no,capacity,soc,health,status,station_id,cabinet_id) VALUES (?,?,?,?,3,?,?)`,
				fmt.Sprintf("BAT-CAB-%d-%d-%d", c.id, time.Now().UnixNano()%10000, i), 1.5, 88+i*3, 95, c.station, c.id)
			if err != nil {
				return err
			}
		}
	}

	var brakeN int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_brake_rating WHERE ride_id>0`).Scan(&brakeN)
	if brakeN == 0 {
		rrows, _ := db.Query(`SELECT ride_id,user_id,car_id FROM ev_ride_order WHERE status=3 ORDER BY ride_id LIMIT 12`)
		i := 0
		for rrows.Next() {
			var rid, uid, cid int64
			_ = rrows.Scan(&rid, &uid, &cid)
			score := 3 + i%3
			_, _ = db.Exec(`INSERT IGNORE INTO ev_brake_rating (user_id,car_id,ride_id,score,comment,create_time) VALUES (?,?,?,?,?,?)`,
				uid, cid, rid, score, "种子骑行刹车评价", time.Now().Add(-time.Duration(i)*time.Hour))
			i++
		}
		if rrows != nil {
			_ = rrows.Close()
		}
	}

	today := time.Now().Format("2006-01-02")
	var weatherN int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_weather WHERE city='福州' AND weather_date=?`, today).Scan(&weatherN)
	if weatherN == 0 {
		_, _ = db.Exec(`INSERT INTO ev_weather (city,weather_date,weather,temperature,wind,humidity) VALUES ('福州',?,'小雨','16~22℃','东北风3级','82%')`, today)
	}

	_, _ = db.Exec(`UPDATE ev_maintenance_appointment SET status=2 WHERE user_id=1 AND status IN (0,1) AND total_price>0 LIMIT 1`)

	biz.RecalcAllVehicleHealth(db)
	return nil
}
