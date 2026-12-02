package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// doPromptsReq 经测试服务器发请求(token 走 query)。
func doPromptsReq(t *testing.T, ts *testServer, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ts.srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

// TestAdminPromptsEndpoints 编辑器端点: GET 视图 / POST 校验+保存 / 鉴权。
func TestAdminPromptsEndpoints(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"

	// 未带 token → 404
	if code, _ := doPromptsReq(t, ts, "GET", "/api/v1/admin/prompts", nil); code != http.StatusNotFound {
		t.Fatalf("无token应404: %d", code)
	}

	// GET 视图
	code, raw := doPromptsReq(t, ts, "GET", "/api/v1/admin/prompts?token=adm-test", nil)
	if code != http.StatusOK {
		t.Fatalf("GET应200: %d %s", code, raw)
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			SystemPrompt string `json:"system_prompt"`
			SystemSource string `json:"system_source"`
			Entries      []struct {
				Dim, ID, Status string
				Removed         bool
			} `json:"entries"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if !env.Success || env.Data.SystemSource != "builtin" {
		t.Fatalf("初始应内置: %s", raw)
	}
	if len(env.Data.Entries) == 0 {
		t.Fatal("entries 不应为空")
	}

	// POST 非法: 新增词条缺 dim
	bad := promptsConf{Values: map[string]promptValueOverride{
		"newsubj1": {Name: "新", Prompt: "p"},
	}}
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", bad)
	if code != http.StatusBadRequest {
		t.Fatalf("缺dim应400: %d %s", code, raw)
	}

	// POST 非法: removed 含非内置
	bad2 := promptsConf{Removed: []string{"no-such-id"}}
	code, _ = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", bad2)
	if code != http.StatusBadRequest {
		t.Fatalf("removed非内置应400: %d", code)
	}

	// POST 合法: 覆盖 cat prompt + 新增词条
	menu := "scene: test"
	good := promptsConf{
		SystemPrompt: "外置系统词测试",
		Values: map[string]promptValueOverride{
			"cat":      {Prompt: "cat prompt v2"},
			"newsubj1": {Dim: "subject", Name: "新题材", Prompt: "new entry prompt", Menu: &menu},
		},
		Removed: []string{"dog"},
	}
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", good)
	if code != http.StatusOK {
		t.Fatalf("合法保存应200: %d %s", code, raw)
	}

	// 文件确实写盘 + 内容正确
	rawFile, err := os.ReadFile(filepath.Join(ts.data, "prompts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk promptsConf
	if err := json.Unmarshal(rawFile, &onDisk); err != nil {
		t.Fatalf("落盘 JSON 非法: %v", err)
	}
	if onDisk.SystemPrompt != "外置系统词测试" || onDisk.Values["newsubj1"].Dim != "subject" {
		t.Fatalf("落盘内容不符: %+v", onDisk)
	}

	// 保存后 GET 反映新状态
	_, raw = doPromptsReq(t, ts, "GET", "/api/v1/admin/prompts?token=adm-test", nil)
	var env2 struct {
		Data struct {
			SystemSource string `json:"system_source"`
			Status       string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env2); err != nil {
		t.Fatal(err)
	}
	if env2.Data.SystemSource != "file" {
		t.Fatalf("保存后应外置: %s", raw)
	}

	// 保存触发了备份: 首次保存时原文件不存在(无旧可备), 第二次保存才产生备份
	good.SystemPrompt = "外置系统词测试v2"
	code, _ = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", good)
	if code != http.StatusOK {
		t.Fatalf("二次保存应200: %d", code)
	}
	backups, err := os.ReadDir(filepath.Join(ts.data, "prompts-backups"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("二次保存后应有备份: %v", err)
	}
}
