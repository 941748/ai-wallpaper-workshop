package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
