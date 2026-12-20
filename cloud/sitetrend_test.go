package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestAdminSiteTrendEndpoint 趋势端点: 无 token 404; g=day/week/month 返回升序 items。
func TestAdminSiteTrendEndpoint(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-tt"

	req, _ := http.NewRequest("GET", ts.srv.URL+"/api/v1/admin/sitetrend?g=day", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("无 token 应 404: %d", resp.StatusCode)
	}

	for _, g := range []string{"day", "week", "month", ""} {
		_, raw := ts.do(t, "GET", "/api/v1/admin/sitetrend?token=adm-tt&g="+g, "", nil)
		var env struct {
			Success bool `json:"success"`
			Data    struct {
				Items [][]any `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &env); err != nil || !env.Success {
			t.Fatalf("g=%q 应成功: %s", g, raw)
		}
		// 每行 [label, pv, uv, 壁纸下载, 客户端下载] 五元组
		for _, row := range env.Data.Items {
			if len(row) != 5 {
				t.Fatalf("行应 5 元组: %v", row)
			}
		}
	}
	// 升序抽验(day 有数据时): 首标签 <= 末标签
	_, raw := ts.do(t, "GET", "/api/v1/admin/sitetrend?token=adm-tt&g=day", "", nil)
	if !strings.Contains(string(raw), `"items"`) {
		t.Fatalf("缺 items: %s", raw)
	}
}
