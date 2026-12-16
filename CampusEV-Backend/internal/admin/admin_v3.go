package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"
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
	showAll := r.URL.Query().Get("all") == "1"
	q := `SELECT l.id,u.phonenumber,v.license_tag,l.order_type,l.order_id,l.locked_at,l.expire_at,l.status
		FROM ev_order_lock l JOIN sys_user u ON l.user_id=u.user_id JOIN ev_vehicle v ON l.vehicle_id=v.car_id WHERE 1=1`
	if !showAll {
		q += ` AND l.status=1`
	}
	q += ` ORDER BY l.id DESC LIMIT 100`
	now := time.Now().In(time.Local)
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, oid int64
		var orderType, phone, lic string
		var locked, expire time.Time
		var st int
		_ = rows.Scan(&id, &phone, &lic, &orderType, &oid, &locked, &expire, &st)
		remain := 0
		if st == 1 {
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
		otype := orderType
		if orderType == "ride" {
			otype = "骑行"
		} else if orderType == "charging" {
			otype = "充电"
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				template.HTML(strconv.FormatInt(id, 10)), template.HTML(phone), template.HTML(lic),
				template.HTML(otype), template.HTML(strconv.FormatInt(oid, 10)),
				template.HTML(timefmt.Format(locked)), template.HTML(timefmt.Format(expire)),
				template.HTML(strconv.Itoa(remain)), template.HTML(statusLabel),
			},
			Actions: actions,
		})
	}
	_ = rows.Close()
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
	q := `SELECT f.id,f.report_no,u.phonenumber,v.license_tag,f.fault_type,f.description,f.status,f.create_time,f.handle_remark,f.id
		FROM ev_fault_report f JOIN sys_user u ON f.user_id=u.user_id JOIN ev_vehicle v ON f.car_id=v.car_id WHERE 1=1`
	args := []any{}
	if stF != "" {
		q += ` AND f.status=?`
		args = append(args, stF)
	}
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (f.report_no LIKE ? OR f.description LIKE ? OR v.license_tag LIKE ? OR u.phonenumber LIKE ?)`
		args = append(args, like, like, like, like)
	}
	q += ` ORDER BY f.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, fid int64
		var no, phone, lic, desc, remark string
		var ft, status int
		var ct time.Time
		_ = rows.Scan(&id, &no, &phone, &lic, &ft, &desc, &status, &ct, &remark, &fid)
		if len(desc) > 40 {
			desc = desc[:40] + "…"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/fault-reports/edit?id=%d">编辑</a>`, fid)
		acts += deleteConfirmForm("/admin/fault-reports/delete", "id", strconv.FormatInt(fid, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/fault-reports/%d/handle">
<input type="hidden" name="status" value="1"><input name="remark" placeholder="备注"><button class="btn btn-sm">处理中</button></form>
<form class="inline" method="POST" action="/admin/fault-reports/%d/handle"><input type="hidden" name="status" value="2"><button class="btn btn-sm">完成</button></form>
<form class="inline" method="POST" action="/admin/fault-reports/%d/handle"><input type="hidden" name="status" value="3"><input name="remark" placeholder="驳回原因"><button class="btn btn-sm btn-danger">驳回</button></form>`, fid, fid, fid)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(no), h(phone),
				h(lic), h(labels.FaultType(ft)), h(desc),
				h(labels.FaultStatus(status)), h(timefmt.Format(ct)), h(remark),
			},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminFaultReportHandle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.PathValue("id")
	st, _ := strconv.Atoi(r.FormValue("status"))
	if st < 1 || st > 3 {
		st = 1
	}
	now := timefmt.Now()
	_, _ = a.DB.Exec(`UPDATE ev_fault_report SET status=?, handle_remark=?, handler='管理员', update_time=? WHERE id=?`,
		st, r.FormValue("remark"), now, id)
	var carID int64
	_ = a.DB.QueryRow(`SELECT car_id FROM ev_fault_report WHERE id=?`, id).Scan(&carID)
	if carID > 0 {
		biz.SyncVehicleOpsStatus(a.DB, carID)
	}
	redirectList(w, r, "/admin/fault-reports", "处理完成", true)
}