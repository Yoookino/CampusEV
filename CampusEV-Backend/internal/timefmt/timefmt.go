package timefmt

import "time"

// Format 统一时间格式 yyyy-MM-dd HH:mm:ss
func Format(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05")
}

func Now() time.Time {
	// 截断到秒：MySQL DATETIME 会对小数秒四舍五入，可能把开始时间“进位”到未来
	return time.Now().In(time.Local).Truncate(time.Second)
}