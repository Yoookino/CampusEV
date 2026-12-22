package admin

import (
	"net/url"
	"testing"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func TestPrivateVehicleStaleEditAfterRebind(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	enablePrivateVehicleIndex(t, database)
	insertAdminUser(t, database, 221, "13900000221")
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(21), "id": int64(21), "pass_no": "P21", "user_id": int64(221), "status": 1,
		"private_vehicle": bson.M{"id": int64(29), "user_id": int64(221), "plate_no": "OLD", "brand": "品牌", "model": "M", "rfid_pass_id": int64(21), "status": 1},
	})
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(22), "id": int64(22), "pass_no": "P22", "user_id": int64(221), "status": 1,
	})

	opened := adminGet(adm, cookie, "/admin/private-vehicles/edit?id=29", adm.PrivateVehicleForm)
	fields := hiddenFields(opened.Body.String())
	if fields.Get("old_rfid_pass_id") != "21" {
		t.Fatalf("打开时应记下通行证: %v", fields)
	}

	rebind := url.Values{
		"id": {"29"}, "old_rfid_pass_id": {"21"}, "user_id": {"221"}, "plate_city": {"福州"}, "plate_no": {"OLD"},
		"brand": {"品牌"}, "model": {"M"}, "rfid_pass_id": {"22"},
	}
	if !flashOK(adminPost(adm, cookie, "/admin/private-vehicles/save", rebind, adm.PrivateVehicleSave)) {
		t.Fatal("换绑应成功")
	}

	stale := url.Values{
		"id": {"29"}, "old_rfid_pass_id": {fields.Get("old_rfid_pass_id")}, "user_id": {"221"},
		"plate_city": {"福州"}, "plate_no": {"STALE"}, "brand": {"品牌"}, "model": {"M2"},
		"rfid_pass_id": {"21"},
	}
	if flashOK(adminPost(adm, cookie, "/admin/private-vehicles/save", stale, adm.PrivateVehicleSave)) {
		t.Fatal("换绑后的过时普通编辑应失败")
	}
	assertSingleBind(t, database, 29, 22)
	pass, _ := database.FindOne("ev_rfid_pass", bson.M{"id": int64(22)})
	if store.SubInt(pass, "private_vehicle", "rfid_pass_id") != 22 {
		t.Fatalf("绑定应留在新证且嵌入编号一致, got %v", store.Sub(pass, "private_vehicle"))
	}
	if store.SubStr(pass, "private_vehicle", "plate_no") == "STALE" {
		t.Fatal("过时编辑不得改写新证上的车辆")
	}
}
