package config

import (
	"strconv"
	"strings"
	"time"
)

// 工作时间自动开关功能的默认时段与时间格式。
const (
	defaultScheduleStart = "09:00"
	defaultScheduleEnd   = "18:00"
)

// ScheduleRange 是每日工作时段中的一个区间，格式 "HH:MM"，本地时间。
// 开始晚于结束表示跨夜时段（如 22:00–06:00）；开始与结束相同视为空区间。
type ScheduleRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// parseClockFast 解析规范形式的 "HH:MM"（恰好 5 个 ASCII 数字）。
// 命中时零分配；未命中返回 false，由调用方走宽松的慢路径。
func parseClockFast(v string) (h, m int, ok bool) {
	if len(v) != 5 || v[2] != ':' {
		return 0, 0, false
	}
	for _, i := range [...]int{0, 1, 3, 4} {
		if v[i] < '0' || v[i] > '9' {
			return 0, 0, false
		}
	}
	h = int(v[0]-'0')*10 + int(v[1]-'0')
	m = int(v[3]-'0')*10 + int(v[4]-'0')
	if h > 23 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// parseClock 解析时间文本并返回小时与分钟。先走零分配快路径，
// 再兼容 "9:5"、带空白等宽松输入。
func parseClock(v string) (h, m int, ok bool) {
	if h, m, ok = parseClockFast(v); ok {
		return h, m, true
	}
	parts := strings.Split(strings.TrimSpace(v), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	m, err = strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// canonicalClock 把用户可读的时间文本（"9:00"、"09:00" 等）规范化为
// "HH:MM" 形式。无法解析或越界时返回 false。
func canonicalClock(v string) (string, bool) {
	if _, _, ok := parseClockFast(v); ok {
		// 输入已是规范形式，无需重新构造字符串。
		return v, true
	}
	h, m, ok := parseClock(v)
	if !ok {
		return "", false
	}
	var buf [5]byte
	buf[0] = byte('0' + h/10)
	buf[1] = byte('0' + h%10)
	buf[2] = ':'
	buf[3] = byte('0' + m/10)
	buf[4] = byte('0' + m%10)
	return string(buf[:]), true
}

// normalizeClock 规范化时间字段；空值或非法值回退到 fallback。
func normalizeClock(v, fallback string) string {
	if c, ok := canonicalClock(v); ok {
		return c
	}
	return fallback
}

// clockMinutes 把时间文本转为当天分钟数。
func clockMinutes(v string) (int, bool) {
	h, m, ok := parseClock(v)
	if !ok {
		return 0, false
	}
	return h*60 + m, true
}

// clockInRange 报告 cur（当天分钟数）是否落在左闭右开区间 [start, end) 内。
func clockInRange(cur, start, end int) bool {
	switch {
	case start < end:
		return cur >= start && cur < end
	case start > end:
		// 跨夜区间：例如 22:00–06:00。
		return cur >= start || cur < end
	default:
		// 开始与结束相同：空区间，不自动运行。
		return false
	}
}

// normalizeScheduleRanges 规范化时间段列表：空列表回退为默认时段，
// 每个区间的时间统一为 "HH:MM"，非法时间回退为默认开始/结束时间。
func normalizeScheduleRanges(ranges []ScheduleRange) []ScheduleRange {
	if len(ranges) == 0 {
		return []ScheduleRange{{Start: defaultScheduleStart, End: defaultScheduleEnd}}
	}
	out := make([]ScheduleRange, len(ranges))
	for i, r := range ranges {
		out[i] = ScheduleRange{
			Start: normalizeClock(r.Start, defaultScheduleStart),
			End:   normalizeClock(r.End, defaultScheduleEnd),
		}
	}
	return out
}

// InSchedule 报告 now（按其自身时区，生产环境中为本地时间）是否落在
// Settings 配置的任一工作时间段内。未启用工作时间表时始终返回 false。
//
// 每个区间为左闭右开 [开始, 结束)。开始时间晚于结束时间表示跨夜时段
// （例如 22:00–06:00）。开始与结束相同视为空区间，不自动运行。
func (s Settings) InSchedule(now time.Time) bool {
	if !s.ScheduleEnabled {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if len(s.ScheduleRanges) == 0 {
		return clockInRange(cur, 9*60, 18*60)
	}
	// 直接遍历原始配置：每秒 tick 都调用，避免为规范化复制切片。
	// 非法字段按逐个字段回退默认开始/结束时间，与 normalizeScheduleRanges
	// 的语义保持一致，因此不要求调用方先 Normalize。
	for _, r := range s.ScheduleRanges {
		start, ok := clockMinutes(r.Start)
		if !ok {
			start = 9 * 60
		}
		end, ok := clockMinutes(r.End)
		if !ok {
			end = 18 * 60
		}
		if clockInRange(cur, start, end) {
			return true
		}
	}
	return false
}
