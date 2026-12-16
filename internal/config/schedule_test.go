package config

import (
	"encoding/json"
	"testing"
	"time"
)

func TestScheduleDefaults(t *testing.T) {
	s := Default()
	if s.ScheduleEnabled {
		t.Fatal("默认不应启用工作时间表")
	}
	if len(s.ScheduleRanges) != 1 || s.ScheduleRanges[0].Start != "09:00" || s.ScheduleRanges[0].End != "18:00" {
		t.Fatalf("默认时段 = %+v，应为 09:00–18:00 单区间", s.ScheduleRanges)
	}
}

func TestWithDefaultsNormalizesScheduleClock(t *testing.T) {
	s := Default()
	s.ScheduleRanges = []ScheduleRange{
		{Start: "9:5", End: "12:0"},
		{Start: "13:30", End: "7:30"},
	}
	got := s.withDefaults()
	want := []ScheduleRange{{Start: "09:05", End: "12:00"}, {Start: "13:30", End: "07:30"}}
	if len(got.ScheduleRanges) != len(want) {
		t.Fatalf("时段数量 = %d，应为 %d", len(got.ScheduleRanges), len(want))
	}
	for i := range want {
		if got.ScheduleRanges[i] != want[i] {
			t.Fatalf("时间段 %d = %+v，应为 %+v", i, got.ScheduleRanges[i], want[i])
		}
	}

	// 非法或缺失值回退到默认时段。
	s = Default()
	s.ScheduleRanges = []ScheduleRange{{Start: "", End: "25:00"}}
	got = s.withDefaults()
	if got.ScheduleRanges[0].Start != "09:00" || got.ScheduleRanges[0].End != "18:00" {
		t.Fatalf("非法时间未回退默认：%+v", got.ScheduleRanges[0])
	}

	// 空列表回退为默认单区间。
	s = Default()
	s.ScheduleRanges = nil
	got = s.withDefaults()
	if len(got.ScheduleRanges) != 1 || got.ScheduleRanges[0].Start != "09:00" || got.ScheduleRanges[0].End != "18:00" {
		t.Fatalf("空时段列表未回退默认：%+v", got.ScheduleRanges)
	}
}

func TestInSchedule(t *testing.T) {
	at := func(h, m int) time.Time {
		return time.Date(2026, 9, 15, h, m, 0, 0, time.UTC)
	}
	tests := []struct {
		name     string
		enabled  bool
		ranges   []ScheduleRange
		now      time.Time
		expected bool
	}{
		{"disabled inside window", false, []ScheduleRange{{"09:00", "18:00"}}, at(10, 0), false},
		{"day before start", true, []ScheduleRange{{"09:00", "18:00"}}, at(8, 59), false},
		{"day at start", true, []ScheduleRange{{"09:00", "18:00"}}, at(9, 0), true},
		{"day inside", true, []ScheduleRange{{"09:00", "18:00"}}, at(13, 30), true},
		{"day last minute", true, []ScheduleRange{{"09:00", "18:00"}}, at(17, 59), true},
		{"day at end", true, []ScheduleRange{{"09:00", "18:00"}}, at(18, 0), false},
		{"overnight before start", true, []ScheduleRange{{"22:00", "06:00"}}, at(21, 59), false},
		{"overnight at start", true, []ScheduleRange{{"22:00", "06:00"}}, at(22, 0), true},
		{"overnight late", true, []ScheduleRange{{"22:00", "06:00"}}, at(23, 59), true},
		{"overnight midnight", true, []ScheduleRange{{"22:00", "06:00"}}, at(0, 0), true},
		{"overnight early morning", true, []ScheduleRange{{"22:00", "06:00"}}, at(5, 59), true},
		{"overnight at end", true, []ScheduleRange{{"22:00", "06:00"}}, at(6, 0), false},
		{"overnight midday", true, []ScheduleRange{{"22:00", "06:00"}}, at(12, 0), false},
		{"equal times empty", true, []ScheduleRange{{"09:00", "09:00"}}, at(9, 0), false},
		{"invalid clock falls back to defaults", true, []ScheduleRange{{"", "bad"}}, at(10, 0), true},
		{"loose spacing normalizes", true, []ScheduleRange{{" 9 : 5 ", " 12 : 0 "}}, at(9, 5), true},
		{"loose spacing before start", true, []ScheduleRange{{" 9 : 5 ", " 12 : 0 "}}, at(9, 4), false},
		{"invalid start falls back default start", true, []ScheduleRange{{"bad", "11:00"}}, at(9, 30), true},
		{"invalid start before default start", true, []ScheduleRange{{"bad", "11:00"}}, at(8, 59), false},
		{"invalid end falls back default end", true, []ScheduleRange{{"10:00", "bad"}}, at(17, 0), true},
		{"invalid end after default end", true, []ScheduleRange{{"10:00", "bad"}}, at(18, 0), false},
		{"multi morning at start", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(9, 0), true},
		{"multi morning end", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(12, 0), false},
		{"multi lunch gap", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(12, 30), false},
		{"multi afternoon start", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(13, 0), true},
		{"multi afternoon inside", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(17, 59), true},
		{"multi afternoon end", true, []ScheduleRange{{"09:00", "12:00"}, {"13:00", "18:00"}}, at(18, 0), false},
		{"multi with overnight", true, []ScheduleRange{{"09:00", "12:00"}, {"22:00", "06:00"}}, at(23, 0), true},
		{"multi overnight gap", true, []ScheduleRange{{"09:00", "12:00"}, {"22:00", "06:00"}}, at(15, 0), false},
		{"empty ranges fall back", true, nil, at(10, 0), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Default()
			s.ScheduleEnabled = tc.enabled
			s.ScheduleRanges = tc.ranges
			if got := s.InSchedule(tc.now); got != tc.expected {
				t.Fatalf("InSchedule(%s) = %v, want %v", tc.now.Format("15:04"), got, tc.expected)
			}
		})
	}
}

func TestClockParsingMatchesLooseCanonical(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantMin int
		ok      bool
	}{
		{"09:00", "09:00", 9 * 60, true},
		{"9:5", "09:05", 9*60 + 5, true},
		{" 9 : 5 ", "09:05", 9*60 + 5, true},
		{"23:59", "23:59", 23*60 + 59, true},
		{"24:00", "", 0, false},
		{"09:60", "", 0, false},
		{"bad", "", 0, false},
		{"", "", 0, false},
		{"1:2:3", "", 0, false},
		{"\t07:30\n", "07:30", 7*60 + 30, true},
	}
	for _, tc := range tests {
		got, ok := canonicalClock(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("canonicalClock(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
		mins, mok := clockMinutes(tc.in)
		if mok != tc.ok || (mok && mins != tc.wantMin) {
			t.Errorf("clockMinutes(%q) = (%d, %v), want (%d, %v)", tc.in, mins, mok, tc.wantMin, tc.ok)
		}
	}
}

func TestSettingsCloneIsIndependent(t *testing.T) {
	s := Default()
	c := s.Clone()
	c.ScheduleRanges[0].Start = "10:00"
	if s.ScheduleRanges[0].Start != "09:00" {
		t.Fatalf("修改克隆后原设置被改动：%+v", s.ScheduleRanges[0])
	}
	if c.ScheduleRanges == nil || &c.ScheduleRanges[0] == &s.ScheduleRanges[0] {
		t.Fatal("Clone 应分配独立的 ScheduleRanges 切片")
	}
}

func TestMigrateLegacySchedule(t *testing.T) {
	legacy := []byte(`{"scheduleStart":"08:30","scheduleEnd":"17:30"}`)
	var s Settings
	if err := json.Unmarshal(legacy, &s); err != nil {
		t.Fatal(err)
	}
	s = migrateLegacySchedule(legacy, s).withDefaults()
	if len(s.ScheduleRanges) != 1 || s.ScheduleRanges[0].Start != "08:30" || s.ScheduleRanges[0].End != "17:30" {
		t.Fatalf("旧单时段未迁移：%+v", s.ScheduleRanges)
	}

	// 已有 scheduleRanges 时不迁移，保持新格式。
	modern := []byte(`{"scheduleStart":"08:30","scheduleEnd":"17:30","scheduleRanges":[{"start":"10:00","end":"11:00"}]}`)
	var m Settings
	if err := json.Unmarshal(modern, &m); err != nil {
		t.Fatal(err)
	}
	m = migrateLegacySchedule(modern, m).withDefaults()
	if len(m.ScheduleRanges) != 1 || m.ScheduleRanges[0].Start != "10:00" || m.ScheduleRanges[0].End != "11:00" {
		t.Fatalf("新格式被旧字段覆盖：%+v", m.ScheduleRanges)
	}
}
