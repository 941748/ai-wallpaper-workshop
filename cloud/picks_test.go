package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"wallpaper/cloud/store"
)

// pickFixture 造一张 done+归档的图(带 OSS key), 供推荐链路测试。
func pickFixture(t *testing.T, ts *testServer, uid, jobID, pos string) {
	t.Helper()
	pickFixtureWF(t, ts, uid, jobID, pos, "std")
}

// pickFixtureWF 同 pickFixture, 可指定出图工作流 ID。
func pickFixtureWF(t *testing.T, ts *testServer, uid, jobID, pos, wf string) {
	t.Helper()
	if err := ts.st.CreateJob(store.Job{
		JobID: jobID, UserID: uid, Kind: "gen", Priority: "normal",
		Positive: pos, Width: 1344, Height: 768, WorkflowID: wf,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ts.st.SetJobOssKey(jobID, store.OssKeyFor(uid, jobID, 1344, 768)); err != nil {
		t.Fatal(err)
	}
	if err := ts.st.SetJobStatus(jobID, "done", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := ts.st.ArchiveJob(jobID); err != nil {
		t.Fatal(err)
	}
}

// TestPicksPublicFlow 官网栏目全链路: 未勾选不下发 → 勾选后列表带签名缩略图与下载路由 →
// /go/pick 仅限推荐图 302 现签直下(未推荐 404)。
func TestPicksPublicFlow(t *testing.T) {
	ts := newTestServer(t, "", false)
	setOSSEnv(t)
	uid, _ := ts.register(t)
	pickFixture(t, ts, uid, "pk-1", "晨湖云涌")
	pickFixture(t, ts, uid, "pk-2", "雪峰日落")

	get := func(path string) (int, map[string]any, []byte) {
		t.Helper()
		_, raw := ts.do(t, "GET", path, "", nil)
		var env struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(raw, &env)
		return 0, env.Data, raw
	}

	// 未勾选: 列表空
	_, data, _ := get("/api/v1/picks")
	if items, _ := data["items"].([]any); len(items) != 0 {
		t.Fatalf("未勾选不应下发: %v", data)
	}

	// 管理员勾选 pk-1(token 走 query, body 走第 5 参)
	ts.api.adminToken = "adm-pk"
	_, raw := ts.do(t, "POST", "/api/v1/admin/picks/toggle?token=adm-pk", "",
		map[string]any{"job_id": "pk-1", "on": true})
	if !strings.Contains(string(raw), `"picked":true`) {
		t.Fatalf("勾选失败: %s", raw)
	}

	// 公开列表: 1 张, 带签名缩略图与官网下载路由(无 OSS 凭据字段)
	_, data, _ = get("/api/v1/picks")
	items, _ := data["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("勾选后应 1 张: %v", data)
	}
	it := items[0].(map[string]any)
	if thumb, _ := it["thumb"].(string); !strings.Contains(thumb, "bkt.oss-cn-hangzhou.aliyuncs.com") ||
		!strings.Contains(thumb, "Signature=") {
		t.Fatalf("缩略图应为签名 URL: %v", it)
	}
	if dl, _ := it["dl"].(string); dl != "/go/pick/pk-1" {
		t.Fatalf("下载路由: %v", it)
	}
	if _, has := it["oss_key"]; has {
		t.Fatal("不应下发原始 oss_key")
	}

	// /go/pick 推荐图 → 302 到 OSS(短时效现签); 不跟随重定向(假签名到真 OSS 必 403)
	noRedir := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("GET", ts.srv.URL+"/go/pick/pk-1", nil)
	resp, err := noRedir.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("推荐图应 302: %d", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if !strings.Contains(loc, "bkt.oss-cn-hangzhou.aliyuncs.com") || !strings.Contains(loc, "Signature=") {
		t.Fatalf("Location 应为 OSS 签名 URL: %s", loc)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("302 应 no-store: %q", cc)
	}

	// 未推荐图 → 404(不能遍历任意归档)
	req2, _ := http.NewRequest("GET", ts.srv.URL+"/go/pick/pk-2", nil)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("未推荐图应 404: %d", resp2.StatusCode)
	}
	// 不存在 → 404
	req3, _ := http.NewRequest("GET", ts.srv.URL+"/go/pick/nope", nil)
	resp3, _ := http.DefaultClient.Do(req3)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusNotFound {
		t.Fatalf("不存在应 404: %d", resp3.StatusCode)
	}
}

// TestAdminPicksAuthAndList 面板端点: 无 token 404; 分页列表带 thumb/orig/picked; 搜索与筛选。
func TestAdminPicksAuthAndList(t *testing.T) {
	ts := newTestServer(t, "", false)
	setOSSEnv(t)
	uid, _ := ts.register(t)
	pickFixture(t, ts, uid, "pa-1", "暖窗猫咪")
	pickFixture(t, ts, uid, "pa-2", "公路花野")
	ts.api.adminToken = "adm-pk"

	// 无 token → 404(http.NotFound 直出, 非信封)
	req, _ := http.NewRequest("GET", ts.srv.URL+"/api/v1/admin/picks", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("无 token 应 404: %d", resp.StatusCode)
	}

	// 有 token: 全部 2 张, 带 thumb/orig
	_, raw := ts.do(t, "GET", "/api/v1/admin/picks?token=adm-pk&page=1&size=48", "", nil)
	var env struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.Data.Total != 2 || len(env.Data.Items) != 2 {
		t.Fatalf("列表: total=%d n=%d err=%v raw=%s", env.Data.Total, len(env.Data.Items), err, raw)
	}
	for _, it := range env.Data.Items {
		if thumb, _ := it["thumb"].(string); !strings.Contains(thumb, "Signature=") {
			t.Fatalf("thumb 应签名: %v", it)
		}
		if orig, _ := it["orig"].(string); !strings.Contains(orig, "Signature=") {
			t.Fatalf("orig 应签名(灯箱看原图): %v", it)
		}
	}

	// 勾选 pa-1 → only=1 只剩它; q 搜索
	_, raw = ts.do(t, "POST", "/api/v1/admin/picks/toggle?token=adm-pk", "",
		map[string]any{"job_id": "pa-1", "on": true})
	if !strings.Contains(string(raw), `"picked":true`) {
		t.Fatalf("toggle: %s", raw)
	}
	_, raw = ts.do(t, "GET", "/api/v1/admin/picks?token=adm-pk&only=1", "", nil)
	_ = json.Unmarshal(raw, &env)
	if env.Data.Total != 1 {
		t.Fatalf("仅推荐应 1: %d", env.Data.Total)
	}
	_, raw = ts.do(t, "GET", "/api/v1/admin/picks?token=adm-pk&q="+urlQuery("公路"), "", nil)
	_ = json.Unmarshal(raw, &env)
	if env.Data.Total != 1 || env.Data.Items[0]["id"] != "pa-2" {
		t.Fatalf("搜索: %d %v", env.Data.Total, env.Data.Items)
	}

	// 不存在的 id toggle → 404 信封
	_, raw = ts.do(t, "POST", "/api/v1/admin/picks/toggle?token=adm-pk", "",
		map[string]any{"job_id": "nope", "on": true})
	if !strings.Contains(string(raw), "归档不存在") {
		t.Fatalf("不存在应报错: %s", raw)
	}
}

// TestAdminPicksWorkflowName 面板列表带出图模型名(灯箱展示): 注册表命中出展示名,
// 未登记 ID 回退原值; 提示词全文下发(不截断)。
func TestAdminPicksWorkflowName(t *testing.T) {
	ts := newTestServer(t, "", false)
	setOSSEnv(t)
	uid, _ := ts.register(t)
	long := strings.Repeat("暮色山峦层叠", 40)
	pickFixtureWF(t, ts, uid, "wf-q", "雪山湖水", "wf-qwen")
	pickFixtureWF(t, ts, uid, "wf-long", long, "wf-base")
	pickFixtureWF(t, ts, uid, "wf-std", "古城雨巷", "std")
	ts.api.adminToken = "adm-wf"

	_, raw := ts.do(t, "GET", "/api/v1/admin/picks?token=adm-wf&page=1&size=48", "", nil)
	var env struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Data.Items) != 3 {
		t.Fatalf("列表: n=%d err=%v raw=%s", len(env.Data.Items), err, raw)
	}
	byID := map[string]map[string]any{}
	for _, it := range env.Data.Items {
		id, _ := it["id"].(string)
		byID[id] = it
	}
	if byID["wf-q"]["wf"] != "wf-qwen" || byID["wf-q"]["wf_name"] != "Qwen-Image 2.1" {
		t.Fatalf("注册表命中应出展示名: %v", byID["wf-q"])
	}
	if byID["wf-std"]["wf_name"] != "std" {
		t.Fatalf("未登记 ID 应回退原值: %v", byID["wf-std"])
	}
	if got, _ := byID["wf-long"]["pos"].(string); got != long {
		t.Fatalf("提示词应全文下发(不截断): len=%d want=%d", len(got), len(long))
	}
}

func urlQuery(s string) string { return strings.ReplaceAll(s, " ", "%20") }

// TestPickDLRateLimit 限流端到端: 同 IP 窗口内下满 3 张 → 第 4 次跳 /?dl_limit=1;
// 其他 IP 不受牵连(按 X-Real-IP 分别计数)。
func TestPickDLRateLimit(t *testing.T) {
	ts := newTestServer(t, "", false)
	setOSSEnv(t)
	uid, _ := ts.register(t)
	pickFixture(t, ts, uid, "rl-1", "限流测试图")
	ts.api.adminToken = "adm-pk"
	ts.do(t, "POST", "/api/v1/admin/picks/toggle?token=adm-pk", "",
		map[string]any{"job_id": "rl-1", "on": true})

	noRedir := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	get := func(ip string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.srv.URL+"/go/pick/rl-1", nil)
		req.Header.Set("X-Real-IP", ip)
		resp, err := noRedir.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}
	// IP A 连下 3 张: 均正常 302 OSS
	for i := 0; i < 3; i++ {
		code, loc := get("10.1.1.1")
		if code != http.StatusFound || !strings.Contains(loc, "bkt.oss-cn-hangzhou") {
			t.Fatalf("第%d次应正常下发: %d %s", i+1, code, loc)
		}
	}
	// 第 4 次: 限流跳首页提示
	code, loc := get("10.1.1.1")
	if code != http.StatusFound || loc != "/?dl_limit=1" {
		t.Fatalf("第4次应限流跳首页: %d %q", code, loc)
	}
	// 其他 IP 不受牵连
	code, loc = get("10.2.2.2")
	if code != http.StatusFound || !strings.Contains(loc, "bkt.oss-cn-hangzhou") {
		t.Fatalf("其他IP应正常下发: %d %s", code, loc)
	}
}
