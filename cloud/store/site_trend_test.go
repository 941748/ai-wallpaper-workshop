package store

import (
	"fmt"
	"testing"
	"time"
)

// TestSiteTrend 日/周/月粒度聚合: 周一对齐、UV去重、壁纸下载=img_dl+pick_dl 合并口径。
func TestSiteTrend(t *testing.T) {
	s, err := Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	at := func(d time.Time, hh int) string {
		return time.Date(d.Year(), d.Month(), d.Day(), hh, 0, 0, 0, d.Location()).Format(timeFmt)
	}
	ins := func(ts, kind, iph string) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO site_events(ts, kind, iph, ip) VALUES(?,?,?,'1.2.3.4')`,
			ts, kind, iph); err != nil {
			t.Fatal(err)
		}
	}
	// 今天: pv u1×2 + u2 (PV=3, UV=2), img_dl+pick_dl (WallDL=2), dl (ClientDL=1)
	ins(at(now, 9), "pv", "u1")
	ins(at(now, 10), "pv", "u1")
	ins(at(now, 11), "pv", "u2")
	ins(at(now, 12), "img_dl", "u1")
	ins(at(now, 13), "pick_dl", "h1")
	ins(at(now, 14), "dl", "h2")
	// 8 天前: pv u4 → 落上一周
	// 前月 25 日: 与下面 lastM(上月15)保证不同月——原"8天前"在月初会落进上月,
	// 与 lastM 撞同一个月桶导致 PV 断言漂移(2027-01-02 跨年时暴露)
	prevM25 := time.Date(now.Year(), now.Month(), 25, 0, 0, 0, 0, now.Location()).AddDate(0, -2, 0)
	ins(at(prevM25, 9), "pv", "u4")
	// 上月 15 日: pv u5 → 落上一月
	lastM := time.Date(now.Year(), now.Month(), 15, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
	ins(at(lastM, 9), "pv", "u5")

	toMap := func(rows []SiteTrendRow) map[string]SiteTrendRow {
		m := map[string]SiteTrendRow{}
		for _, r := range rows {
			m[r.Label] = r
		}
		return m
	}

	// day: 今天行口径全对
	days, err := s.SiteTrend("day")
	if err != nil {
		t.Fatal(err)
	}
	dm := toMap(days)
	today := now.Format("2006-01-02")
	d, ok := dm[today]
	if !ok {
		t.Fatalf("day 缺今天行 %s: %v", today, days)
	}
	if d.PV != 3 || d.UV != 2 || d.WallDL != 2 || d.ClientDL != 1 {
		t.Fatalf("day 今天行: %+v (want PV3 UV2 Wall2 Client1)", d)
	}

	// week: 今天归本周一(周一=本周, 周日=本周), 8天前归上一周
	weeks, err := s.SiteTrend("week")
	if err != nil {
		t.Fatal(err)
	}
	wm := toMap(weeks)
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	thisMon := now.AddDate(0, 0, -(wd - 1)).Format("2006-01-02")
	w, ok := wm[thisMon]
	if !ok {
		t.Fatalf("week 缺本周行 %s: %v", thisMon, weeks)
	}
	if w.PV != 3 || w.UV != 2 {
		t.Fatalf("week 本周行: %+v (今天3pv/2uv)", w)
	}
	lastMon := thisMon
	if len(wm) >= 2 {
		// 8天前那条必须在另一周且 PV=1
		found := false
		for label, r := range wm {
			if label != thisMon && r.PV == 1 && r.UV == 1 {
				found = true
			}
		}
		if !found {
			t.Fatalf("week 应含上一周 PV=1 行: %v (lastMon=%s)", weeks, lastMon)
		}
	} else {
		t.Fatalf("week 至少 2 行(本周+8天前): %v", weeks)
	}

	// month: 上月15日行 PV=1
	months, err := s.SiteTrend("month")
	if err != nil {
		t.Fatal(err)
	}
	mm := toMap(months)
	lmLabel := fmt.Sprintf("%04d-%02d", lastM.Year(), int(lastM.Month()))
	m, ok := mm[lmLabel]
	if !ok || m.PV != 1 {
		t.Fatalf("month 缺上月行 %s: %v", lmLabel, months)
	}
}
