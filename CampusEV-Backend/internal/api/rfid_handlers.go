package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
)

var passNoRe = regexp.MustCompile(`^[A-Z0-9]{4,32}$`)

func (a *API) RFIDPasses(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	docs, err := a.DB.Find("ev_rfid_pass", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, p := range docs {
		status := int(store.Int64(p, "status"))
		var bound any
		plate := ""
		if pv := store.Sub(p, "private_vehicle"); pv != nil {
			bound = store.Int64(pv, "id")
			plate = store.Str(pv, "plate_city") + "·" + store.Str(pv, "plate_no")
		}
		list = append(list, map[string]any{
			"id": store.Int64(p, "id"), "passNo": store.Str(p, "pass_no"), "status": status, "statusLabel": labels.RFIDPassStatus(status),
			"remark": store.Str(p, "remark"), "issuedAt": fmtDocTime(p, "issued_at"), "createTime": fmtDocTime(p, "create_time"),
			"boundVehicleId": bound, "boundPlate": plate,
		})
	}
	response.OK(w, "", list)
}

func (a *API) RFIDApply(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		PassNo string `json:"passNo"`
		Remark string `json:"remark"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	no := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(body.PassNo), " ", ""))
	if !passNoRe.MatchString(no) {
		response.BizErr(w, "通行证编号格式无效")
		return
	}
	if a.DB.Exists("ev_rfid_pass", bson.M{"pass_no": no}) {
		response.BizErr(w, "该通行证编号已被登记")
		return
	}
	now := biz.GenTxnTime()
	id, err := a.DB.InsertAutoForUser("ev_rfid_pass", "id", uid, bson.M{
		"pass_no": no, "user_id": uid, "status": 0, "remark": body.Remark, "create_time": now, "update_time": now,
	})
	if err != nil {
		response.BizErr(w, "申请失败")
		return
	}
	response.OK(w, "", map[string]any{"id": id, "status": 0})
}

func (a *API) RFIDLost(w http.ResponseWriter, r *http.Request) {
	a.rfidStatusChange(w, r, 1, 2)
}

func (a *API) RFIDUnlost(w http.ResponseWriter, r *http.Request) {
	a.rfidStatusChange(w, r, 2, 1)
}

func (a *API) RFIDCancel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pass, found := a.one("ev_rfid_pass", bson.M{"id": id})
	if !found || store.Int64(pass, "user_id") != uid {
		response.BizErr(w, "通行证不存在")
		return
	}
	if store.Sub(pass, "private_vehicle") != nil {
		response.BizErr(w, "请先解绑车辆")
		return
	}
	_, _ = a.DB.Set("ev_rfid_pass", bson.M{"id": id}, bson.M{"status": 3, "update_time": biz.GenTxnTime()})
	response.OK(w, "", 1)
}

func (a *API) rfidStatusChange(w http.ResponseWriter, r *http.Request, from, to int) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := a.DB.Set("ev_rfid_pass", bson.M{"id": id, "user_id": uid, "status": from}, bson.M{"status": to, "update_time": biz.GenTxnTime()})
	if err != nil {
		response.BizErr(w, "操作失败")
		return
	}
	if n == 0 {
		response.BizErr(w, "状态不允许此操作")
		return
	}
	response.OK(w, "", 1)
}

func (a *API) RFIDLogs(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pass, found := a.one("ev_rfid_pass", bson.M{"id": id})
	if !found || store.Int64(pass, "user_id") != uid {
		response.BizErr(w, "无权查看")
		return
	}
	docs, err := a.DB.Find("ev_rfid_access_log", bson.M{"pass_id": id}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		dir := int(store.Int64(doc, "direction"))
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "gateName": store.Str(doc, "gate_name"), "direction": dir,
			"directionLabel": labels.RFIDDirection(dir), "accessTime": fmtDocTime(doc, "access_time"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) PrivateVehiclesList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	docs, err := a.DB.Find("ev_rfid_pass", bson.M{"private_vehicle": bson.M{"$exists": true}, "private_vehicle.user_id": uid}, bson.D{{Key: "private_vehicle.id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, pass := range docs {
		v := store.Sub(pass, "private_vehicle")
		if v == nil {
			continue
		}
		brand := store.Str(v, "brand")
		passID := store.Int64(v, "rfid_pass_id")
		if passID == 0 {
			passID = store.Int64(pass, "id")
		}
		list = append(list, map[string]any{
			"id": store.Int64(v, "id"), "plateCity": store.Str(v, "plate_city"), "plateNo": store.Str(v, "plate_no"),
			"plateNature": 2, "plateNatureLabel": "私人", "brand": brand, "model": store.Str(v, "model"),
			"color": store.Str(v, "color"), "vin": store.Str(v, "vin"),
			"rfidPassId": passID, "rfidPassNo": store.Str(pass, "pass_no"),
			"status": store.Int64(v, "status"), "createTime": fmtDocTime(v, "create_time"),
			"imagePaths": []string{media.BrandImage(brand)},
		})
	}
	response.OK(w, "", list)
}

func (a *API) PrivateVehicleCreate(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if !biz.RealNamePassed(a.DB, uid) {
		response.BizErr(w, "请先完成实名认证")
		return
	}
	var body struct {
		RFIDPassID int64  `json:"rfidPassId"`
		Brand      string `json:"brand"`
		Model      string `json:"model"`
		Color      string `json:"color"`
		PlateCity  string `json:"plateCity"`
		PlateNo    string `json:"plateNo"`
		VIN        string `json:"vin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if body.Brand == "" || body.Model == "" {
		response.BizErr(w, "品牌型号必填")
		return
	}
	if body.PlateCity == "" {
		body.PlateCity = "福州"
	}
	pass, found := a.one("ev_rfid_pass", bson.M{"id": body.RFIDPassID})
	if !found || store.Int64(pass, "user_id") != uid || store.Int64(pass, "status") != 1 {
		response.BizErr(w, "通行证无效")
		return
	}
	if store.Sub(pass, "private_vehicle") != nil {
		response.BizErr(w, "通行证已绑定车辆")
		return
	}
	if body.PlateNo == "" {
		body.PlateNo = genPlateNo()
	}
	id, err := a.DB.NextID("ev_private_vehicle")
	if err != nil {
		response.BizErr(w, "添加失败")
		return
	}
	now := biz.GenTxnTime()
	n, err := a.DB.Set("ev_rfid_pass",
		bson.M{"id": body.RFIDPassID, "user_id": uid, "status": 1, "private_vehicle": bson.M{"$exists": false}},
		bson.M{"private_vehicle": bson.M{
			"id": id, "user_id": uid, "plate_city": body.PlateCity, "plate_no": body.PlateNo, "brand": body.Brand, "model": body.Model,
			"color": body.Color, "vin": body.VIN, "rfid_pass_id": body.RFIDPassID, "status": 1, "create_time": now,
		}})
	if err != nil {
		response.BizErr(w, "添加失败")
		return
	}
	if n == 0 {
		response.BizErr(w, "通行证已绑定车辆")
		return
	}
	response.OK(w, "", map[string]any{"id": id})
}

func (a *API) PrivateVehicleDelete(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if pass, err := a.DB.FindOne("ev_rfid_pass", bson.M{"private_vehicle.id": id}); err == nil {
		pv := store.Sub(pass, "private_vehicle")
		if pv != nil && store.Int64(pv, "user_id") == uid {
			_, _ = a.DB.C("ev_rfid_pass").UpdateOne(a.DB.Ctx(),
				bson.M{"id": store.Int64(pass, "id"), "private_vehicle.id": id, "private_vehicle.user_id": uid},
				bson.M{"$unset": bson.M{"private_vehicle": ""}})
		}
	}
	response.OK(w, "", 1)
}

func genPlateNo() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 5)
	for i := range b {
		b[i] = chars[i%len(chars)]
	}
	return string(b)
}
