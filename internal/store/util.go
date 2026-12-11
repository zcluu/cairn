package store

import (
	"crypto/sha256"
	"database/sql"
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

// scalar 读单列查询，省去每个调用点重复声明变量再 Scan。
func scalar[T any](db *sql.DB, q string, args ...any) (T, error) {
	var out T
	err := db.QueryRow(q, args...).Scan(&out)
	return out, err
}

// relTime 把 RFC3339 时间转成「今天 14:22 / 昨天 20:14 / 11-25 19:40」
func relTime(rfc string) string { return relTimeAt(rfc, false) }

// relTimeSec 同 relTime，但精确到秒，用于进展时间线。
func relTimeSec(rfc string) string { return relTimeAt(rfc, true) }

func relTimeAt(rfc string, withSec bool) string {
	layout := "15:04"
	if withSec {
		layout = "15:04:05"
	}
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return rfc
	}
	t = t.In(CST)
	switch dy := daysBetween(t, Now()); {
	case dy == 0:
		return "今天 " + t.Format(layout)
	case dy == 1:
		return "昨天 " + t.Format(layout)
	default:
		return t.Format("01-02 " + layout)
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
