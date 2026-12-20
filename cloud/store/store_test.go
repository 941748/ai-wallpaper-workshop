package store

import (
	"encoding/json"
	"testing"
	"time"
)

// TestPregenTableMigrationFromV1 复现线上场景: 旧库 pregen 表(主键 user_id, 无 created_at 列)
// 打开时应被安全重建为新结构(主键 job_id), 且后续多单写入正常。
// 版本化迁移下, 真正的旧生产库不含 schema_version 表 → 视为版本 0, 顺序重放全部迁移;
// 故此处一并删除 schema_version, 忠实模拟早于版本化迁移的线上库。
func TestPregenTableMigrationFromV1(t *testing.T) {
	path := t.TempDir() + "/m.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// 构造旧结构: 替换为旧版 DDL(照抄线上旧表)
	if _, err := s.db.Exec(`DROP TABLE pregen`); err != nil {
		t.Fatal(err)
	}
	oldDDL := `CREATE TABLE pregen (
  user_id         TEXT PRIMARY KEY,
  profile_version INTEGER NOT NULL,
  job_id          TEXT,
  ready           INTEGER NOT NULL DEFAULT 0,
  positive        TEXT,
  negative        TEXT,
  combo           TEXT,
  seed            INTEGER,
  workflow_id     TEXT,
  width           INTEGER,
  height          INTEGER,
  image_path      TEXT,
  updated_at      TEXT NOT NULL
)`
	if _, err := s.db.Exec(oldDDL); err != nil {
		t.Fatal(err)
	}
	// 删除版本表, 模拟早于版本化迁移的线上旧库(重开时 cur=0 → 全部迁移重放)
	if _, err := s.db.Exec(`DROP TABLE schema_version`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	// 重开: 迁移应自动完成且不报错(旧代码此处因索引引用 created_at 导致崩溃)
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen after old schema: %v", err)
	}
	defer s2.Close()
	var pk string
	if err := s2.db.QueryRow(`SELECT name FROM pragma_table_info('pregen') WHERE pk>0 LIMIT 1`).Scan(&pk); err != nil || pk != "job_id" {
		t.Fatalf("pk=%q err=%v, want job_id", pk, err)
	}
	// 迁移后多单写入正常
	if err := s2.InsertPregen(Pregen{UserID: "u1", ProfileVersion: 1, JobID: "j1"}); err != nil {
		t.Fatal(err)
	}
	if err := s2.InsertPregen(Pregen{UserID: "u1", ProfileVersion: 1, JobID: "j2"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s2.CountPregens("u1"); n != 2 {
		t.Fatalf("count=%d want 2", n)
	}
}

// TestProfileSnapshotPacksRoundTrip 画像快照 packs 字段三态往返:
// ""(旧快照无值)/"[]"(显式清空)/'["写实美女"]'(选中) 必须原样回读,
// 否则服务端主动预生成会丢包(乱出非偏好题材)。
func TestProfileSnapshotPacksRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cases := []string{"", "[]", `["写实美女","自然山河"]`}
	for _, packs := range cases {
		if err := s.SaveProfileSnapshot(ProfileSnapshot{
			UserID: "u_t", ProfileVersion: 3, Profile: `{"style/realism":0.9}`,
			Packs: packs, ScreenW: 1920, ScreenH: 1080,
		}); err != nil {
			t.Fatalf("save packs=%q: %v", packs, err)
		}
		got, err := s.LoadProfileSnapshot("u_t")
		if err != nil || got == nil {
			t.Fatalf("load packs=%q: %v", packs, err)
		}
		if got.Packs != packs {
			t.Errorf("packs round trip = %q, want %q", got.Packs, packs)
		}
		if got.ProfileVersion != 3 || got.ScreenW != 1920 {
			t.Errorf("other fields mangled: %+v", got)
		}
	}
}

// TestM008DeviceDedupAndAttrs 迁移 v8: 存量重复设备行先去重再建唯一索引(索引先于去重会崩),
// 旧设备回填 type=pc, AddDevice 幂等, 属性 upsert 空值不覆盖, 屏幕/类型查询正确。
func TestM008DeviceDedupAndAttrs(t *testing.T) {
	path := t.TempDir() + "/m8.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// 撤索引+删版本号, 忠实模拟"有重复行的未迁移旧库"
	if _, err := s.db.Exec(`DROP INDEX idx_devices_du`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO devices(device,user_id,created_at)
VALUES('h1','u1','2026-01-01T00:00:00Z'),('h1','u1','2026-01-02T00:00:00Z'),('h2','u1','2026-01-03T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM schema_version`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(path) // 重放全部迁移 → v8
	if err != nil {
		t.Fatalf("迁移重放失败: %v", err)
	}
	defer s2.Close()
	var n int
	if err := s2.db.QueryRow(`SELECT COUNT(*) FROM devices`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("去重后应 2 行, got %d", n)
	}
	var typ string
	if err := s2.db.QueryRow(`SELECT device_type FROM devices WHERE device='h1'`).Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if typ != "pc" {
		t.Fatalf("存量设备应回填 pc, got %q", typ)
	}
	// AddDevice 幂等(唯一索引 + upsert)
	if err := s2.AddDevice("h1", "u1"); err != nil {
		t.Fatal(err)
	}
	if err := s2.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device='h1' AND user_id='u1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("AddDevice 应幂等, got %d", n)
	}
	// 属性 upsert: 首次写入 + 空值不覆盖
	if err := s2.UpsertDeviceAttrs(DeviceAttr{
		Device: "a1", UserID: "u1", Type: "android", Model: "Xiaomi 14",
		OS: "Android", OSVersion: "14", AppVer: "1.0.0", ScreenW: 1080, ScreenH: 2400,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s2.UpsertDeviceAttrs(DeviceAttr{Device: "a1", UserID: "u1"}); err != nil {
		t.Fatal(err)
	}
	rows, err := s2.AdminDeviceRows(10)
	if err != nil {
		t.Fatal(err)
	}
	var a1 *AdminDeviceRow
	for i := range rows {
		if rows[i].Device == "a1" {
			a1 = &rows[i]
		}
	}
	if a1 == nil || a1.Type != "android" || a1.Model != "Xiaomi 14" || a1.ScreenW != 1080 {
		t.Fatalf("空值覆盖了属性: %+v", a1)
	}
	// 类型判定与 PC 屏幕查询
	if ok, err := s2.DeviceIsAndroid("a1", "u1"); err != nil || !ok {
		t.Fatalf("DeviceIsAndroid: %v %v", ok, err)
	}
	if ok, _ := s2.DeviceIsAndroid("h1", "u1"); ok {
		t.Fatal("pc 设备不应判为安卓")
	}
	if w, h, _ := s2.RecentPCScreen("u1"); w != 0 || h != 0 {
		t.Fatalf("尚无带屏幕的 PC 设备: %dx%d", w, h)
	}
	if err := s2.UpsertDeviceAttrs(DeviceAttr{Device: "pc1", UserID: "u1", Type: "pc", ScreenW: 2240, ScreenH: 1400}); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := s2.RecentPCScreen("u1"); w != 2240 || h != 1400 {
		t.Fatalf("RecentPCScreen: %dx%d", w, h)
	}
	// TouchDeviceScreen
	if err := s2.TouchDeviceScreen("a1", "u1", 1080, 2400); err != nil {
		t.Fatal(err)
	}
	if err := s2.TouchDeviceScreen("ghost", "u1", 1, 1); err != nil {
		t.Fatalf("未登记设备 touch 不应报错: %v", err)
	}
}

// TestAgentState m017 心跳多行读写: 按 agent_id 分台互不覆盖、空版本保留原版本、
// 空 id 归 unknown(面板看板 KPI 数据源)。
func TestAgentState(t *testing.T) {
	s, err := Open(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if rows, err := s.AgentStates(); err != nil || len(rows) != 0 {
		t.Fatalf("初始应无心跳: rows=%v err=%v", rows, err)
	}
	if err := s.TouchAgent("pc-a", 100, "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchAgent("pc-b", 150, "v1.1.1"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.AgentStates()
	if err != nil || len(rows) != 2 {
		t.Fatalf("两台应并存: rows=%v err=%v", rows, err)
	}
	byID := map[string]AgentRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	if a := byID["pc-a"]; a.LastSeen != 100 || a.Version != "v1.2.0" {
		t.Fatalf("pc-a 心跳被覆盖: %+v", a)
	}
	if b := byID["pc-b"]; b.LastSeen != 150 || b.Version != "v1.1.1" {
		t.Fatalf("pc-b 心跳被覆盖: %+v", b)
	}
	// 空版本只刷时间、保留原版本
	if err := s.TouchAgent("pc-a", 200, ""); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.AgentStates()
	for _, r := range rows {
		if r.ID == "pc-a" && (r.LastSeen != 200 || r.Version != "v1.2.0") {
			t.Fatalf("空版本应保留原版本: %+v", r)
		}
	}
	// 空 agent_id 归一 unknown(异常调用防御)
	if err := s.TouchAgent("", 300, ""); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.AgentStates()
	found := false
	for _, r := range rows {
		if r.ID == "unknown" && r.LastSeen == 300 {
			found = true
		}
	}
	if !found {
		t.Fatalf("空 id 应落 unknown 行: %v", rows)
	}
}

// TestTaskWaitPolicy 任务等待策略(2026-11-17): queued/failed 在窗口内持续可认领,
// failed 须过重领冷却; 超过等待时长统一取消且不再可认领。
func TestTaskWaitPolicy(t *testing.T) {
	s, err := Open(t.TempDir() + "/w.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetTaskWait(24*time.Hour, 10*time.Minute)

	// a: 超过 24h 的 queued → 不可认领
	if err := s.CreateJob(Job{JobID: "job-a", UserID: "u1", Kind: "gen", Priority: "normal"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET created_at=? WHERE job_id='job-a'`,
		time.Now().Add(-25*time.Hour).Format(timeFmt)); err != nil {
		t.Fatal(err)
	}
	if j, err := s.ClaimNextJob("t1"); err != nil || j != nil {
		t.Fatalf("超时 queued 不应认领: j=%v err=%v", j, err)
	}

	// b: 新 queued → 可认领(running)
	if err := s.CreateJob(Job{JobID: "job-b", UserID: "u1", Kind: "gen", Priority: "normal"}); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimNextJob("t1")
	if err != nil || j == nil || j.JobID != "job-b" {
		t.Fatalf("新 queued 应可认领: j=%v err=%v", j, err)
	}

	// b 失败(刚失败) → 冷却内不可重领
	if err := s.SetJobStatus("job-b", "failed", "boom", ""); err != nil {
		t.Fatal(err)
	}
	if j, err := s.ClaimNextJob("t1"); err != nil || j != nil {
		t.Fatalf("冷却内 failed 不应重领: j=%v err=%v", j, err)
	}

	// 过冷却(回拨 updated_at) → 可重领
	if _, err := s.db.Exec(`UPDATE jobs SET updated_at=? WHERE job_id='job-b'`,
		time.Now().Add(-15*time.Minute).Format(timeFmt)); err != nil {
		t.Fatal(err)
	}
	j, err = s.ClaimNextJob("t1")
	if err != nil || j == nil || j.JobID != "job-b" {
		t.Fatalf("过冷却 failed 应可重领: j=%v err=%v", j, err)
	}

	// 超时取消: 仅 job-a(created 超窗) 被取消; 取消后 (failed+超窗) 不再可认领
	n, err := s.CancelTimedOutJobs()
	if err != nil || n != 1 {
		t.Fatalf("应恰好取消 1 个(超窗 job-a): n=%d err=%v", n, err)
	}
	var st, emsg string
	if err := s.db.QueryRow(`SELECT status, COALESCE(error,'') FROM jobs WHERE job_id='job-a'`).Scan(&st, &emsg); err != nil {
		t.Fatal(err)
	}
	if st != "failed" || emsg == "" {
		t.Fatalf("超时取消应标失败带原因: %s %q", st, emsg)
	}
	if j, err := s.ClaimNextJob("t1"); err != nil || j != nil {
		t.Fatalf("取消后不应再认领: j=%v err=%v", j, err)
	}
	// 防重入: 第二次 sweep 不再命中(否则每 tick 重复取消刷日志, 真机演练踩过)
	n, err = s.CancelTimedOutJobs()
	if err != nil || n != 0 {
		t.Fatalf("重复 sweep 应为 0: n=%d err=%v", n, err)
	}
}

// TestSchedStateAndCounts m016 调度心跳 + 队列即时计数(面板系统页数据源)。
func TestSchedStateAndCounts(t *testing.T) {
	s, err := Open(t.TempDir() + "/s.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok := s.SchedTick(); ok {
		t.Fatal("初始应无心跳")
	}
	if err := s.TouchSched(100); err != nil {
		t.Fatal(err)
	}
	ts, ok := s.SchedTick()
	if !ok || ts != 100 {
		t.Fatalf("心跳读回错: ts=%d ok=%v", ts, ok)
	}
	if err := s.TouchSched(200); err != nil {
		t.Fatal(err)
	}
	if ts, _ := s.SchedTick(); ts != 200 {
		t.Fatalf("心跳应被刷新: %d", ts)
	}
	if q, r, err := s.JobCounts(); err != nil || q != 0 || r != 0 {
		t.Fatalf("空表计数应为0: q=%d r=%d err=%v", q, r, err)
	}
	if err := s.CreateJob(Job{JobID: "c1", UserID: "u", Kind: "gen", Priority: "normal"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(Job{JobID: "c2", UserID: "u", Kind: "gen", Priority: "normal"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetJobStatus("c2", "running", "", ""); err != nil {
		t.Fatal(err)
	}
	if q, r, err := s.JobCounts(); err != nil || q != 1 || r != 1 {
		t.Fatalf("计数错: q=%d r=%d err=%v", q, r, err)
	}
}

// TestGenDailyByKind 按出图通道统计(池缓冲/直出): 只取窗口内 archive 完成量, kind 原样返回。
func TestGenDailyByKind(t *testing.T) {
	s, err := Open(t.TempDir() + "/k.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	today := time.Now().Format(timeFmt)
	old := time.Now().AddDate(0, 0, -40).Format(timeFmt)
	for _, r := range []struct{ id, kind, at string }{
		{"k-gen", "gen", today},
		{"k-pg", "pregen", today},
		{"k-old", "gen", old}, // 超 30 天窗口, 应被排除
	} {
		if _, err := s.db.Exec(`INSERT INTO archive(job_id,user_id,kind,created_at) VALUES(?,?,?,?)`,
			r.id, "u1", r.kind, r.at); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.GenDailyByKind(30)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, r := range rows {
		got[r.Source] += r.Total
	}
	if got["gen"] != 1 || got["pregen"] != 1 {
		t.Fatalf("窗口内应各1条: gen=%d pregen=%d (rows=%v)", got["gen"], got["pregen"], rows)
	}
	if len(rows) > 2 {
		t.Fatalf("超窗行不应出现: %v", rows)
	}
}

// TestLoadProfileSnapshotMigratesKeys 2026-11-27 维度归位: 快照读出时旧权重键迁移
// (服务端读路径统一在 LoadProfileSnapshot 归位, 下游采样/下发均见新键)。
func TestLoadProfileSnapshotMigratesKeys(t *testing.T) {
	s, err := Open(t.TempDir() + "/m.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveProfileSnapshot(ProfileSnapshot{
		UserID: "u_mig", ProfileVersion: 1,
		Profile: `{"style/cyberpunk":0.9,"palette/cinematic":0.6,"style/realism":0.5}`,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadProfileSnapshot("u_mig")
	if err != nil || got == nil {
		t.Fatalf("load: %v %v", got, err)
	}
	var w map[string]float64
	if err := json.Unmarshal([]byte(got.Profile), &w); err != nil {
		t.Fatal(err)
	}
	if w["subject/cyberpunk"] != 0.9 || w["composition/cinematic"] != 0.6 || w["style/realism"] != 0.5 {
		t.Fatalf("迁移结果: %v", w)
	}
	if _, ok := w["style/cyberpunk"]; ok {
		t.Fatalf("旧键未删: %v", w)
	}
}

// TestUpdateDeviceAppVer 方案B: 版本随任意请求头刷新——条件更新(同版本零写入)、
// 行不存在不建行、其他设备行不受影响。
func TestUpdateDeviceAppVer(t *testing.T) {
	s, err := Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.UpsertDeviceAttrs(DeviceAttr{
		Device: "d1", UserID: "u1", Type: "pc", AppVer: "1.0.0",
	}); err != nil {
		t.Fatal(err)
	}
	// 刷新到新版本
	if err := s.UpdateDeviceAppVer("d1", "u1", "1.2.13"); err != nil {
		t.Fatal(err)
	}
	var ver string
	if err := s.db.QueryRow(`SELECT app_version FROM devices WHERE device='d1' AND user_id='u1'`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != "1.2.13" {
		t.Fatalf("版本应刷新为 1.2.13, got %s", ver)
	}
	// 同版本再刷(条件更新零写入, 幂等无错)
	if err := s.UpdateDeviceAppVer("d1", "u1", "1.2.13"); err != nil {
		t.Fatalf("同版本刷新应幂等: %v", err)
	}
	// 幽灵设备: 不建行
	if err := s.UpdateDeviceAppVer("ghost", "u1", "9.9.9"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device='ghost'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("不存在的设备不应被创建, got %d", n)
	}
	// 他人设备行不受影响(按 device+user 匹配)
	if err := s.UpsertDeviceAttrs(DeviceAttr{Device: "d1", UserID: "u2", Type: "pc", AppVer: "0.9"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDeviceAppVer("d1", "u1", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT app_version FROM devices WHERE device='d1' AND user_id='u2'`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != "0.9" {
		t.Fatalf("他人同名设备行不应被改, got %s", ver)
	}
}

// TestAdminDeleteUserNoDeadlock 负责人 2026-11-30 两次复现: 删除用户后看板整页挂死。
// 根因 = AdminDeleteUser 内 trows(sqlite_master) 未关闭即嵌套 crows(PRAGMA),
// 而 Open 设 MaxOpenConns(1) → 内层查询永久等连接 → panel 连接池占死 → 全页面排队。
// 修复 = 单条 SQL 定位含 user_id 的表(pragma_table_info 表值函数), 杜绝嵌套。
func TestAdminDeleteUserNoDeadlock(t *testing.T) {
	s, err := Open(t.TempDir() + "/del.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// 造一个有出图记录的用户(走完整删除路径, 非空壳快路径)
	if _, err := s.db.Exec(`INSERT INTO users(user_id, token, created_at, last_active)
VALUES('u_del','tk','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO prompt_records(user_id, at, positive, negative, success)
VALUES('u_del','2026-01-02T00:00:00Z','p','n',1)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var derr error
	go func() {
		_, _, derr = s.AdminDeleteUser("u_del", true)
		close(done)
	}()
	select {
	case <-done:
		// 修复后: 正常返回
	case <-time.After(5 * time.Second):
		t.Fatal("AdminDeleteUser 死锁超时: 嵌套查询 × MaxOpenConns(1) 连接池被占死(负责人 11-30 复现的看板挂死根因)")
	}
	if derr != nil {
		t.Fatalf("AdminDeleteUser 返回错误: %v", derr)
	}
	// 验证删干净
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE user_id='u_del'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("用户应已删除, got %d", n)
	}
}
