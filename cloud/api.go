package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"wallpaper/cloud/llm"
	"wallpaper/cloud/store"
)

// 本文件仅保留 API 结构、路由注册与跨 handler 复用的基础工具;
// 各领域 handler 按主题拆分至 handlers_site / handlers_user / handlers_prompt /
// handlers_render / handlers_update / scheduler / admin。

// API 云服务 HTTP 处理集合。
type API struct {
	st         *store.Store
	llm        *llm.Client
	reg        *Registry
	q          *queue
	dataDir    string
	siteDir    string
	dlDir      string
	adminToken string
	version    string
	logf       func(string, ...any)
	panelAddr  string          // P3: 面板进程地址(cloud 侧管理路由反代目标; 空=直连, 测试/单进程开发用)
	jobNotify  *jobBroadcaster // SSE 任务门铃广播(每连接独立订阅, 多出图机各收各的; nil=安全空操作)

	genHour, genDay int
	llmHour, llmDay int
	androidGenDay   int          // 安卓端独立出图日配额(与 PC 同账号但分开计数)

	agentMu        sync.Mutex         // 以下三表按 agentID(机器名) 分台, 互不覆盖
	agentSeen      map[string]int64   // agentID → 最近一次请求( Unix 秒; 无=从未连接), 供 health/看板
	agentVer       map[string]string  // agentID → 代理自报版本(claim 携带)
	agentPersisted map[string]int64   // agentID → 心跳上次落库时刻( Unix 秒, 节流 ≥30s 写 agent_state )
}

// jobBroadcaster SSE 任务门铃广播: 每条连接订阅独立 chan(容量1), 入队时逐个非阻塞投递——
// 多出图机并发在线时各自即时唤醒, 不再竞争单 channel(单 channel 只有先到的连接能收到)。
type jobBroadcaster struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

func newJobBroadcaster() *jobBroadcaster {
	return &jobBroadcaster{subs: make(map[chan struct{}]struct{})}
}

// subscribe 订阅任务唤醒(调用方负责在流结束时 unsubscribe)。
func (b *jobBroadcaster) subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *jobBroadcaster) unsubscribe(ch chan struct{}) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
}

// notify 向全部订阅者非阻塞投递(容量1, 信号合并)。
func (b *jobBroadcaster) notify() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// agentVersion 代理自报版本(多台去重按字典序拼接; 空=未上报)。
func (a *API) agentVersion() string {
	a.agentMu.Lock()
	defer a.agentMu.Unlock()
	if len(a.agentVer) == 0 {
		return ""
	}
	uniq := make([]string, 0, len(a.agentVer))
	seen := map[string]bool{}
	for _, v := range a.agentVer {
		if v != "" && !seen[v] {
			seen[v] = true
			uniq = append(uniq, v)
		}
	}
	sort.Strings(uniq)
	return strings.Join(uniq, ",")
}

// agentIDOf 请求头 X-Agent-Id(aw-agent 上报机器名); 缺失归一 unknown(出图机 v1.2.0+ 必带)。
func agentIDOf(r *http.Request) string {
	if id := strings.TrimSpace(r.Header.Get("X-Agent-Id")); id != "" {
		return id
	}
	return "unknown"
}

// touchAgentMem 刷新内存心跳(服务进程口径; 面板进程看板回读 DB)。
func (a *API) touchAgentMem(id string, now int64) {
	a.agentMu.Lock()
	a.agentSeen[id] = now
	a.agentMu.Unlock()
}

// agentSeenAny 是否任一出图机在线(health render_ok: 多机任一在10分钟内即可出图)。
func (a *API) agentSeenAny(within time.Duration) bool {
	a.agentMu.Lock()
	defer a.agentMu.Unlock()
	for _, ts := range a.agentSeen {
		if ts > 0 && time.Since(time.Unix(ts, 0)) < within {
			return true
		}
	}
	return false
}

// Routes 注册全部路由(Go 1.22 方法路由)。
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/users/register", a.handleRegister)
	mux.HandleFunc("GET /api/v1/health", a.handleHealth)
	mux.HandleFunc("POST /api/v1/prompts/next", a.handleNext)
	mux.HandleFunc("GET /api/v1/prompts/next", a.handleNext)
	mux.HandleFunc("POST /api/v1/prompts", a.handlePromptReport)
	mux.HandleFunc("POST /api/v1/signals", a.handleSignals)
	mux.HandleFunc("POST /api/v1/generate", a.handleGenerate)
	mux.HandleFunc("GET /api/v1/generate/{id}", a.handleJob)
	mux.HandleFunc("GET /api/v1/generate/{id}/image", a.handleJobImage)
	mux.HandleFunc("POST /api/v1/images/delete", a.handleImageDelete)
	mux.HandleFunc("GET /api/v1/history", a.handleHistory)
	mux.HandleFunc("POST /api/v1/history/fav", a.handleHistoryFav)
	mux.HandleFunc("GET /api/v1/history/{id}/image", a.handleHistoryImage)
	mux.HandleFunc("POST /api/v1/pregen", a.handlePregenSubmit)
	mux.HandleFunc("GET /api/v1/pregen", a.handlePregenFetch)
	mux.HandleFunc("GET /api/v1/pregen/image", a.handlePregenImage)
	mux.HandleFunc("GET /api/v1/policy", a.handlePolicy)
	mux.HandleFunc("GET /api/v1/client/latest", a.handleClientLatest)
	mux.HandleFunc("POST /api/v1/devices/link", a.handleLink)
	mux.HandleFunc("GET /api/v1/devices", a.handleDevices)
	mux.HandleFunc("DELETE /api/v1/devices/{device}", a.handleDeviceDelete)
	mux.HandleFunc("POST /api/v1/devices/refresh", a.handleDeviceRefresh)
	mux.HandleFunc("GET /api/v1/profile/drift", a.handleDrift)
	mux.HandleFunc("GET /api/v1/profile", a.handleProfile)
	mux.HandleFunc("POST /api/v1/profile", a.handleProfileSave)
	mux.HandleFunc("GET /api/v1/android/latest", a.handleAndroidLatest)
	mux.HandleFunc("GET /d/{code}", a.handleLinkPage)
	// 管理面板(P3 分离): 反代到面板进程; panelAddr 空=直连(测试/单进程)
	a.registerAdmin(mux, a.adminViaPanel())
	// 客户端自更新分发
	mux.Handle("GET /releases/", http.StripPrefix("/releases/",
		http.FileServer(http.Dir(filepath.Join(a.dataDir, "releases")))))
	// 官网(推广与客户端下载)
	mux.HandleFunc("GET /", a.handleSite)
	mux.HandleFunc("GET /download/AIWallpaper.exe", a.handleDownload)
	mux.HandleFunc("GET /go/dl", a.handleGoDL)
	mux.HandleFunc("GET /go/apk", a.handleGoAPK)
	mux.HandleFunc("GET /go/agent", a.handleGoAgent)
	mux.HandleFunc("GET /go/pick/{id}", a.handleGoPick)     // 大神审美: 302 现签下原图
	mux.HandleFunc("GET /api/v1/picks", a.handlePicksList)  // 大神审美: 官网栏目公开列表
	mux.HandleFunc("POST /api/v1/agent/claim", a.handleAgentClaim)
	mux.HandleFunc("GET /api/v1/agent/stream", a.handleAgentStream)
	mux.HandleFunc("GET /api/v1/agent/latest", a.handleAgentLatest)
	mux.HandleFunc("GET /api/v1/agent/templates", a.handleAgentTemplates) // 出图机同步工作流模板
	mux.HandleFunc("POST /api/v1/agent/rendered", a.handleAgentRendered)
	return mux
}

// ---------- 基础工具 ----------

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	body, _ := json.Marshal(data)
	_, _ = w.Write([]byte(`{"success":true,"data":` + string(body) + `}`))
}

func writeFail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	b, _ := json.Marshal(msg)
	_, _ = w.Write([]byte(`{"success":false,"error":` + string(b) + `}`))
}

func quotaFail(w http.ResponseWriter) { writeFail(w, http.StatusTooManyRequests, "quota_exceeded") }

// authUser 校验 Bearer 令牌。
func (a *API) authUser(r *http.Request) *store.User {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return nil
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	if token == "" {
		return nil
	}
	u, err := a.st.UserByToken(token)
	if err != nil || u == nil || u.Disabled {
		return nil
	}
	return u
}

// requireUser 未认证时直接回 401; 同时刷新活跃时间(供空闲预生成调度器判定 24h 活跃)。
func (a *API) requireUser(w http.ResponseWriter, r *http.Request) (*store.User, bool) {
	u := a.authUser(r)
	if u == nil {
		writeFail(w, http.StatusUnauthorized, "未授权的令牌")
		return nil, false
	}
	_ = a.st.TouchUser(u.UserID)
	// 方案B: 请求头随行刷新设备版本(条件更新同版本零写入; 头缺失=旧客户端/出图机, 跳过)。
	// 覆盖所有鉴权端点——出图/补池/历史等任意请求都会把看板版本带到最新。
	if dev := r.Header.Get("X-Device"); dev != "" {
		if ver := r.Header.Get("X-App-Version"); ver != "" {
			_ = a.st.UpdateDeviceAppVer(dev, u.UserID, ver)
		}
	}
	return u, true
}

func (a *API) checkQuota(u *store.User, kind string) bool {
	if u.VIP {
		return true // VIP 不限配额(用量照常 bump, 统计不断)
	}
	return a.checkQuotaScope(u.UserID, kind)
}

// checkQuotaScope 按作用域查配额(scope=用户ID 或 uid@android)。
func (a *API) checkQuotaScope(scope, kind string) bool {
	llmH, genH, err := a.st.UsageHour(scope)
	if err != nil {
		return true
	}
	llmD, genD, err := a.st.UsageToday(scope)
	if err != nil {
		return true
	}
	if kind == "llm" {
		return llmH < a.llmHour && llmD < a.llmDay
	}
	return genH < a.genHour && genD < a.genDay
}

// genScope 安卓设备的出图计数独立作用域(uid+@android), PC/未知设备保持同账号共享。
// 移动端与 PC 配额互不影响(移动端默认 12 张/天, 见 AW_QUOTA_ANDROID_DAY)。
func (a *API) genScope(u *store.User, deviceID string) string {
	if deviceID == "" {
		return u.UserID
	}
	if ok, err := a.st.DeviceIsAndroid(deviceID, u.UserID); err == nil && ok {
		return u.UserID + "@android"
	}
	return u.UserID
}

// checkGenQuota 按设备作用域检查出图配额(小时上限共用 genHour, 日上限安卓用 androidGenDay)。
func (a *API) checkGenQuota(u *store.User, deviceID string) bool {
	if u.VIP {
		return true // VIP 不限出图配额(用量照常计数)
	}
	scope := a.genScope(u, deviceID)
	_, genH, err := a.st.UsageHour(scope)
	if err != nil {
		return true
	}
	_, genD, err := a.st.UsageToday(scope)
	if err != nil {
		return true
	}
	day := a.genDay
	if scope != u.UserID {
		day = a.androidGenDay
	}
	return genH < a.genHour && genD < day
}

// bumpGen 按设备作用域记一次出图用量。
func (a *API) bumpGen(u *store.User, deviceID string) {
	_ = a.st.BumpUsage(a.genScope(u, deviceID), "gen")
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// serveFile 以只读方式回传成品文件(.png/.jpg 自动置图片 MIME)。
func serveFile(w http.ResponseWriter, path string) {
	f, err := os.Open(path)
	if err != nil {
		writeFail(w, http.StatusNotFound, "文件不存在")
		return
	}
	defer f.Close()
	switch {
	case strings.HasSuffix(path, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(path, ".jpg"), strings.HasSuffix(path, ".jpeg"):
		w.Header().Set("Content-Type", "image/jpeg")
	}
	_, _ = io.Copy(w, f)
}
