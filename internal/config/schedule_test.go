package config

import (
	"testing"
	"time"
)

func TestScheduleDefaults(t *testing.T) {
	s := Default()
	if s.ScheduleEnabled {
		t.Fatal("默认不应启用工作时间表")
	}
	if s.ScheduleStart != "09:00" || s.ScheduleEnd != "18:00" {
		t.Fatalf("默认时段 = %q–%q，应为 09:00–18:00", s.ScheduleStart, s.ScheduleEnd)
	}
}

func TestWithDefaultsNormalizesScheduleClock(t *testing.T) {
	s := Default()
	s.ScheduleStart = "9:5"
	s.ScheduleEnd = "7:30"
	got := s.withDefaults()
	if got.ScheduleStart != "09:05" || got.ScheduleEnd != "07:30" {
		t.Fatalf("时间未规范化：%q–%q", got.ScheduleStart, got.ScheduleEnd)
	}

	// 非法或缺失值回退到默认时段。
	s = Default()
	s.ScheduleStart = ""
	s.ScheduleEnd = "25:00"
	got = s.withDefaults()
	if got.ScheduleStart != "09:00" || got.ScheduleEnd != "18:00" {
		t.Fatalf("非法时间未回退默认：%q–%q", got.ScheduleStart, got.ScheduleEnd)
	}
}

func TestInSchedule(t *testing.T) {
	at := func(h, m int) time.Time {
		return time.Date(2026, 9, 15, h, m, 0, 0, time.UTC)
	}
	tests := []struct {
		name     string
		enabled  bool
		start    string
		end      string
		now      time.Time
		expected bool
	}{
		{"disabled inside window", false, "09:00", "18:00", at(10, 0), false},
		{"day before start", true, "09:00", "18:00", at(8, 59), false},
		{"day at start", true, "09:00", "18:00", at(9, 0), true},
		{"day inside", true, "09:00", "18:00", at(13, 30), true},
		{"day last minute", true, "09:00", "18:00", at(17, 59), true},
		{"day at end", true, "09:00", "18:00", at(18, 0), false},
		{"overnight before start", true, "22:00", "06:00", at(21, 59), false},
		{"overnight at start", true, "22:00", "06:00", at(22, 0), true},
		{"overnight late", true, "22:00", "06:00", at(23, 59), true},
		{"overnight midnight", true, "22:00", "06:00", at(0, 0), true},
		{"overnight early morning", true, "22:00", "06:00", at(5, 59), true},
		{"overnight at end", true, "22:00", "06:00", at(6, 0), false},
		{"overnight midday", true, "22:00", "06:00", at(12, 0), false},
		{"equal times empty", true, "09:00", "09:00", at(9, 0), false},
		{"invalid clock falls back to defaults", true, "", "bad", at(10, 0), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Default()
			s.ScheduleEnabled = tc.enabled
			s.ScheduleStart = tc.start
			s.ScheduleEnd = tc.end
			if got := s.InSchedule(tc.now); got != tc.expected {
				t.Fatalf("InSchedule(%s) = %v, want %v", tc.now.Format("15:04"), got, tc.expected)
			}
		})
	}
}
