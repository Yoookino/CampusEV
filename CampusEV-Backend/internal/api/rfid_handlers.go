package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

var passNoRe = regexp.MustCompile(`^[A-Z0-9]{4,32}$`)

func (a *API) RFIDPasses(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	rows, err := a.DB.Query(`SELECT p.id,p.pass_no,p.status,p.remark,p.issued_at,p.create_time,v.id,v.plate_city,v.plate_no FROM ev_rfid_pass p LEFT JOIN ev_private_vehicle v ON v.rfid_pass_id=p.id WHERE p.user_id=? ORDER BY p.id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, status int
		var passNo, remark string
		var issued sql.NullTime
		var ct sql.NullTime
		var vid sql.NullInt64
		var pcity, pno sql.NullString
		_ = rows.Scan(&id, &passNo, &status, &remark, &issued, &ct, &vid, &pcity, &pno)
		var bound any = nil
		var plate string
		if vid.Valid {
			bound = vid.Int64
			if pcity.Valid && pno.Valid {
				plate = pcity.String + "·" + pno.String
			}
		}
		list = append(list, map[string]any{
			"id": id, "passNo": passNo, "status": status, "statusLabel": labels.RFIDPassStatus(status),
			"remark": remark, "issuedAt": timefmt.Format(issued.Time), "createTime": timefmt.Format(ct.Time),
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
	var exists int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_rfid_pass WHERE pass_no=?`, no).Scan(&exists)
	if exists > 0 {
		response.BizErr(w, "该通行证编号已被登记")
		return
	}
	now := biz.GenTxnTime()
	res, err := a.DB.Exec(`INSERT INTO ev_rfid_pass (pass_no,user_id,status,remark,create_time,update_time) VALUES (?,?,0,?,?,?)`, no, uid, body.Remark, now, now)
	if err != nil {
		response.BizErr(w, "申请失败")
		return
	}
	id, _ := res.LastInsertId()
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
	id := r.PathValue("id")
	var owner int
	var status int
	err := a.DB.QueryRow(`SELECT user_id, status FROM ev_rfid_pass WHERE id=?`, id).Scan(&owner, &status)
	if err != nil || int64(owner) != uid {
		response.BizErr(w, "通行证不存在")
		return
	}
	var bound int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_private_vehicle WHERE rfid_pass_id=?`, id).Scan(&bound)
	if bound > 0 {
		response.BizErr(w, "请先解绑车辆")
		return
	}
	_, _ = a.DB.Exec(`UPDATE ev_rfid_pass SET status=3, update_time=? WHERE id=?`, biz.GenTxnTime(), id)
	response.OK(w, "", 1)
}

func (a *API) rfidStatusChange(w http.ResponseWriter, r *http.Request, from, to int) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	res, err := a.DB.Exec(`UPDATE ev_rfid_pass SET status=?, update_time=? WHERE id=? AND user_id=? AND status=?`, to, biz.GenTxnTime(), id, uid, from)
	if err != nil {
		response.BizErr(w, "操作失败")
		return
	}
	n, _ := res.RowsAffected()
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
	id := r.PathValue("id")
	var owner int64
	_ = a.DB.QueryRow(`SELECT user_id FROM ev_rfid_pass WHERE id=?`, id).Scan(&owner)
	if owner != uid {
		response.BizErr(w, "无权查看")
		return
	}
	rows, err := a.DB.Query(`SELECT id,gate_name,direction,access_time FROM ev_rfid_access_log WHERE pass_id=? ORDER BY id DESC`, id)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var lid, dir int
		var gate string
		var at sql.NullTime
		_ = rows.Scan(&lid, &gate, &dir, &at)
		list = append(list, map[string]any{
			"id": lid, "gateName": gate, "direction": dir, "directionLabel": labels.RFIDDirection(dir),
			"accessTime": timefmt.Format(at.Time),
		})
	}
	response.OK(w, "", list)
}

func (a *API) PrivateVehiclesList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT v.id,v.plate_city,v.plate_no,v.brand,v.model,v.color,v.vin,v.rfid_pass_id,p.pass_no,v.status,v.create_time FROM ev_private_vehicle v JOIN ev_rfid_pass p ON v.rfid_pass_id=p.id WHERE v.user_id=? ORDER BY v.id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, rfidID, status int
		var city, pno, brand, model, color, vin, passNo string
		var ct sql.NullTime
		_ = rows.Scan(&id, &city, &pno, &brand, &model, &color, &vin, &rfidID, &passNo, &status, &ct)
		list = append(list, map[string]any{
			"id": id, "plateCity": city, "plateNo": pno, "plateNature": 2, "plateNatureLabel": "私人",
			"brand": brand, "model": model, "color": color, "vin": vin,
			"rfidPassId": rfidID, "rfidPassNo": passNo, "status": status, "createTime": timefmt.Format(ct.Time),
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
	var passUID int
	var passSt int
	err := a.DB.QueryRow(`SELECT user_id, status FROM ev_rfid_pass WHERE id=?`, body.RFIDPassID).Scan(&passUID, &passSt)
	if err != nil || int64(passUID) != uid || passSt != 1 {
		response.BizErr(w, "通行证无效")
		return
	}
	var bound int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_private_vehicle WHERE rfid_pass_id=?`, body.RFIDPassID).Scan(&bound)
	if bound > 0 {
		response.BizErr(w, "通行证已绑定车辆")
		return
	}
	if body.PlateNo == "" {
		body.PlateNo = genPlateNo()
	}
	now := biz.GenTxnTime()
	res, err := a.DB.Exec(`INSERT INTO ev_private_vehicle (user_id,plate_city,plate_no,brand,model,color,vin,rfid_pass_id,status,create_time) VALUES (?,?,?,?,?,?,?,?,1,?)`,
		uid, body.PlateCity, body.PlateNo, body.Brand, body.Model, body.Color, body.VIN, body.RFIDPassID, now)
	if err != nil {
		response.BizErr(w, "添加失败")
		return
	}
	id, _ := res.LastInsertId()
	response.OK(w, "", map[string]any{"id": id})
}

func (a *API) PrivateVehicleDelete(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	_, err := a.DB.Exec(`DELETE FROM ev_private_vehicle WHERE id=? AND user_id=?`, id, uid)
	if err != nil {
		response.BizErr(w, "删除失败")
		return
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