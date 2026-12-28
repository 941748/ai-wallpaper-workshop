// AI 壁纸工坊云服务: 统一代理出图与 LLM 调用(计量/配额/限流/远程禁用),
// 存储提示词历史与漂移事件, 空闲预生成队列, 客户端静默更新分发, 设备扫码配对。
// 可部署于任意服务器(见 README 部署章节); SQLite 单文件; LLM 密钥仅存服务端。
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"wallpaper/cloud/llm"
	"wallpaper/cloud/store"
	"wallpaper/internal/version"
)

// serverVersion 云服务报告的产品版本(与客户端共用单一版本源 internal/version)。
const serverVersion = version.Version
const appNameCN = "AI 壁纸工坊"

func main() {
	log.SetFlags(log.LstdFlags)
	logf := func(format string, args ...any) { log.Printf(format, args...) }

	// P3 面板/调度分离: --panel 只服务管理面板(不跑调度/不服务客户端), 与 cloud 进程故障域隔离
	panelMode := flag.Bool("panel", false, "面板模式: 仅服务管理面板(与出图调度故障域分离)")
	flag.Parse()

	dataDir := env("AW_DATA", "./clouddata")
	for _, sub := range []string{"images", "pregen", "releases"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			log.Fatalf("数据目录创建失败: %v", err)
		}
	}

	st, err := store.Open(filepath.Join(dataDir, "cloud.db"))
	if err != nil {
		log.Fatalf("数据库打开失败: %v", err)
	}
	defer st.Close()

	// 任务等待策略(配置化, 不硬编码): systemd drop-in task.conf 可调
	st.SetTaskWait(time.Duration(envInt("AW_TASK_WAIT_HOURS", 24))*time.Hour,
		time.Duration(envInt("AW_TASK_RETRY_MIN", 10))*time.Minute)

	// 探针机制已退役: 清理存量 probe 任务, 避免残留任务被 worker 排队消费(仅服务进程写)
	if !*panelMode {
		if err := st.PurgeJobsByKind("probe"); err != nil {
			logf("存量探针任务清理失败: %v", err)
		}
	}

	// 工作流模板真源: 内嵌三模型模板补缺到 data/workflows/(运行时文件优先, 管理员可改)
	if err := SeedTemplates(filepath.Join(dataDir, "workflows")); err != nil {
		logf("模板 seed 失败: %v", err)
	}
	reg := LoadRegistry(filepath.Join(dataDir, "workflows.json"))

	llmClient := llm.New(env("AW_LLM_BASE", "https://token-plan-cn.xiaomimimo.com/v1"), env("AW_LLM_KEY", ""), env("AW_LLM_MODEL", "mimo-v2.6-flash"))
	if !llmClient.Enabled() {
		logf("警告: 未配置 AW_LLM_KEY, LLM 决策将回退本地引擎")
	}

	// S3: 云端不再直连 ComfyUI(渲染由出图机代理领任务完成, 见 handlers_agent)
	q := &queue{st: st, logf: logf}

	api := &API{
		st: st, llm: llmClient, reg: reg, q: q, dataDir: dataDir,
		siteDir:       env("AW_SITE", "/opt/aiwallpaper/site"),
		dlDir:         env("AW_DL", "/opt/aiwallpaper/downloads"),
		adminToken:    env("AW_ADMIN_TOKEN", ""),
		version:       serverVersion,
		logf:          logf,
		jobNotify:     newJobBroadcaster(), // SSE 任务门铃广播(每连接独立订阅, 多出图机各收各的)
		genHour:       envInt("AW_QUOTA_GEN_HOUR", 10),
		genDay:        envInt("AW_QUOTA_GEN_DAY", 40),
		llmHour:       envInt("AW_QUOTA_LLM_HOUR", 10),
		llmDay:        envInt("AW_QUOTA_LLM_DAY", 40),
		androidGenDay: envInt("AW_QUOTA_ANDROID_DAY", 40),
		agentSeen:     make(map[string]int64),
		agentVer:      make(map[string]string),
		agentPersisted: make(map[string]int64),
	}
	// 空闲主动预生成: 协调器空闲分支周期调用, 为活跃用户保持 ready 库存
	q.idleHook = api.proactivePregen
	// S3 切换: 清掉旧协议残留的 oss_pending(明确失败, 客户端重试), 避免僵尸等待(仅服务进程)
	if !*panelMode {
		if n, err := st.ClearOssPending(); err != nil {
			logf("oss_pending 迁移清理失败: %v", err)
		} else if n > 0 {
			logf("oss_pending 迁移清理: %d 个旧协议任务标失败", n)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if !*panelMode {
		// 面板进程不跑调度: 队列 worker 与周期维护只属于服务进程
		go q.Run(ctx)
		// 周期维护: 清理旧任务与过期票据
		go func() {
			t := time.NewTicker(6 * time.Hour)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					_ = st.PurgeJobs(time.Now().AddDate(0, 0, -7))
				}
			}
		}()
	}

	var addr string
	var handler http.Handler
	modeName := "云服务"
	if *panelMode {
		addr = env("AW_PANEL_ADDR", "127.0.0.1:8708")
		handler = api.PanelRoutes()
		modeName = "管理面板"
	} else {
		addr = env("AW_ADDR", ":8707")
		api.panelAddr = env("AW_PANEL_ADDR", "127.0.0.1:8708")
		handler = api.Routes()
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		logf("%s %s已启动 %s (data=%s)", appNameCN, modeName, addr, dataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	}()

	// 优雅退出
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	cancel()
	shutdownCtx, sc := context.WithTimeout(context.Background(), 5*time.Second)
	defer sc()
	_ = srv.Shutdown(shutdownCtx)
	logf("已退出")
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}
