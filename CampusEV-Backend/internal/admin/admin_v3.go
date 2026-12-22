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
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *Admin) registerV3(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/order-locks", a.AdminOrderLocks)
	mux.HandleFunc("POST /admin/order-locks/{id}/release", a.AdminOrderLockRelease)
	mux.HandleFunc("GET /admin/fault-reports", a.AdminFaultReports)
	mux.HandleFunc("POST /admin/fault-reports/{id}/handle", a.AdminFaultReportHandle)
}

func (a *Admin) AdminOrderLocks(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	d := a.base(sess)
	d.Title = "订单锁"
	d.Nav = "order-locks"
	d.Headers = []string{"ID", "手机", "车牌", "类型", "订单号", "锁定时间", "到期", "剩余(分)", "状态"}
	filter := bson.M{}
	if r.URL.Query().Get("all") != "1" {
		filter["status"] = 1
	}
	now := time.Now().In(time.Local)
	for _, doc := range a.docs("ev_order_lock", filter, bson.D{{Key: "id", Value: -1}}, 100) {
		id := di(doc, "id")
		st := int(di(doc, "status"))
		expire, _ := store.TimeVal(doc, "expire_at")
		remain := 0
		if st == 1 && !expire.IsZero() {
			remain = int(expire.Sub(now).Minutes())
			if remain < 0 {
				remain = 0
			}
		}
		statusLabel := "有效"
		var actions template.HTML
		if st == 0 {
			statusLabel = "已释放"
		} else {
			actions = template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/order-locks/%d/release"><button class="btn btn-sm">手动释放</button></form>`, id))
		}
		otype := ds(doc, "order_type")
		if otype == "ride" {
			otype = "骑行"
		} else if otype == "charging" {
			otype = "充电"
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				template.HTML(strconv.FormatInt(id, 10)), template.HTML(a.phoneOf(di(doc, "user_id"))), template.HTML(a.plateOf(di(doc, "vehicle_id"))),
				template.HTML(otype), template.HTML(strconv.FormatInt(di(doc, "order_id"), 10)),
				template.HTML(docTime(doc, "locked_at")), template.HTML(docTime(doc, "expire_at")),
				template.HTML(strconv.Itoa(remain)), template.HTML(statusLabel),
			},
			Actions: actions,
		})
	}
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminOrderLockRelease(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = biz.AdminReleaseLock(a.DB, id)
	redirectList(w, r, "/admin/order-locks", "锁已释放", true)
}

func (a *Admin) AdminFaultReports(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "故障申报"
	d.Nav = "fault-reports"
	d.ListURL = "/admin/fault-reports"
	d.NewURL = "/admin/fault-reports/edit"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: faultStatusOpts()}}
	d.Headers = []string{"ID", "编号", "手机", "车牌", "类型", "描述", "状态", "时间", "处理备注"}
	filter := bson.M{}
	if stF != "" {
		filter["status"] = formInt(stF, 0)
	}
	for _, doc := range a.docs("ev_fault_report", filter, bson.D{{Key: "id", Value: -1}}, 200) {
		phone := store.SubStr(doc, "user", "phonenumber")
		if phone == "" {
			phone = a.phoneOf(di(doc, "user_id"))
		}
		lic := store.SubStr(doc, "car", "license_tag")
		if lic == "" {
			lic = a.plateOf(di(doc, "car_id"))
		}
		if !matchQ(d.Q, ds(doc, "report_no"), ds(doc, "description"), lic, phone) {
			continue
		}
		id := di(doc, "id")
		desc := ds(doc, "description")
		if len([]rune(desc)) > 40 {
			desc = string([]rune(desc)[:40]) + "…"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/fault-reports/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/fault-reports/delete", "id", strconv.FormatInt(id, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/fault-reports/%d/handle">
<input type="hidden" name="status" value="1"><input name="remark" placeholder="备注"><button class="btn btn-sm">处理中</button></form>
<form class="inline" method="POST" action="/admin/fault-reports/%d/handle"><input type="hidden" name="status" value="2"><button class="btn btn-sm">完成</button></form>
<form class="inline" method="POST" action="/admin/fault-reports/%d/handle"><input type="hidden" name="status" value="3"><input name="remark" placeholder="驳回原因"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id, id)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "report_no")), h(phone),
				h(lic), h(labels.FaultType(int(di(doc, "fault_type")))), h(desc),
				h(labels.FaultStatus(int(di(doc, "status")))), h(docTime(doc, "create_time")), h(ds(doc, "handle_remark")),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminFaultReportHandle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := id64(r.PathValue("id"))
	st, _ := strconv.Atoi(r.FormValue("status"))
	if st < 1 || st > 3 {
		st = 1
	}
	now := timefmt.Now()
	_, _ = a.DB.C("ev_fault_report").UpdateOne(a.DB.Ctx(), bson.M{"id": id}, bson.M{
		"$set": bson.M{"status": st, "handle_remark": r.FormValue("remark"), "handler": "管理员", "update_time": now},
		"$push": bson.M{"timeline": bson.M{
			"$each": []bson.M{{
				"status": st, "handler": "管理员", "remark": r.FormValue("remark"), "time": now,
			}},
			"$slice": -50,
		}},
	})
	if doc := a.one("ev_fault_report", bson.M{"id": id}); doc != nil {
		if carID := di(doc, "car_id"); carID > 0 {
			biz.SyncVehicleOpsStatus(a.DB, carID)
		}
	}
	redirectList(w, r, "/admin/fault-reports", "处理完成", true)
}
