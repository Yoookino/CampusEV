package biz

import "math"

func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// CalcScanFee 按次扫码：3 元含 20 分钟，超出每 10 分钟 1 元（不足 10 分钟按 10 分钟）
func CalcScanFee(mins float64) float64 {
	if mins <= 20 {
		return 3.00
	}
	extra := mins - 20
	blocks := int(math.Ceil(extra / 10))
	return Round2(3.0 + float64(blocks))
}