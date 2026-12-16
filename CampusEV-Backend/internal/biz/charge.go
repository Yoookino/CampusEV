package biz

import "math"

const (
	SlowPileKW        = 0.24
	FastPileKW        = 0.48
	DefaultBatteryKWh = 1.50
)

// PilePowerKW 返回电瓶车充电桩功率。容量 >= 3 视为旧的汽车桩数据，按快慢桩回落到电瓶车功率。
func PilePowerKW(rate int, capacity float64) float64 {
	if capacity > 0 && capacity < 3 {
		return capacity
	}
	if rate == 1 {
		return FastPileKW
	}
	return SlowPileKW
}

func BatteryKWh(capacity float64) float64 {
	if capacity <= 0 || capacity > 3 {
		return DefaultBatteryKWh
	}
	return capacity
}

// SessionKWh 按桩功率累计电量，单次不超过电池容量。
func SessionKWh(minutes, powerKW, batteryKWh float64) float64 {
	if minutes < 0 {
		minutes = 0
	}
	if powerKW <= 0 {
		powerKW = SlowPileKW
	}
	qty := minutes / 60 * powerKW
	cap := BatteryKWh(batteryKWh)
	if qty > cap {
		qty = cap
	}
	return math.Round(qty*100) / 100
}

func RemainingChargeMinutes(charged, batteryKWh, powerKW float64) float64 {
	if powerKW <= 0 {
		powerKW = SlowPileKW
	}
	left := BatteryKWh(batteryKWh) - charged
	if left <= 0 {
		return 0
	}
	return math.Round(left/powerKW*60*100) / 100
}
