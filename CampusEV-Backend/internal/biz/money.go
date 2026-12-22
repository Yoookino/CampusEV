package biz

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// YuanToFen 把已经按现有规则收成两位小数的元换成整数分。
func YuanToFen(yuan float64) int64 {
	return int64(math.Round(Round2(yuan) * 100))
}

// FenToYuan 把库内整数分换成接口使用的元。
func FenToYuan(fen int64) float64 {
	return float64(fen) / 100
}

// Fen 读取已结算金额。切换后这些字段只接受整数分，不把旧的元浮点当成余额。
func Fen(doc bson.M, key string) int64 {
	if doc == nil || doc[key] == nil {
		return 0
	}
	return asFen(doc[key])
}

// SubFen 读取嵌套文档中的整数分。
func SubFen(doc bson.M, key, field string) int64 {
	return Fen(store.Sub(doc, key), field)
}

// Yuan 把库内整数分读成元，供接口和管理端展示。
func Yuan(doc bson.M, key string) float64 {
	return FenToYuan(Fen(doc, key))
}

// SubYuan 读取嵌套整数分并换成元。
func SubYuan(doc bson.M, key, field string) float64 {
	return FenToYuan(SubFen(doc, key, field))
}

func asFen(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int:
		return int64(n)
	default:
		return 0
	}
}

// AggFen 读取聚合结果里的整数分。$sum 可能返回 long 或整值 double，不把旧的元浮点当成余额。
func AggFen(doc bson.M, key string) int64 {
	if doc == nil || doc[key] == nil {
		return 0
	}
	switch n := doc[key].(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int:
		return int64(n)
	case float64:
		if n == math.Trunc(n) {
			return int64(n)
		}
		return 0
	default:
		return 0
	}
}

// ChargeFee 按现有顺序计算电费、服务费和总额，单位仍是元。
// 乘法保持 float64，依次 round2(qty*price)、round2(qty*0.2)、round2(elec+svc)。
func ChargeFee(qty, price float64) (elec, svc, total float64) {
	elec = Round2(qty * price)
	svc = Round2(qty * 0.2)
	total = Round2(elec + svc)
	return
}

// ChargeFeeFen 把 ChargeFee 的元结果换成整数分。
func ChargeFeeFen(qty, price float64) (elec, svc, total int64) {
	e, s, t := ChargeFee(qty, price)
	return YuanToFen(e), YuanToFen(s), YuanToFen(t)
}

// PriceFloat 把电价转成计费用的 float64。Decimal128 先取十进制文本再解析，避免先收成两位。
func PriceFloat(v any) float64 {
	switch n := v.(type) {
	case primitive.Decimal128:
		f, _ := strconv.ParseFloat(n.String(), 64)
		return f
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	default:
		return 0
	}
}

// DocPrice 读取文档中的电价，单位仍是元/千瓦时。
func DocPrice(doc bson.M, key string) float64 {
	if doc == nil {
		return 0
	}
	return PriceFloat(doc[key])
}

// PriceJSON 把电价转成接口 JSON 数字。用 Decimal128 的十进制文本，避免中间舍入丢掉第三位。
func PriceJSON(v any) float64 {
	return PriceFloat(v)
}

// DecimalFromText 用原始十进制文本构造 Decimal128。
func DecimalFromText(text string) (primitive.Decimal128, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return primitive.Decimal128{}, fmt.Errorf("电价不能为空")
	}
	d, err := primitive.ParseDecimal128(text)
	if err != nil {
		return primitive.Decimal128{}, fmt.Errorf("电价无效")
	}
	return d, nil
}

// DecimalFromFloat 把旧 double 按最短十进制文本写成 Decimal128。
func DecimalFromFloat(v float64) primitive.Decimal128 {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	d, err := primitive.ParseDecimal128(text)
	if err != nil {
		d, _ = primitive.ParseDecimal128("0")
	}
	return d
}

// PriceText 返回电价的原始十进制文本，供管理端表单回显。
func PriceText(v any) string {
	switch n := v.(type) {
	case primitive.Decimal128:
		return n.String()
	case nil:
		return ""
	default:
		return strconv.FormatFloat(PriceFloat(v), 'f', -1, 64)
	}
}

// CopyPrice 复制电价存值。已是 Decimal128 时原样保留，旧 double 按最短十进制文本转换。
func CopyPrice(v any) any {
	switch n := v.(type) {
	case primitive.Decimal128:
		return n
	case nil:
		return DecimalFromFloat(0)
	default:
		return DecimalFromFloat(PriceFloat(n))
	}
}

// ExactFen 判断元金额能否精确换成分。不能精确换算时返回 false，调用方应列出并停止。
func ExactFen(yuan float64) (int64, bool) {
	scaled := yuan * 100
	fen := math.Round(scaled)
	if math.Abs(scaled-fen) > 1e-6 {
		return 0, false
	}
	return int64(fen), true
}
