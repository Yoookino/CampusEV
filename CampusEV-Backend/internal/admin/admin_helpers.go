package admin

import (
	"database/sql"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/timefmt"
	"html/template"
)

type SelectOption struct {
	Value, Label string
}

type FilterField struct {
	Name, Label, Value, Type string
	Options                  []SelectOption
}

type DetailRow struct {
	Label, Value string
}

func esc(s string) string {
	return html.EscapeString(s)
}

func htmlCell(s string) string {
	return esc(s)
}

func flashFromRequest(r *http.Request) (msg string, ok bool) {
	msg = r.URL.Query().Get("msg")
	if msg == "" {
		return "", true
	}
	ok = r.URL.Query().Get("ok") != "0"
	return msg, ok
}

func (a *Admin) applyFlash(d *PageData, r *http.Request) {
	d.Message, d.MsgOK = flashFromRequest(r)
}

func redirectList(w http.ResponseWriter, r *http.Request, listPath, msg string, ok bool) {
	u := listPath
	if msg != "" {
		q := url.Values{}
		q.Set("msg", msg)
		if !ok {
			q.Set("ok", "0")
		}
		u = listPath + "?" + q.Encode()
	}
	http.Redirect(w, r, u, http.StatusFound)
}

func formInt(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func formInt64(s string) sql.NullInt64 {
	if strings.TrimSpace(s) == "" {
		return sql.NullInt64{}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: n, Valid: true}
}

func formFloat(s string, def float64) float64 {
	if s == "" {
		return def
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return n
}

func dtLocal(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02T15:04")
}

func dtFromForm(s string) sql.NullTime {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullTime{}
	}
	layouts := []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04:05"}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return sql.NullTime{Time: t, Valid: true}
		}
	}
	return sql.NullTime{}
}

func deleteConfirmForm(action, idField, id string) string {
	return fmt.Sprintf(`<form class="inline" method="POST" action="%s" onsubmit="return confirm('确定删除？')"><input type="hidden" name="%s" value="%s"><button class="btn btn-sm btn-danger" type="submit">删除</button></form>`,
		esc(action), esc(idField), esc(id))
}

func (a *Admin) selectSchools() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT id, name FROM ev_school ORDER BY id`)
	for rows.Next() {
		var id int
		var name string
		_ = rows.Scan(&id, &name)
		opts = append(opts, SelectOption{strconv.Itoa(id), name})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectCampuses() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT id, name FROM ev_campus ORDER BY id`)
	for rows.Next() {
		var id int
		var name string
		_ = rows.Scan(&id, &name)
		opts = append(opts, SelectOption{strconv.Itoa(id), name})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectUsers() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT user_id, phonenumber, nick_name FROM sys_user ORDER BY user_id DESC LIMIT 500`)
	for rows.Next() {
		var id int
		var phone, nick string
		_ = rows.Scan(&id, &phone, &nick)
		label := phone
		if nick != "" {
			label = phone + " / " + nick
		}
		opts = append(opts, SelectOption{strconv.Itoa(id), label})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectVehicles() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT car_id, license_tag, car_name FROM ev_vehicle ORDER BY car_id DESC LIMIT 500`)
	for rows.Next() {
		var id int
		var lic, name string
		_ = rows.Scan(&id, &lic, &name)
		opts = append(opts, SelectOption{strconv.Itoa(id), fmt.Sprintf("%s %s", lic, name)})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectStations() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT station_id, station_name FROM ev_station ORDER BY station_id`)
	for rows.Next() {
		var id int
		var name string
		_ = rows.Scan(&id, &name)
		opts = append(opts, SelectOption{strconv.Itoa(id), name})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectPiles() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT p.pile_id, p.pile_no, s.station_name FROM ev_pile p JOIN ev_station s ON p.station_id=s.station_id ORDER BY p.pile_id DESC LIMIT 500`)
	for rows.Next() {
		var id int
		var no, sn string
		_ = rows.Scan(&id, &no, &sn)
		opts = append(opts, SelectOption{strconv.Itoa(id), sn + " / " + no})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectBatteries() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT battery_id, battery_no FROM ev_battery ORDER BY battery_id DESC LIMIT 500`)
	for rows.Next() {
		var id int
		var no string
		_ = rows.Scan(&id, &no)
		opts = append(opts, SelectOption{strconv.Itoa(id), no})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectMaintStations() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT id, service_station_name FROM ev_maintenance_station ORDER BY id`)
	for rows.Next() {
		var id int
		var name string
		_ = rows.Scan(&id, &name)
		opts = append(opts, SelectOption{strconv.Itoa(id), name})
	}
	_ = rows.Close()
	return opts
}

func (a *Admin) selectRFIDPasses(activeOnly bool) []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	q := `SELECT id, pass_no, status FROM ev_rfid_pass ORDER BY id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, st int
		var no string
		_ = rows.Scan(&id, &no, &st)
		if activeOnly && st != 1 {
			continue
		}
		opts = append(opts, SelectOption{strconv.Itoa(id), no})
	}
	_ = rows.Close()
	return opts
}

func ff(name, label, value, typ string, opts []SelectOption) FormField {
	if typ == "" {
		typ = "text"
	}
	return FormField{Name: name, Label: label, Value: value, Type: typ, Options: opts}
}

func ffSelect(name, label, value string, opts []SelectOption) FormField {
	return ff(name, label, value, "select", opts)
}

func ffHidden(name, value string) FormField {
	return ff(name, "", value, "hidden", nil)
}

func plateNatureOpts() []SelectOption {
	return []SelectOption{
		{"1", "营运"}, {"2", "私人"},
	}
}

func vehicleStatusOpts() []SelectOption {
	return []SelectOption{
		{"1", "空闲"}, {"2", "骑行中"}, {"3", "充电中"}, {"4", "维修"}, {"5", "停用"},
	}
}

func vehicleStatusLabel(st int) string {
	for _, o := range vehicleStatusOpts() {
		if o.Value == strconv.Itoa(st) {
			return o.Label
		}
	}
	return strconv.Itoa(st)
}

func conditionLabelOpts() []SelectOption {
	return []SelectOption{
		{"经济型", "经济型"}, {"标准型", "标准型"}, {"豪华型", "豪华型"}, {"良好", "良好"},
	}
}

func (a *Admin) selectCreditRules() []SelectOption {
	var opts []SelectOption
	opts = append(opts, SelectOption{"", "—"})
	rows, _ := a.DB.Query(`SELECT id, name, points FROM ev_credit_rule WHERE enabled=1 ORDER BY id`)
	for rows.Next() {
		var id, pts int
		var name string
		_ = rows.Scan(&id, &name, &pts)
		opts = append(opts, SelectOption{strconv.Itoa(id), fmt.Sprintf("%s (-%d)", name, pts)})
	}
	_ = rows.Close()
	return opts
}

func maintStatusLabel(st int) string {
	switch st {
	case 0:
		return "已预约"
	case 1:
		return "维修中"
	case 2:
		return "待支付"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	default:
		return strconv.Itoa(st)
	}
}

func batteryStatusOpts() []SelectOption {
	return []SelectOption{
		{"1", "在库"}, {"2", "装车"}, {"3", "充电"}, {"4", "故障"},
	}
}

func tirePositionOpts() []SelectOption {
	return []SelectOption{
		{"左前", "左前"}, {"右前", "右前"}, {"左后", "左后"}, {"右后", "右后"},
	}
}

func warningLevelOpts() []SelectOption {
	return []SelectOption{{"0", "正常"}, {"1", "注意"}, {"2", "警告"}}
}

func faultTypeOpts() []SelectOption {
	return []SelectOption{
		{"1", "刹车"}, {"2", "车灯"}, {"3", "轮胎"}, {"4", "电池"}, {"5", "车架"}, {"6", "其他"},
	}
}

func faultStatusOpts() []SelectOption {
	return []SelectOption{
		{"0", "待处理"}, {"1", "处理中"}, {"2", "已完成"}, {"3", "已驳回"},
	}
}

func rfidStatusOpts() []SelectOption {
	return []SelectOption{
		{"0", "待审核"}, {"1", "生效"}, {"2", "已挂失"}, {"3", "已注销"},
	}
}

func userSexOpts() []SelectOption {
	return []SelectOption{{"0", "男"}, {"1", "女"}, {"2", "未知"}}
}

func userStatusOpts() []SelectOption {
	return []SelectOption{{"0", "正常"}, {"1", "停用"}}
}

func feeModeOpts() []SelectOption {
	return []SelectOption{{"BALANCE", "BALANCE"}, {"CARD", "CARD"}, {"RENT", "RENT"}}
}

func chargingOrderTypeOpts() []SelectOption {
	return []SelectOption{
		{"1", "进行中"}, {"2", "待支付"}, {"3", "已完成"}, {"4", "已取消"},
	}
}

func rideStatusOpts() []SelectOption {
	return []SelectOption{
		{"1", "骑行中"}, {"2", "待支付"}, {"3", "已完成"}, {"4", "已取消"},
	}
}

func maintStatusOpts() []SelectOption {
	return []SelectOption{
		{"0", "已预约"}, {"1", "维修中"}, {"2", "待支付"}, {"3", "已完成"}, {"4", "已取消"},
	}
}

func maintTypeOpts() []SelectOption {
	return []SelectOption{{"0", "常规保养"}, {"1", "车辆维修"}}
}

func creditCategoryOpts() []SelectOption {
	return []SelectOption{{"1", "危险行为"}, {"2", "违约行为"}}
}

func enabledOpts() []SelectOption {
	return []SelectOption{{"1", "启用"}, {"0", "停用"}}
}

func adminImgLink(path string) template.HTML {
	path = strings.TrimSpace(path)
	if path == "" {
		return h("")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return template.HTML(fmt.Sprintf(`<a href="%s" target="_blank" rel="noopener">查看</a>`, esc(path)))
}

func renderFormPage(a *Admin, w http.ResponseWriter, r *http.Request, nav, title, listURL, action string, fields []FormField) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = title
	d.Nav = nav
	d.ListURL = listURL
	d.FormAction = action
	d.FormFields = fields
	d.FormTitle = title
	a.applyFlash(&d, r)
	a.renderPage(w, "form", d)
}

func stationStatusOpts() []SelectOption {
	return []SelectOption{{"0", "营业"}, {"1", "停用"}}
}

func pileTypeOpts() []SelectOption {
	return []SelectOption{{"1", "直流"}, {"2", "交流"}}
}

func pileStateOpts() []SelectOption {
	return []SelectOption{
		{"1", "报警"}, {"2", "运行中"}, {"3", "空闲"}, {"5", "连接中"},
	}
}

func academicYearNow() string {
	return biz.CurrentAcademicYear(time.Now())
}

func ensureCreditWallet(tx *sql.Tx, uid int64) error {
	now := timefmt.Now()
	if _, err := tx.Exec(`INSERT INTO ev_wallet (user_id,balance,updated_at) VALUES (?,0,?) ON DUPLICATE KEY UPDATE user_id=user_id`, uid, now); err != nil {
		return err
	}
	ay := academicYearNow()
	_, err := tx.Exec(`INSERT INTO ev_credit_account (user_id,score,academic_year,updated_at) VALUES (?,100,?,?) ON DUPLICATE KEY UPDATE user_id=user_id`, uid, ay, now)
	return err
}