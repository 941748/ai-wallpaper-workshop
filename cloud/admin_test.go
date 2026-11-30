package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wallpaper/cloud/store"
)

// TestAdminPanelProxy P3 面板/调度分离: cloud 侧管理路由反代面板进程(200);
// 面板下线→503, 且服务面路由不受累(面板重启=全站重启问题的验收测试)。
func TestAdminPanelProxy(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"

	// 面板进程: 独立 mux 只挂管理路由
	panel := httptest.NewServer(ts.api.PanelRoutes())

	// cloud 侧: 新建 API 指向面板(不拷贝原 struct, 避免 atomic 字段触发 vet copylocks)
	capi := &API{st: ts.api.st, dataDir: ts.api.dataDir, adminToken: "adm-test",
		version: "test", logf: func(string, ...any) {},
		genHour: 12, genDay: 60, llmHour: 16, llmDay: 90, androidGenDay: 12}
	capi.panelAddr = strings.TrimPrefix(panel.URL, "http://")
	srv := httptest.NewServer(capi.Routes())
	defer srv.Close()

	r, err := http.Get(srv.URL + "/admin?token=adm-test")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("经反代的 admin 应200: %d", r.StatusCode)
	}

	panel.Close() // 面板进程下线
	r2, err := http.Get(srv.URL + "/admin?token=adm-test")
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("面板下线应503: %d", r2.StatusCode)
	}

	// 服务面不受面板下线牵连
	r3, err := http.Get(srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("面板下线时服务面 health 应200: %d", r3.StatusCode)
	}
}

// TestAdminOssStatKPI 系统页 OSS 存储 KPI: 未配置显示"—", 配置后走 GetBucketStat。
func TestAdminOssStatKPI(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"

	// 未配置 OSS → 卡片显示"—", 面板不因统计失败而500
	t.Setenv("AW_OSS_AK_ID", "")
	r, raw := ts.do(t, "GET", "/admin?token=adm-test", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("admin 应200: %d", r.StatusCode)
	}
	if !strings.Contains(string(raw), "OSS 存储") {
		t.Fatal("系统页应有 OSS 存储卡片")
	}
	if !strings.Contains(string(raw), ">—<") {
		t.Fatal("未配置时应显示—")
	}

	// humanBytes 格式
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{2048, "2.0 KB"},
		{5 * 1 << 20, "5.0 MB"},
		{int64(3) << 30, "3.00 GB"},
	}
	for _, c := range cases {
		if got := humanBytes(c.n); got != c.want {
			t.Fatalf("humanBytes(%d): got %s want %s", c.n, got, c.want)
		}
	}
}

// TestAdminLLMStatusKPI 系统页大模型卡片(2026-11-28): 无密钥显示"未配置"且不发网络请求;
// TokenPlanStatus 的解析/鉴权/错误路径见 cloud/llm/client_test.go(httptest)。
func TestAdminLLMStatusKPI(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"
	ts.api.llm = nil // 强制未配置路径(Enabled 对 nil 安全), 避免环境带 key 时测试打真实网络

	r, raw := ts.do(t, "GET", "/admin?token=adm-test", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("admin 应200: %d", r.StatusCode)
	}
	if !strings.Contains(string(raw), "大模型连接") {
		t.Fatal("系统页应有大模型连接卡片")
	}
	if !strings.Contains(string(raw), "套餐余额(Credits)") {
		t.Fatal("系统页应有套餐余额卡片")
	}
	if !strings.Contains(string(raw), ">未配置<") {
		t.Fatal("无密钥时应显示未配置")
	}
}

// TestAdminUserDetail 五主题·用户详情抽屉: 身份/设备(带last_seen)/配额/画像Top 组装正确;
// 无 token 404, 不存在的用户 404。
func TestAdminUserDetail(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"
	uid, _ := ts.register(t)
	if err := ts.st.UpsertDeviceAttrs(store.DeviceAttr{
		Device: "pc-d1", UserID: uid, Type: "pc", Model: "TestPC",
		AppVer: "1.2.13", ScreenW: 2560, ScreenH: 1440,
	}); err != nil {
		t.Fatal(err)
	}

	// 无 token → 404
	r, _ := ts.do(t, "GET", "/api/v1/admin/users/"+uid+"/detail", "", nil)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("无token应404, got %d", r.StatusCode)
	}
	// 带 token → 200 且字段齐
	r, raw := ts.do(t, "GET", "/api/v1/admin/users/"+uid+"/detail?token=adm-test", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("detail 应200: %d %s", r.StatusCode, raw)
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			User struct {
				ID      string `json:"id"`
				Prompts int64  `json:"prompts"`
			} `json:"user"`
			Quota struct {
				GenHour int `json:"gen_hour"`
			} `json:"quota"`
			Devices []struct {
				Device string `json:"device"`
				Ver    string `json:"ver"`
			} `json:"devices"`
			Images []map[string]any `json:"images"`
			Jobs   []map[string]any `json:"jobs"`
			Events []map[string]any `json:"events"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if !env.Success || env.Data.User.ID != uid {
		t.Fatalf("身份字段: %+v", env.Data)
	}
	if env.Data.Quota.GenHour <= 0 {
		t.Fatalf("配额上限应>0: %+v", env.Data.Quota)
	}
	var found *struct {
		Device string `json:"device"`
		Ver    string `json:"ver"`
	}
	for i := range env.Data.Devices {
		if env.Data.Devices[i].Device == "pc-d1" {
			found = &env.Data.Devices[i]
		}
	}
	if found == nil || found.Ver != "1.2.13" {
		t.Fatalf("设备行应含 pc-d1/1.2.13: %+v", env.Data.Devices)
	}
	if env.Data.Images == nil || env.Data.Jobs == nil || env.Data.Events == nil {
		t.Fatalf("数组字段不应为 nil: images=%v jobs=%v events=%v",
			env.Data.Images, env.Data.Jobs, env.Data.Events)
	}
	// 不存在的用户 → 404
	r2, _ := ts.do(t, "GET", "/api/v1/admin/users/u_ghost/detail?token=adm-test", "", nil)
	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("幽灵用户应404, got %d", r2.StatusCode)
	}
}

// TestAdminStatus 局部自动刷新端点(2026-11-30): 轻量活状态——4灯+外部资源卡+今日KPI环比;
// 无 token 404; 返回 lights/sched_card/llm/oss/今日KPI 字段齐全。
func TestAdminStatus(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"
	ts.api.llm = nil // 未配置路径, 不打真实网络

	// 无 token → 404
	r, _ := ts.do(t, "GET", "/api/v1/admin/status", "", nil)
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("无token应404, got %d", r.StatusCode)
	}
	// 带 token → 200 且字段齐
	r, raw := ts.do(t, "GET", "/api/v1/admin/status?token=adm-test", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("status 应200: %d %s", r.StatusCode, raw)
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Lights []struct {
				Name, State, Text string
			} `json:"lights"`
			SchedCard string `json:"sched_card"`
			AgentCard string `json:"agent_card"`
			LLMConn   string `json:"llm_conn"`
			LLMBal    string `json:"llm_bal"`
			Oss       string `json:"oss"`
			OssLink   string `json:"oss_link"`
			TodayGen  int64  `json:"today_gen"`
			Rate      string `json:"rate"`
			GenDiff   string `json:"gen_diff"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("JSON 解析失败: %v (%s)", err, raw)
	}
	if !env.Success {
		t.Fatal("success 应 true")
	}
	if len(env.Data.Lights) != 4 {
		t.Fatalf("应 4 个状态灯, got %d", len(env.Data.Lights))
	}
	for _, l := range env.Data.Lights {
		if l.Name == "" || l.State == "" || l.Text == "" {
			t.Fatalf("灯字段不全: %+v", l)
		}
	}
	if env.Data.SchedCard == "" || env.Data.AgentCard == "" {
		t.Fatalf("sched/agent 卡文本缺失")
	}
	if env.Data.LLMConn != "未配置" {
		t.Fatalf("未配 key 应显示未配置, got %q", env.Data.LLMConn)
	}
	if env.Data.OssLink == "" || env.Data.Rate == "" {
		t.Fatalf("oss/rate 缺失: %+v", env.Data)
	}
}
