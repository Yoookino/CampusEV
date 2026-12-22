package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func matchOpenedOptionalID(filter bson.M, field, raw string) {
	if strings.TrimSpace(raw) == "" {
		filter[field] = bson.M{"$in": bson.A{nil, int64(0)}}
		return
	}
	filter[field] = formInt64(raw).Int64
}

func (a *Admin) ChargingOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电订单"
	d.Nav = "charging"
	d.ListURL = "/admin/charging-orders"
	d.NewURL = "/admin/charging-orders/new"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: chargingOrderTypeOpts()}}
	d.Headers = []string{"ID", "订单号", "用户", "车牌", "站点/桩", "电量", "时长", "金额", "状态", "锁定", "创建时间"}
	filter := bson.M{}
	if stF != "" {
		filter["order_type"] = formInt(stF, 0)
	}
	for _, doc := range a.docs("ev_charging_order", filter, bson.D{{Key: "order_id", Value: -1}}, 200) {
		phone := store.SubStr(doc, "user", "phonenumber")
		if phone == "" {
			phone = a.phoneOf(di(doc, "user_id"))
		}
		if !matchQ(d.Q, ds(doc, "order_no"), phone) {
			continue
		}
		plate := store.SubStr(doc, "car", "license_tag")
		if plate == "" {
			plate = a.plateOf(di(doc, "car_id"))
		}
		stationName := store.SubStr(doc, "station", "station_name")
		if stationName == "" {
			stationName = a.nameOf("ev_station", "station_id", di(doc, "station_id"), "station_name")
		}
		pileNo := store.SubStr(doc, "pile", "pile_no")
		if pileNo == "" {
			pileNo = a.pileNoOf(di(doc, "pile_id"))
		}
		id := di(doc, "order_id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/charging-orders/detail?id=%d">详情</a>`, id)
		acts += fmt.Sprintf(`<a class="btn btn-sm" href="/admin/charging-orders/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/charging-orders/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "order_no")), h(phone), h(plate),
				h(stationName + "/" + pileNo),
				h(fmt.Sprintf("%.2f", df(doc, "charged_quantity"))), h(fmt.Sprintf("%.2f", df(doc, "charging_duration"))),
				h(fmt.Sprintf("%.2f", dYuan(doc, "total_amount"))), h(labels.ChargingOrderType(int(di(doc, "order_type")))),
				h(a.lockExpire("charging", id)), h(docTime(doc, "create_time")),
			},
			Actions: template.HTML(acts),
		})
	}
	if len(d.Rows) == 0 {
		d.EmptyText = "暂无数据"
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) chargingOrderFormFields(id int) []FormField {
	vals := map[string]string{"order_type": "1"}
	if id > 0 {
		if doc := a.one("ev_charging_order", bson.M{"order_id": int64(id)}); doc != nil {
			vals["order_no"] = ds(doc, "order_no")
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["car_id"] = strconv.FormatInt(di(doc, "car_id"), 10)
			vals["station_id"] = strconv.FormatInt(di(doc, "station_id"), 10)
			vals["pile_id"] = strconv.FormatInt(di(doc, "pile_id"), 10)
			vals["order_type"] = strconv.FormatInt(di(doc, "order_type"), 10)
			vals["charged_quantity"] = fmt.Sprintf("%g", df(doc, "charged_quantity"))
			vals["charging_duration"] = fmt.Sprintf("%g", df(doc, "charging_duration"))
			vals["estimated_remaining_duration"] = fmt.Sprintf("%g", df(doc, "estimated_remaining_duration"))
			vals["electricity_cost"] = fmt.Sprintf("%g", dYuan(doc, "electricity_cost"))
			vals["service_fee"] = fmt.Sprintf("%g", dYuan(doc, "service_fee"))
			vals["total_amount"] = fmt.Sprintf("%g", dYuan(doc, "total_amount"))
			vals["payment_amount"] = fmt.Sprintf("%g", dYuan(doc, "payment_amount"))
			vals["payment_method"] = ds(doc, "payment_method")
			vals["cancel_reason"] = ds(doc, "cancel_reason")
			vals["begin_time"] = dtDoc(doc, "begin_time")
			vals["end_time"] = dtDoc(doc, "end_time")
			vals["payment_time"] = dtDoc(doc, "payment_time")
			vals["cancel_time"] = dtDoc(doc, "cancel_time")
			vals["id"] = strconv.Itoa(id)
			vals["old_order_type"] = strconv.FormatInt(di(doc, "order_type"), 10)
		}
	}
	return []FormField{
		ffHidden("id", vals["id"]),
		ffHidden("old_order_type", vals["old_order_type"]),
		ffHidden("old_user_id", vals["user_id"]),
		ffHidden("old_car_id", vals["car_id"]),
		ffHidden("old_station_id", vals["station_id"]),
		ffHidden("old_pile_id", vals["pile_id"]),
		ff("order_no", "订单号(空则自动生成)", vals["order_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("station_id", "站点", vals["station_id"], a.selectStations()),
		ffSelect("pile_id", "充电桩", vals["pile_id"], a.selectPiles()),
		ffSelect("order_type", "状态", vals["order_type"], chargingOrderTypeOpts()),
		ff("charged_quantity", "电量", vals["charged_quantity"], "number", nil),
		ff("charging_duration", "时长", vals["charging_duration"], "number", nil),
		ff("estimated_remaining_duration", "预估剩余", vals["estimated_remaining_duration"], "number", nil),
		ff("electricity_cost", "电费", vals["electricity_cost"], "number", nil),
		ff("service_fee", "服务费", vals["service_fee"], "number", nil),
		ff("total_amount", "总额", vals["total_amount"], "number", nil),
		ff("payment_amount", "实付", vals["payment_amount"], "number", nil),
		ff("payment_method", "支付方式", vals["payment_method"], "text", nil),
		ff("begin_time", "开始", vals["begin_time"], "datetime-local", nil),
		ff("end_time", "结束", vals["end_time"], "datetime-local", nil),
		ff("payment_time", "支付时间", vals["payment_time"], "datetime-local", nil),
		ff("cancel_time", "取消时间", vals["cancel_time"], "datetime-local", nil),
		ff("cancel_reason", "取消原因", vals["cancel_reason"], "text", nil),
	}
}

func (a *Admin) ChargingOrderForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	title := "新增充电订单"
	if id > 0 {
		title = "编辑充电订单"
	}
	renderFormPage(a, w, r, "charging", title, "/admin/charging-orders", "/admin/charging-orders/save", a.chargingOrderFormFields(id))
}

func (a *Admin) ChargingOrderDetail(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	id := formInt(r.URL.Query().Get("id"), 0)
	d := a.base(sess)
	d.Title = "充电订单详情"
	d.Nav = "charging"
	d.ListURL = "/admin/charging-orders"
	a.applyFlash(&d, r)
	if id <= 0 {
		d.Message = "无效订单"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	doc := a.one("ev_charging_order", bson.M{"order_id": int64(id)})
	if doc == nil {
		d.Message = "订单不存在"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	d.DetailRows = []DetailRow{
		{"订单号", ds(doc, "order_no")}, {"用户ID", strconv.FormatInt(di(doc, "user_id"), 10)}, {"车辆ID", strconv.FormatInt(di(doc, "car_id"), 10)},
		{"站点ID", strconv.FormatInt(di(doc, "station_id"), 10)}, {"桩ID", strconv.FormatInt(di(doc, "pile_id"), 10)},
		{"状态", labels.ChargingOrderType(int(di(doc, "order_type")))},
		{"电量", fmt.Sprintf("%.2f", df(doc, "charged_quantity"))}, {"时长", fmt.Sprintf("%.2f", df(doc, "charging_duration"))},
		{"电费", fmt.Sprintf("%.2f", dYuan(doc, "electricity_cost"))}, {"服务费", fmt.Sprintf("%.2f", dYuan(doc, "service_fee"))},
		{"总额", fmt.Sprintf("%.2f", dYuan(doc, "total_amount"))}, {"实付", fmt.Sprintf("%.2f", dYuan(doc, "payment_amount"))},
		{"支付方式", ds(doc, "payment_method")},
		{"开始", docTime(doc, "begin_time")}, {"结束", docTime(doc, "end_time")}, {"支付时间", docTime(doc, "payment_time")},
		{"取消时间", docTime(doc, "cancel_time")}, {"取消原因", ds(doc, "cancel_reason")}, {"创建时间", docTime(doc, "create_time")},
	}
	a.renderPage(w, "detail", d)
}

func (a *Admin) ChargingOrderSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	orderNo := strings.TrimSpace(r.FormValue("order_no"))
	if orderNo == "" {
		orderNo = fmt.Sprintf("CO%d", time.Now().UnixNano())
	}
	uid := formInt64(r.FormValue("user_id")).Int64
	carID := formInt64(r.FormValue("car_id")).Int64
	stationID := formInt64(r.FormValue("station_id")).Int64
	pileID := formInt64(r.FormValue("pile_id")).Int64
	doc := bson.M{
		"order_no": orderNo, "user_id": uid, "car_id": carID,
		"station_id": stationID, "pile_id": pileID,
		"order_type":       formInt(r.FormValue("order_type"), 1),
		"charged_quantity": formFloat(r.FormValue("charged_quantity"), 0), "charging_duration": formFloat(r.FormValue("charging_duration"), 0),
		"estimated_remaining_duration": formFloat(r.FormValue("estimated_remaining_duration"), 0),
		"electricity_cost":             biz.YuanToFen(formFloat(r.FormValue("electricity_cost"), 0)), "service_fee": biz.YuanToFen(formFloat(r.FormValue("service_fee"), 0)),
		"total_amount": biz.YuanToFen(formFloat(r.FormValue("total_amount"), 0)), "payment_amount": biz.YuanToFen(formFloat(r.FormValue("payment_amount"), 0)),
		"payment_method": r.FormValue("payment_method"),
		"begin_time":     formTime(r.FormValue("begin_time")), "end_time": formTime(r.FormValue("end_time")),
		"payment_time": formTime(r.FormValue("payment_time")), "cancel_time": formTime(r.FormValue("cancel_time")),
		"cancel_reason": r.FormValue("cancel_reason"),
	}
	var err error
	if id == "" {
		doc["user"] = a.userSnap(uid)
		doc["car"] = a.carSnap(carID, true)
		doc["station"] = a.stationSnap(stationID)
		doc["pile"] = a.pileSnap(pileID)
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAutoForUser("ev_charging_order", "order_id", uid, doc)
	} else {
		old := a.one("ev_charging_order", bson.M{"order_id": id64(id)})
		if old == nil {
			redirectList(w, r, "/admin/charging-orders", "保存失败：订单不存在", false)
			return
		}
		if r.FormValue("old_order_type") == "" || r.FormValue("old_user_id") == "" || r.FormValue("old_car_id") == "" || r.FormValue("old_station_id") == "" || r.FormValue("old_pile_id") == "" {
			redirectList(w, r, "/admin/charging-orders", "保存失败：缺少打开时的状态", false)
			return
		}
		oldType := formInt(r.FormValue("old_order_type"), -1)
		oldUID := formInt64(r.FormValue("old_user_id")).Int64
		oldCar := formInt64(r.FormValue("old_car_id")).Int64
		oldStation := formInt64(r.FormValue("old_station_id")).Int64
		oldPile := formInt64(r.FormValue("old_pile_id")).Int64
		if oldUID != uid {
			doc["user"] = a.userSnap(uid)
		}
		if oldCar != carID {
			doc["car"] = a.carSnap(carID, true)
		}
		if oldStation != stationID {
			doc["station"] = a.stationSnap(stationID)
		}
		if oldPile != pileID {
			doc["pile"] = a.pileSnap(pileID)
		}
		var n int64
		setErr := a.DB.WithTxn(func(ctx mongo.SessionContext) error {
			if uid > 0 {
				if err := a.DB.GuardUserRef(ctx, uid); err != nil {
					return err
				}
			}
			var e error
			n, e = a.DB.SetCtx(ctx, "ev_charging_order", bson.M{
				"order_id": id64(id), "order_type": oldType,
				"user_id": oldUID, "car_id": oldCar, "station_id": oldStation, "pile_id": oldPile,
			}, doc)
			return e
		})
		if setErr != nil {
			redirectList(w, r, "/admin/charging-orders", "保存失败："+setErr.Error(), false)
			return
		}
		if n == 0 {
			redirectList(w, r, "/admin/charging-orders", "保存失败：状态已变化", false)
			return
		}
		redirectList(w, r, "/admin/charging-orders", "保存成功", true)
		return
	}
	if err != nil {
		redirectList(w, r, "/admin/charging-orders", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/charging-orders", "保存成功", true)
}

func (a *Admin) ChargingOrderDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	n, err := a.DB.DeleteOne("ev_charging_order", bson.M{"order_id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/charging-orders", "删除失败："+err.Error(), false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/charging-orders", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/charging-orders", "已删除", true)
}

func (a *Admin) RideOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "骑行订单"
	d.Nav = "rides"
	d.ListURL = "/admin/ride-orders"
	d.NewURL = "/admin/ride-orders/new"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: rideStatusOpts()}}
	d.Headers = []string{"ID", "订单号", "用户", "车牌", "校区", "起点", "终点", "时长", "里程", "金额", "状态", "计费", "支付", "锁定", "开始"}
	filter := bson.M{}
	if stF != "" {
		filter["status"] = formInt(stF, 0)
	}
	for _, doc := range a.docs("ev_ride_order", filter, bson.D{{Key: "ride_id", Value: -1}}, 200) {
		phone := store.SubStr(doc, "user", "phonenumber")
		if phone == "" {
			phone = a.phoneOf(di(doc, "user_id"))
		}
		lic := store.SubStr(doc, "car", "license_tag")
		if lic == "" {
			lic = a.plateOf(di(doc, "car_id"))
		}
		if !matchQ(d.Q, ds(doc, "ride_no"), phone, lic) {
			continue
		}
		campusName := store.SubStr(doc, "campus", "name")
		if campusName == "" {
			campusName = a.nameOf("ev_campus", "id", di(doc, "campus_id"), "name")
		}
		startName := store.SubStr(doc, "start_station", "station_name")
		if startName == "" {
			startName = a.nameOf("ev_station", "station_id", di(doc, "start_station_id"), "station_name")
		}
		endName := store.SubStr(doc, "end_station", "station_name")
		if endName == "" {
			endName = a.nameOf("ev_station", "station_id", di(doc, "end_station_id"), "station_name")
		}
		id := di(doc, "ride_id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/ride-orders/detail?id=%d">详情</a>`, id)
		acts += fmt.Sprintf(`<a class="btn btn-sm" href="/admin/ride-orders/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/ride-orders/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "ride_no")), h(phone), h(lic),
				h(campusName), h(startName), h(endName),
				h(fmt.Sprintf("%.2f", df(doc, "duration_min"))), h(fmt.Sprintf("%.2f", df(doc, "distance_km"))),
				h(fmt.Sprintf("%.2f", dYuan(doc, "amount"))), h(labels.RideStatus(int(di(doc, "status")))),
				h(labels.FeeModeLabel(ds(doc, "fee_mode"))), h(ds(doc, "payment_method")),
				h(a.lockExpire("ride", id)), h(docTime(doc, "start_time")),
			},
			Actions: template.HTML(acts),
		})
	}
	if len(d.Rows) == 0 {
		d.EmptyText = "暂无数据"
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) rideOrderFormFields(id int) []FormField {
	vals := map[string]string{"status": "1", "fee_mode": "BALANCE", "campus_id": "1"}
	if id > 0 {
		if doc := a.one("ev_ride_order", bson.M{"ride_id": int64(id)}); doc != nil {
			vals["ride_no"] = ds(doc, "ride_no")
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["car_id"] = strconv.FormatInt(di(doc, "car_id"), 10)
			vals["campus_id"] = strconv.FormatInt(di(doc, "campus_id"), 10)
			vals["duration_min"] = fmt.Sprintf("%g", df(doc, "duration_min"))
			vals["distance_km"] = fmt.Sprintf("%g", df(doc, "distance_km"))
			vals["amount"] = fmt.Sprintf("%g", dYuan(doc, "amount"))
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["fee_mode"] = ds(doc, "fee_mode")
			vals["payment_method"] = ds(doc, "payment_method")
			vals["cancel_reason"] = ds(doc, "cancel_reason")
			vals["start_station_id"] = idStr(doc, "start_station_id")
			vals["end_station_id"] = idStr(doc, "end_station_id")
			vals["user_pass_id"] = idStr(doc, "user_pass_id")
			vals["start_time"] = dtDoc(doc, "start_time")
			vals["end_time"] = dtDoc(doc, "end_time")
			vals["payment_time"] = dtDoc(doc, "payment_time")
			vals["cancel_time"] = dtDoc(doc, "cancel_time")
			vals["id"] = strconv.Itoa(id)
			vals["old_status"] = strconv.FormatInt(di(doc, "status"), 10)
		}
	}
	return []FormField{
		ffHidden("id", vals["id"]),
		ffHidden("old_status", vals["old_status"]),
		ffHidden("old_user_id", vals["user_id"]),
		ffHidden("old_car_id", vals["car_id"]),
		ffHidden("old_campus_id", vals["campus_id"]),
		ffHidden("old_start_station_id", vals["start_station_id"]),
		ffHidden("old_end_station_id", vals["end_station_id"]),
		ffHidden("old_user_pass_id", vals["user_pass_id"]),
		ff("ride_no", "订单号(空则自动)", vals["ride_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("campus_id", "校区", vals["campus_id"], a.selectCampuses()),
		ffSelect("start_station_id", "起点站", vals["start_station_id"], a.selectStations()),
		ffSelect("end_station_id", "终点站", vals["end_station_id"], a.selectStations()),
		ff("start_time", "开始", vals["start_time"], "datetime-local", nil),
		ff("end_time", "结束", vals["end_time"], "datetime-local", nil),
		ff("duration_min", "时长(分)", vals["duration_min"], "number", nil),
		ff("distance_km", "里程", vals["distance_km"], "number", nil),
		ff("amount", "金额", vals["amount"], "number", nil),
		ffSelect("status", "状态", vals["status"], rideStatusOpts()),
		ffSelect("fee_mode", "计费模式", vals["fee_mode"], feeModeOpts()),
		ff("payment_method", "支付方式", vals["payment_method"], "text", nil),
		ff("payment_time", "支付时间", vals["payment_time"], "datetime-local", nil),
		ff("user_pass_id", "次卡ID", vals["user_pass_id"], "number", nil),
		ff("cancel_time", "取消时间", vals["cancel_time"], "datetime-local", nil),
		ff("cancel_reason", "取消原因", vals["cancel_reason"], "text", nil),
	}
}

func (a *Admin) RideOrderForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	title := "新增骑行订单"
	if id > 0 {
		title = "编辑骑行订单"
	}
	renderFormPage(a, w, r, "rides", title, "/admin/ride-orders", "/admin/ride-orders/save", a.rideOrderFormFields(id))
}

func (a *Admin) RideOrderDetail(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	id := formInt(r.URL.Query().Get("id"), 0)
	d := a.base(sess)
	d.Title = "骑行订单详情"
	d.Nav = "rides"
	d.ListURL = "/admin/ride-orders"
	a.applyFlash(&d, r)
	if id <= 0 {
		a.renderPage(w, "detail", d)
		return
	}
	doc := a.one("ev_ride_order", bson.M{"ride_id": int64(id)})
	if doc == nil {
		d.Message = "订单不存在"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	d.DetailRows = []DetailRow{
		{"订单号", ds(doc, "ride_no")}, {"用户ID", strconv.FormatInt(di(doc, "user_id"), 10)}, {"车辆ID", strconv.FormatInt(di(doc, "car_id"), 10)}, {"校区ID", strconv.FormatInt(di(doc, "campus_id"), 10)},
		{"起点站", strconv.FormatInt(di(doc, "start_station_id"), 10)}, {"终点站", strconv.FormatInt(di(doc, "end_station_id"), 10)},
		{"开始", docTime(doc, "start_time")}, {"结束", docTime(doc, "end_time")},
		{"时长", fmt.Sprintf("%.2f", df(doc, "duration_min"))}, {"里程", fmt.Sprintf("%.2f", df(doc, "distance_km"))}, {"金额", fmt.Sprintf("%.2f", dYuan(doc, "amount"))},
		{"状态", labels.RideStatus(int(di(doc, "status")))}, {"计费", labels.FeeModeLabel(ds(doc, "fee_mode"))}, {"支付", ds(doc, "payment_method")},
		{"支付时间", docTime(doc, "payment_time")}, {"次卡ID", idStr(doc, "user_pass_id")},
		{"取消时间", docTime(doc, "cancel_time")}, {"取消原因", ds(doc, "cancel_reason")}, {"创建", docTime(doc, "create_time")},
	}
	a.renderPage(w, "detail", d)
}

func (a *Admin) RideOrderSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	rideNo := strings.TrimSpace(r.FormValue("ride_no"))
	if rideNo == "" {
		rideNo = fmt.Sprintf("RD%d", time.Now().UnixNano())
	}
	uid := formInt64(r.FormValue("user_id")).Int64
	carID := formInt64(r.FormValue("car_id")).Int64
	campusID := int64(formInt(r.FormValue("campus_id"), 1))
	campusName := a.nameOf("ev_campus", "id", campusID, "name")
	var startSnap, endSnap any
	if ss := formInt64(r.FormValue("start_station_id")); ss.Valid && ss.Int64 > 0 {
		startSnap = a.stationBriefSnap(ss.Int64)
	}
	if es := formInt64(r.FormValue("end_station_id")); es.Valid && es.Int64 > 0 {
		endSnap = a.stationBriefSnap(es.Int64)
	}
	startID := formNull(r.FormValue("start_station_id"))
	endID := formNull(r.FormValue("end_station_id"))
	doc := bson.M{
		"ride_no": rideNo, "user_id": uid, "car_id": carID,
		"campus_id": campusID, "start_station_id": startID,
		"end_station_id": endID,
		"start_time":     formTime(r.FormValue("start_time")), "end_time": formTime(r.FormValue("end_time")),
		"duration_min": formFloat(r.FormValue("duration_min"), 0), "distance_km": formFloat(r.FormValue("distance_km"), 0),
		"amount": biz.YuanToFen(formFloat(r.FormValue("amount"), 0)), "status": formInt(r.FormValue("status"), 1),
		"fee_mode": r.FormValue("fee_mode"), "payment_method": r.FormValue("payment_method"),
		"payment_time": formTime(r.FormValue("payment_time")), "user_pass_id": formNull(r.FormValue("user_pass_id")),
		"cancel_time": formTime(r.FormValue("cancel_time")), "cancel_reason": r.FormValue("cancel_reason"),
	}
	var err error
	if id == "" {
		doc["user"] = a.userSnap(uid)
		doc["car"] = a.carSnap(carID, false)
		doc["campus"] = bson.M{"id": campusID, "name": campusName}
		doc["start_station"] = startSnap
		doc["end_station"] = endSnap
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAutoForUser("ev_ride_order", "ride_id", uid, doc)
	} else {
		old := a.one("ev_ride_order", bson.M{"ride_id": id64(id)})
		if old == nil {
			redirectList(w, r, "/admin/ride-orders", "保存失败：订单不存在", false)
			return
		}
		if r.FormValue("old_status") == "" || r.FormValue("old_user_id") == "" || r.FormValue("old_car_id") == "" || r.FormValue("old_campus_id") == "" {
			redirectList(w, r, "/admin/ride-orders", "保存失败：缺少打开时的状态", false)
			return
		}
		if _, ok := r.Form["old_start_station_id"]; !ok {
			redirectList(w, r, "/admin/ride-orders", "保存失败：缺少打开时的状态", false)
			return
		}
		if _, ok := r.Form["old_end_station_id"]; !ok {
			redirectList(w, r, "/admin/ride-orders", "保存失败：缺少打开时的状态", false)
			return
		}
		if _, ok := r.Form["old_user_pass_id"]; !ok {
			redirectList(w, r, "/admin/ride-orders", "保存失败：缺少打开时的状态", false)
			return
		}
		oldStatus := formInt(r.FormValue("old_status"), -1)
		oldUID := formInt64(r.FormValue("old_user_id")).Int64
		oldCar := formInt64(r.FormValue("old_car_id")).Int64
		oldCampus := formInt64(r.FormValue("old_campus_id")).Int64
		oldStart := formInt64(r.FormValue("old_start_station_id")).Int64
		oldEnd := formInt64(r.FormValue("old_end_station_id")).Int64
		if oldUID != uid {
			doc["user"] = a.userSnap(uid)
		}
		if oldCar != carID {
			doc["car"] = a.carSnap(carID, false)
		}
		if oldCampus != campusID {
			doc["campus"] = bson.M{"id": campusID, "name": campusName}
		}
		if oldStart != formInt64(r.FormValue("start_station_id")).Int64 {
			doc["start_station"] = startSnap
		}
		if oldEnd != formInt64(r.FormValue("end_station_id")).Int64 {
			doc["end_station"] = endSnap
		}
		filter := bson.M{
			"ride_id": id64(id), "status": oldStatus,
			"user_id": oldUID, "car_id": oldCar, "campus_id": oldCampus,
		}
		matchOpenedOptionalID(filter, "start_station_id", r.FormValue("old_start_station_id"))
		matchOpenedOptionalID(filter, "end_station_id", r.FormValue("old_end_station_id"))
		matchOpenedOptionalID(filter, "user_pass_id", r.FormValue("old_user_pass_id"))
		var n int64
		setErr := a.DB.WithTxn(func(ctx mongo.SessionContext) error {
			if uid > 0 {
				if err := a.DB.GuardUserRef(ctx, uid); err != nil {
					return err
				}
			}
			var e error
			n, e = a.DB.SetCtx(ctx, "ev_ride_order", filter, doc)
			return e
		})
		if setErr != nil {
			redirectList(w, r, "/admin/ride-orders", "保存失败："+setErr.Error(), false)
			return
		}
		if n == 0 {
			redirectList(w, r, "/admin/ride-orders", "保存失败：状态已变化", false)
			return
		}
		redirectList(w, r, "/admin/ride-orders", "保存成功", true)
		return
	}
	if err != nil {
		redirectList(w, r, "/admin/ride-orders", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/ride-orders", "保存成功", true)
}

func (a *Admin) RideOrderDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	n, err := a.DB.DeleteOne("ev_ride_order", bson.M{"ride_id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/ride-orders", "删除失败："+err.Error(), false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/ride-orders", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/ride-orders", "已删除", true)
}
