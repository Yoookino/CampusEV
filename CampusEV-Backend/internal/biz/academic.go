package biz

import (
	"fmt"
	"time"
)

func CurrentAcademicYear(t time.Time) string {
	y := t.Year()
	if t.Month() >= time.September {
		return fmtYearPair(y)
	}
	return fmtYearPair(y - 1)
}

func fmtYearPair(start int) string {
	return fmt.Sprintf("%d-%d", start, start+1)
}

func NextResetDate(t time.Time) string {
	y := t.Year()
	if t.Month() > time.September || (t.Month() == time.September && t.Day() >= 1) {
		y++
	}
	return fmt.Sprintf("%d-09-01", y)
}