package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"wallpaper/internal/taxonomy"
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
			} `json:"entries"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	// 无文件 → 种子默认(全量真源)
	if !env.Success || env.Data.SystemSource != "seed" {
		t.Fatalf("初始应种子默认: %s", raw)
	}
	if len(env.Data.Entries) == 0 {
		t.Fatal("entries 不应为空")
	}

	// POST 非法: 空词典
	bad := promptsConf{}
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", bad)
	if code != http.StatusBadRequest {
		t.Fatalf("空词典应400: %d %s", code, raw)
	}

	// POST 非法: 风格包违反单值骨架(风格 2 个)
	bad2 := cloneSeedForTest()
	bad2.Packs[0].Style = []string{"ink", "realism"}
	code, _ = doPromptsReq(t, ts, "POST", "/api/v1/admin/prompts?token=adm-test", bad2)
	if code != http.StatusBadRequest {
		t.Fatalf("包骨架违规应400: %d", code)
	}

	// POST 合法: 以种子为底 —— 改 cat 方向词、新增词条、删 dog
	good := cloneSeedForTest()
	good.SystemPrompt = "外置系统词测试"
	for i := range good.Dimensions {
		d := &good.Dimensions[i]
		if d.ID == "subject" {
			kept := d.Values[:0]
			for _, v := range d.Values {
				if v.ID == "dog" {
					continue
				}
				if v.ID == "cat" {
					v.Prompt = "cat prompt v2"
				}
				kept = append(kept, v)
			}
			d.Values = append(kept, taxonomy.FileVal{
				ID: "newsubj1", Name: "新题材", Prompt: "new entry prompt", Free: true,
			})
		}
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
	if onDisk.SystemPrompt != "外置系统词测试" {
		t.Fatalf("系统词未落盘: %+v", onDisk.SystemPrompt)
	}
	foundNew := false
	for _, d := range onDisk.Dimensions {
		if d.ID != "subject" {
			continue
		}
		for _, v := range d.Values {
			if v.ID == "newsubj1" {
				foundNew = v.Name == "新题材" && v.Free
			}
			if v.ID == "dog" {
				t.Fatal("dog 应已删除")
			}
			if v.ID == "cat" && v.Prompt != "cat prompt v2" {
				t.Fatalf("cat 方向词未落盘: %s", v.Prompt)
			}
		}
	}
	if !foundNew {
		t.Fatal("新增词条未落盘")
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
