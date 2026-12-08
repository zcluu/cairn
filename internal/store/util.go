package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// relTime 把 RFC3339 时间转成「今天 14:22 / 昨天 20:14 / 11-25 19:40」
func relTime(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return rfc
	}
	t = t.In(CST)
	now := Now()
	dy := daysBetween(t, now)
	switch {
	case dy == 0:
		return "今天 " + t.Format("15:04")
	case dy == 1:
		return "昨天 " + t.Format("15:04")
	default:
		return t.Format("01-02 15:04")
	}
}

// relTimeSec 同 relTime，但精确到秒，用于进展时间线。
func relTimeSec(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return rfc
	}
	t = t.In(CST)
	dy := daysBetween(t, Now())
	switch {
	case dy == 0:
		return "今天 " + t.Format("15:04:05")
	case dy == 1:
		return "昨天 " + t.Format("15:04:05")
	default:
		return t.Format("01-02 15:04:05")
	}
}

func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, CST)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, CST)
	return int(db.Sub(da).Hours() / 24)
}

// DaysUntil 返回目标日期距今天的天数（负数为已过）。
func DaysUntil(date string) int {
	t, err := time.ParseInLocation("2006-01-02", date, CST)
	if err != nil {
		return 0
	}
	return daysBetween(Now(), t)
}
