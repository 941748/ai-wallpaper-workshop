package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestRegistryDefaultSwitch 面板切换默认模型: 白名单校验 + 落盘格式 + Resolve("") 跟随。
func TestRegistryDefaultSwitch(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/workflows.json"
	r := LoadRegistry(path)
	// 内置三模型白名单
	if _, ok := r.Get("wf-qwen"); !ok {
		t.Fatal("白名单缺 wf-qwen")
	}
	if _, ok := r.Get("wf-sensenova"); !ok {
		t.Fatal("白名单缺 wf-sensenova")
	}
	// 默认 wf-base, 切到 qwen
	if got := r.Default().ID; got != "wf-base" {
		t.Fatalf("初始默认应 wf-base: %s", got)
	}
	if !r.SetDefault("wf-qwen") {
		t.Fatal("SetDefault wf-qwen 失败")
	}
	if got := r.Resolve("").ID; got != "wf-qwen" {
		t.Fatalf("Resolve(空) 应跟随面板选择: %s", got)
	}
	// 非法 ID 拒绝
	if r.SetDefault("nope") {
		t.Fatal("非法 ID 不应可设")
	}
	// 重新加载(落盘 {default,list}) → 默认保持
	r2 := LoadRegistry(path)
	if got := r2.Default().ID; got != "wf-qwen" {
		t.Fatalf("重载后默认应保持 wf-qwen: %s", got)
	}
	if len(r2.List()) != 3 {
		t.Fatalf("重载应含 3 模型: %d", len(r2.List()))
	}
	// 旧数组格式兼容
	old := dir + "/old.json"
	if err := writeFile(old, `[{"id":"wf-base","name":"Z","checkpoint":"c.safetensors","steps":8,"cfg":1}]`); err != nil {
		t.Fatal(err)
	}
	r3 := LoadRegistry(old)
	if got := r3.Default().ID; got != "wf-base" {
		t.Fatalf("旧数组格式应回落 wf-base: %s", got)
	}
}

// TestSeedTemplates 内嵌模板补缺: 三模板落到目录, 已有文件不覆盖。
func TestSeedTemplates(t *testing.T) {
	dir := t.TempDir()
	if err := SeedTemplates(dir); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"wf-base", "wf-qwen", "wf-sensenova"} {
		b := readFile(dir + "/" + id + ".json")
		if len(b) == 0 {
			t.Fatalf("缺模板 %s", id)
		}
	}
	// 已有文件不覆盖
	if err := writeFile(dir+"/wf-base.json", "KEEP"); err != nil {
		t.Fatal(err)
	}
	if err := SeedTemplates(dir); err != nil {
		t.Fatal(err)
	}
	if readFile(dir+"/wf-base.json") != "KEEP" {
		t.Fatal("SeedTemplates 不应覆盖已有文件")
	}
}

// TestTemplatesEndpoint 出图机模板下发: 三模板按原文字符串下发(含裸占位符 wf-base)。
func TestTemplatesEndpoint(t *testing.T) {
	ts := newTestServer(t, "", false)
	t.Setenv("AW_AGENT_TOKEN", "tok-tpl")
	_, raw := ts.do(t, "GET", "/api/v1/agent/templates", "tok-tpl", nil)
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Templates map[string]string `json:"templates"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || !env.Success {
		t.Fatalf("templates: %s", raw)
	}
	for _, id := range []string{"wf-base", "wf-qwen", "wf-sensenova"} {
		if env.Data.Templates[id] == "" {
			t.Fatalf("缺模板 %s", id)
		}
	}
	// wf-base 含裸占位符(原文下发, 非严格 JSON 也不破坏外层信封——已由 unmarshal 验证)
	if !strings.Contains(env.Data.Templates["wf-base"], "{{SEED}}") {
		t.Fatal("wf-base 应原文含 {{SEED}} 占位符")
	}
}

// TestAdminWorkflowSwitch 面板模型切换端点: 无 token 404; 切换后 default 生效。
func TestAdminWorkflowSwitch(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-wf"
	// 无 token
	req, _ := http.NewRequest("GET", ts.srv.URL+"/api/v1/admin/workflow", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("无 token 应 404: %d", resp.StatusCode)
	}
	// 切换
	_, raw := ts.do(t, "POST", "/api/v1/admin/workflow?token=adm-wf", "",
		map[string]any{"default": "wf-sensenova"})
	if !strings.Contains(string(raw), `"default":"wf-sensenova"`) {
		t.Fatalf("切换失败: %s", raw)
	}
	_, raw = ts.do(t, "GET", "/api/v1/admin/workflow?token=adm-wf", "", nil)
	if !strings.Contains(string(raw), `"default":"wf-sensenova"`) ||
		!strings.Contains(string(raw), "wf-qwen") {
		t.Fatalf("GET 应回默认与白名单: %s", raw)
	}
	// 非法
	_, raw = ts.do(t, "POST", "/api/v1/admin/workflow?token=adm-wf", "",
		map[string]any{"default": "bad"})
	if !strings.Contains(string(raw), "白名单") {
		t.Fatalf("非法应拒绝: %s", raw)
	}
}

// TestVIPQuotaExempt VIP 不限配额(用量照常计数由 bump 保证, 此处只测放行)。
func TestVIPQuotaExempt(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-vip"
	uid, _ := ts.register(t)

	// 打满小时配额(测试环境 genHour, 见 newTestServer)
	for i := 0; i < ts.api.genHour; i++ {
		if err := ts.st.BumpUsage(uid, "gen"); err != nil {
			t.Fatal(err)
		}
	}
	// 非 VIP: 应被拦
	u, _ := ts.st.UserByID(uid)
	if u.VIP {
		t.Fatal("新用户默认非 VIP")
	}
	if ts.api.checkGenQuota(u, "") {
		t.Fatal("配额打满后非 VIP 应被拦")
	}
	// 开 VIP → 放行
	if ok, err := ts.st.SetUserVIP(uid, true); err != nil || !ok {
		t.Fatalf("SetUserVIP: %v %v", ok, err)
	}
	u2, _ := ts.st.UserByID(uid)
	if !u2.VIP {
		t.Fatal("VIP 应读出 true")
	}
	if !ts.api.checkGenQuota(u2, "") {
		t.Fatal("VIP 应放行")
	}
	if !ts.api.checkQuota(u2, "llm") {
		t.Fatal("VIP LLM 配额应放行")
	}
	// 面板 VIP 端点
	_, raw := ts.do(t, "POST", "/api/v1/admin/users/"+uid+"/vip?token=adm-vip", "",
		map[string]any{"on": false})
	if !strings.Contains(string(raw), `"vip":false`) {
		t.Fatalf("VIP 关闭失败: %s", raw)
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
