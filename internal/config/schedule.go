package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 工作时间自动开关功能的默认时段与时间格式。
const (
	defaultScheduleStart = "09:00"
	defaultScheduleEnd   = "18:00"
)

// canonicalClock 把用户可读的时间文本（"9:00"、"09:00" 等）规范化为
// "HH:MM" 形式。无法解析或越界时返回 false。
func canonicalClock(v string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(v), ":")
	if len(parts) != 2 {
		return "", false
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return "", false
	}
	m, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return "", false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, m), true
}

// normalizeClock 规范化时间字段；空值或非法值回退到 fallback。
func normalizeClock(v, fallback string) string {
	if c, ok := canonicalClock(v); ok {
		return c
	}
	return fallback
}

// clockMinutes 把已规范化的 "HH:MM" 转为当天分钟数。
func clockMinutes(v string) (int, bool) {
	c, ok := canonicalClock(v)
	if !ok {
		return 0, false
	}
	h, _ := strconv.Atoi(c[:2])
	m, _ := strconv.Atoi(c[3:])
	return h*60 + m, true
}

// InSchedule 报告 now（按其自身时区，生产环境中为本地时间）是否落在
// Settings 配置的工作时间段内。未启用工作时间表时始终返回 false。
//
// 区间为左闭右开 [开始, 结束)。开始时间晚于结束时间表示跨夜时段
// （例如 22:00–06:00）。开始与结束相同视为空时段，不自动运行。
func (s Settings) InSchedule(now time.Time) bool {
	if !s.ScheduleEnabled {
		return false
	}
	start, ok := clockMinutes(normalizeClock(s.ScheduleStart, defaultScheduleStart))
	if !ok {
		return false
	}
	end, ok := clockMinutes(normalizeClock(s.ScheduleEnd, defaultScheduleEnd))
	if !ok {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	switch {
	case start < end:
		return cur >= start && cur < end
	case start > end:
		return cur >= start || cur < end
	default:
		return false
	}
}
