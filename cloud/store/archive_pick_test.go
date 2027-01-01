package store

import (
	"testing"
	"time"
)

// TestArchivePicked m019 大神审美推荐: 勾选/取消、官网列表(推荐序)、仅推荐单查、面板分页筛选。
func TestArchivePicked(t *testing.T) {
	s, err := Open(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ins := func(id, pos, at string) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO archive
(job_id, user_id, kind, created_at, width, height, seed, positive, combo, workflow_id, oss_key, image_path)
VALUES(?, 'u1', 'gen', ?, 1344, 768, 1, ?, 'style/realism', 'std', ?, '')`,
			id, at, pos, "u/"+id+".jpg"); err != nil {
			t.Fatal(err)
		}
	}
	ins("a1", "晨湖云涌", "2026-12-01 10:00:00")
	ins("a2", "雪峰日落", "2026-12-02 10:00:00")
	ins("a3", "暖窗猫咪", "2026-12-03 10:00:00")

	// 初始: 无推荐
	if picks, err := s.ListPicks(60); err != nil || len(picks) != 0 {
		t.Fatalf("初始应无推荐: %v err=%v", picks, err)
	}
	// 勾选 a2、a1(a1 后勾 → 应排最前)
	if ok, err := s.TogglePick("a2", true); err != nil || !ok {
		t.Fatalf("勾选 a2: ok=%v err=%v", ok, err)
	}
	if ok, err := s.TogglePick("a1", true); err != nil || !ok {
		t.Fatalf("勾选 a1: ok=%v err=%v", ok, err)
	}
	picks, err := s.ListPicks(60)
	if err != nil || len(picks) != 2 {
		t.Fatalf("应 2 张推荐: %v err=%v", picks, err)
	}
	if picks[0].JobID != "a1" || picks[1].JobID != "a2" {
		t.Fatalf("推荐序应按勾选时间倒序(最新在前): %s, %s", picks[0].JobID, picks[1].JobID)
	}
	// PickOnly: 推荐的可查, 未推荐的 nil
	if p, err := s.PickOnly("a2"); err != nil || p == nil || !p.Picked {
		t.Fatalf("已推荐应可查: p=%v err=%v", p, err)
	}
	if p, err := s.PickOnly("a3"); err != nil || p != nil {
		t.Fatalf("未推荐应 nil: p=%v err=%v", p, err)
	}
	// 取消推荐 → 官网列表收缩
	if ok, err := s.TogglePick("a2", false); err != nil || !ok {
		t.Fatalf("取消 a2: ok=%v err=%v", ok, err)
	}
	if picks, _ := s.ListPicks(60); len(picks) != 1 || picks[0].JobID != "a1" {
		t.Fatalf("取消后应剩 a1: %v", picks)
	}
	// 面板分页: 全部 3 张 / 仅推荐 1 张 / 关键词搜
	rows, total, err := s.ListArchivePicked(1, 48, false, "")
	if err != nil || total != 3 || len(rows) != 3 {
		t.Fatalf("全部: total=%d n=%d err=%v", total, len(rows), err)
	}
	for _, r := range rows {
		if r.WorkflowID != "std" {
			t.Fatalf("应读回 workflow_id: %q", r.WorkflowID)
		}
	}
	rows, total, err = s.ListArchivePicked(1, 48, true, "")
	if err != nil || total != 1 || rows[0].JobID != "a1" {
		t.Fatalf("仅推荐: total=%d rows=%v err=%v", total, rows, err)
	}
	rows, total, err = s.ListArchivePicked(1, 48, false, "雪峰")
	if err != nil || total != 1 || rows[0].JobID != "a2" {
		t.Fatalf("关键词搜: total=%d rows=%v err=%v", total, rows, err)
	}
	// 分页: size=2 第 2 页只有 1 条
	rows, total, err = s.ListArchivePicked(2, 2, false, "")
	if err != nil || total != 3 || len(rows) != 1 {
		t.Fatalf("分页第2页: total=%d n=%d err=%v", total, len(rows), err)
	}
	// 不存在的 id: Toggle 返回 false
	if ok, _ := s.TogglePick("nope", true); ok {
		t.Fatal("不存在的归档不应可勾选")
	}
}

// TestPickDLThrottled 限流窗口: 窗口内满3张→true, 全是超窗旧事件→false, 空IP→false。
func TestPickDLThrottled(t *testing.T) {
	s, err := Open(t.TempDir() + "/r.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ins := func(ts, ip string) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO site_events(ts, kind, iph, ip) VALUES(?, 'pick_dl', 'h', ?)`, ts, ip); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	old := now.Add(-11 * time.Minute).Format(timeFmt)
	fresh := now.Format(timeFmt)

	// 超窗旧事件 3 条 → 不限流
	for i := 0; i < 3; i++ {
		ins(old, "9.9.9.9")
	}
	if ok, err := s.PickDLThrottled("9.9.9.9", 10*time.Minute, 3); err != nil || ok {
		t.Fatalf("超窗旧事件不应限流: ok=%v err=%v", ok, err)
	}
	// 窗口内 2 条 → 不限流; 补第 3 条 → 限流
	ins(fresh, "8.8.8.8")
	ins(fresh, "8.8.8.8")
	if ok, _ := s.PickDLThrottled("8.8.8.8", 10*time.Minute, 3); ok {
		t.Fatal("2 条不应限流")
	}
	ins(fresh, "8.8.8.8")
	if ok, err := s.PickDLThrottled("8.8.8.8", 10*time.Minute, 3); err != nil || !ok {
		t.Fatalf("3 条应限流: ok=%v err=%v", ok, err)
	}
	// 其他 IP 不受影响; 空 IP fail-open
	if ok, _ := s.PickDLThrottled("7.7.7.7", 10*time.Minute, 3); ok {
		t.Fatal("其他 IP 不应被限")
	}
	if ok, _ := s.PickDLThrottled("", 10*time.Minute, 3); ok {
		t.Fatal("空 IP 应放行")
	}
}
