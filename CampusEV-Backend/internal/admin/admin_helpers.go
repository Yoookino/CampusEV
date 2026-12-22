package admin

import (
	"database/sql"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"html/template"

	"go.mongodb.org/mongo-driver/bson"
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
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_school", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "id"), 10), ds(doc, "name")})
	}
	return opts
}

func (a *Admin) selectCampuses() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_campus", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "id"), 10), ds(doc, "name")})
	}
	return opts
}

func (a *Admin) selectUsers() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("sys_user", bson.M{}, bson.D{{Key: "user_id", Value: -1}}, 500) {
		phone := ds(doc, "phonenumber")
		nick := ds(doc, "nick_name")
		label := phone
		if nick != "" {
			label = phone + " / " + nick
		}
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "user_id"), 10), label})
	}
	return opts
}

func (a *Admin) selectVehicles() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_vehicle", bson.M{}, bson.D{{Key: "car_id", Value: -1}}, 500) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "car_id"), 10), fmt.Sprintf("%s %s", ds(doc, "license_tag"), ds(doc, "car_name"))})
	}
	return opts
}

func (a *Admin) selectStations() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_station", bson.M{}, bson.D{{Key: "station_id", Value: 1}}, 0) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "station_id"), 10), ds(doc, "station_name")})
	}
	return opts
}

func (a *Admin) selectPiles() []SelectOption {
	type pileOpt struct {
		id    int64
		label string
	}
	var items []pileOpt
	for _, st := range a.docs("ev_station", bson.M{}, bson.D{{Key: "station_id", Value: 1}}, 0) {
		sn := ds(st, "station_name")
		for _, p := range store.SubList(st, "piles") {
			items = append(items, pileOpt{id: di(p, "pile_id"), label: sn + " / " + ds(p, "pile_no")})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id > items[j].id })
	if len(items) > 500 {
		items = items[:500]
	}
	opts := []SelectOption{{"", "—"}}
	for _, it := range items {
		opts = append(opts, SelectOption{strconv.FormatInt(it.id, 10), it.label})
	}
	return opts
}

func (a *Admin) selectBatteries() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_battery", bson.M{}, bson.D{{Key: "battery_id", Value: -1}}, 500) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "battery_id"), 10), ds(doc, "battery_no")})
	}
	return opts
}

func (a *Admin) selectMaintStations() []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_maintenance_station", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "id"), 10), ds(doc, "service_station_name")})
	}
	return opts
}

func (a *Admin) selectRFIDPasses(activeOnly bool) []SelectOption {
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_rfid_pass", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		if activeOnly && di(doc, "status") != 1 {
			continue
		}
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "id"), 10), ds(doc, "pass_no")})
	}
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
	opts := []SelectOption{{"", "—"}}
	for _, doc := range a.docs("ev_credit_rule", bson.M{"enabled": 1}, bson.D{{Key: "id", Value: 1}}, 0) {
		opts = append(opts, SelectOption{strconv.FormatInt(di(doc, "id"), 10), fmt.Sprintf("%s (-%d)", ds(doc, "name"), di(doc, "points"))})
	}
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

func ensureCreditWallet(db *store.DB, uid int64) error {
	if err := biz.EnsureWallet(db, uid); err != nil {
		return err
	}
	_, err := biz.EnsureCreditAccount(db, uid)
	return err
}
