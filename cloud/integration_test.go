package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wallpaper/internal/config"
	"wallpaper/internal/pool"
	"wallpaper/internal/signals"
	"wallpaper/internal/tick"
)

// testJPEG 有效小图(与生产口径一致: 代理上传/落盘均为 JPEG; 代理模拟与内联完成器共用)。
func testJPEG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 1344, 768))
	for y := 0; y < 768; y += 8 {
		for x := 0; x < 1344; x += 8 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	return buf.Bytes()
}

// TestClientTickAgainstRealCloud 跨模块端到端:
// 真实 tick.RunOnce(注入桌面桩) ↔ 真实云服务(httptest) ↔ mock ComfyUI/LLM。
// 覆盖: 注册 → health → 策略同步 → prompts/next → generate → 轮询 → 下载 → 换壁纸 → 备用池补货/提货/命中 → 上报。
func TestClientTickAgainstRealCloud(t *testing.T) {
	llmMock := newMockLLM(t)
	defer llmMock.Close()
	ts := newTestServer(t, llmMock.URL, true)
	defer ts.srv.Close()

	userID, token := ts.register(t)

	// S3 模拟出图机代理: 领任务→本地落盘 JPEG→置 done(协议本身由 TestAgentRenderFlow 覆盖;
	// 此处直写避免"done 已可见但引用未补"的竞态, 图落本地使图片端点走离线回退)。
	agentStop := make(chan struct{})
	defer close(agentStop)
	go func() {
		tk := time.NewTicker(50 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-agentStop:
				return
			case <-tk.C:
			}
			job, err := ts.st.ClaimNextJob("test-agent")
			if err != nil || job == nil {
				continue
			}
			dir := "images"
			if job.Kind == "pregen" {
				dir = "pregen"
			}
			path := filepath.Join(ts.data, dir, job.JobID+".jpg")
			_ = os.WriteFile(path, testJPEG(), 0o644)
			_ = ts.st.SetJobStatus(job.JobID, "done", "", path)
			if job.Kind == "pregen" {
				_ = ts.st.SetPregenReady(job.JobID, path)
			} else {
				_ = ts.st.ArchiveJob(job.JobID)
			}
		}
	}()

	// 客户端数据目录
	clientDir := t.TempDir()
	if err := config.EnsureSubdirs(clientDir); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Initialized = true
	cfg.UserID = userID
	cfg.Token = token
	cfg.CloudURL = ts.srv.URL
	cfg.ProfileVer = 1
	cfg.TaskTickHours = 1 // 视为已修正, 测试中不触碰系统计划任务
	cfg.Satisfaction.IntervalDays = 3
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.Local)
	cfg.Satisfaction.NextAskAt = now.Add(48 * time.Hour).Format(time.RFC3339) // 未到期
	if err := cfg.Save(clientDir); err != nil {
		t.Fatal(err)
	}
	profile := config.NewProfile()
	profile.Set("style", "ink", 0.9)
	if err := profile.Save(clientDir); err != nil {
		t.Fatal(err)
	}

	var wpPath string
	env := tick.Env{
		Dir:        clientDir,
		Now:        func() time.Time { return now },
		Screen:     func() (int, int) { return 1920, 1080 },
		Quiet:      func() bool { return false },
		SetWP:      func(p string) error { wpPath = p; return nil },
		ExePath:    filepath.Join(clientDir, "bin", "wallpaper.exe"), // 更新检查指向不存在文件, 无更新时不会用到
		SelfUpdate: true,                                             // 顺带走一遍 /client/latest
	}

	// 第一轮: 现取(LLM)出图
	if err := tick.RunOnce(context.Background(), env); err != nil {
		t.Fatalf("round1: %v", err)
	}
	if wpPath == "" {
		t.Fatal("round1: wallpaper not applied")
	}
	if _, err := os.Stat(wpPath); err != nil {
		t.Fatalf("round1: wallpaper file missing: %v", err)
	}

	// 云端侧记录验证
	prompts, err := ts.st.AdminRecentPrompts(5)
	if err != nil || len(prompts) == 0 {
		t.Fatalf("no prompt records on cloud: %v", err)
	}
	if prompts[0].Source != "cloud" || !prompts[0].Success {
		t.Fatalf("round1 record unexpected: %+v", prompts[0])
	}
	if prompts[0].UserID != userID {
		t.Fatalf("record user mismatch: %s", prompts[0].UserID)
	}

	// 预生成已下单
	if n, _ := ts.st.CountPregens(userID); n == 0 {
		t.Fatal("pregen not submitted")
	}
	// 等待预生成就绪(idle 队列, 测试中延迟 1ms; worker 每 2s 消化一单)
	// 池缓存上限=1(2026-11-17 负责人: 本地池/云池各自只存一张), 故只需 1 张就绪
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if n, _ := ts.st.CountReadyPregens(userID); n >= 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n, _ := ts.st.CountReadyPregens(userID); n < 1 {
		t.Fatalf("pregen not ready, ready=%d", n)
	}

	// 第二轮: 池优先命中(2026-11-17 新语义: 自动换图优先现成图, 云池直拉秒换)
	// 直拉前记下本地在途单 ID, 换完必须已对账移除(否则补池永远卡"等这单")
	pulledID := ""
	if ps := pool.LoadPendings(clientDir); len(ps) > 0 {
		pulledID = ps[0].JobID
	}
	now = now.Add(1 * time.Hour)
	wpPath = ""
	if err := tick.RunOnce(context.Background(), env); err != nil {
		t.Fatalf("round2: %v", err)
	}
	if wpPath == "" {
		t.Fatal("round2: wallpaper not applied")
	}
	prompts, _ = ts.st.AdminRecentPrompts(5)
	if prompts[0].Source != "pool" {
		t.Fatalf("round2 should hit pool(现成图优先), got source=%s", prompts[0].Source)
	}
	// 云池直拉不落本地文件(本地池保持空, 由补池后续填充)
	if pool.Count(clientDir) != 0 {
		t.Fatalf("round2: pool count=%d want 0 (云直拉不落本地)", pool.Count(clientDir))
	}
	for _, p := range pool.LoadPendings(clientDir) {
		if pulledID != "" && p.JobID == pulledID {
			t.Fatalf("直拉消费的在途单 %s 未从本地 pendings 移除", pulledID)
		}
	}

	// 第二轮补: 池空(云直拉不落本地、新在途未就绪) → 现场出图兜底链路仍通
	now = now.Add(3*time.Hour + 30*time.Minute)
	wpPath = ""
	if err := tick.RunOnce(context.Background(), env); err != nil {
		t.Fatalf("round2b: %v", err)
	}
	if wpPath == "" {
		t.Fatal("round2b: wallpaper not applied")
	}
	prompts, _ = ts.st.AdminRecentPrompts(5)
	if prompts[0].Source != "cloud" {
		t.Fatalf("round2b should be realtime(池空兜底), got source=%s", prompts[0].Source)
	}
	// 池上限=1: 轮末补池合法回填至多1 张(在途就绪即提回), 不得超上限
	if pool.Count(clientDir) > 1 {
		t.Fatalf("round2b: pool count=%d want <=1 (池上限)", pool.Count(clientDir))
	}

	// 第三轮: 满意度回访"换个风格"到期(注意与 env.Now 用同一时间基准)
	now = now.Add(1*time.Hour + 30*time.Minute)
	cfg2, _ := config.Load(clientDir)
	cfg2.Satisfaction.NextAskAt = now.Add(-time.Minute).Format(time.RFC3339)
	_ = cfg2.Save(clientDir)
	env.Ask = func(tick.AskRequest) tick.AskChoice { return tick.ChoiceStyle }
	wpPath = ""
	if err := tick.RunOnce(context.Background(), env); err != nil {
		t.Fatalf("round3: %v", err)
	}
	if wpPath == "" {
		t.Fatal("round3: wallpaper not applied")
	}
	// style_reject 已上报并入库
	sigs, err := ts.st.AdminRecentSignals(10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range sigs {
		if s.UserID == userID && s.Type == signals.TypeStyleReject {
			found = true
		}
	}
	if !found {
		t.Fatalf("style_reject not stored: %+v", sigs)
	}
	// 回访周期重置为 3 天
	cfg3, _ := config.Load(clientDir)
	if cfg3.Satisfaction.IntervalDays != 3 {
		t.Fatalf("interval should reset to 3, got %d", cfg3.Satisfaction.IntervalDays)
	}

	// 第四轮: 云端发布了一个 sha256 错误的"新版本" → 自更新必须失败,
	// 但绝不中断主线: 本轮壁纸仍要正常更换, 且错误版本不得暂存。
	now = now.Add(1 * time.Hour)
	relDir := filepath.Join(ts.data, "releases")
	if err := os.WriteFile(filepath.Join(relDir, "wallpaper-9.9.9.exe"), []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"version":"9.9.9","file":"wallpaper-9.9.9.exe","sha256":"` +
		strings.Repeat("00", 32) + `","size":9,"notes":"bad sha test"}`
	if err := os.WriteFile(filepath.Join(relDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	wpPath = ""
	if err := tick.RunOnce(context.Background(), env); err != nil {
		t.Fatalf("round4: %v", err)
	}
	if wpPath == "" {
		t.Fatal("round4: 自更新失败不能影响本轮换壁纸")
	}
	if _, err := os.Stat(filepath.Join(clientDir, "bin", "wallpaper.new.exe")); !os.IsNotExist(err) {
		t.Fatal("round4: sha256 校验失败的版本不得暂存")
	}

	// 漂移摘要包含"换风格"
	drift, _ := ts.st.GetDrift(userID)
	if drift == "" || !strings.Contains(drift, "换风格") {
		t.Fatalf("drift summary missing: %q", drift)
	}
}
