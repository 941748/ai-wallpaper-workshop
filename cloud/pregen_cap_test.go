package main

import (
	"net/http"
	"testing"
)

// TestPregenSubmitCap 云池缓存上限(负责人 2026-11-17: 每用户 ready+在途 ≤1):
// 首单成功(在途=1) → 二单被拒 409——客户端此时应先提货现成图而不是再下单。
func TestPregenSubmitCap(t *testing.T) {
	ts := newTestServer(t, "", false)
	_, tok := ts.register(t)
	body := map[string]any{
		"profile_version": 1,
		"profile":         map[string]float64{"style": 0.8},
		"screen_w":        1920,
		"screen_h":        1080,
	}
	r1, raw1 := ts.do(t, "POST", "/api/v1/pregen", tok, body)
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("首单应200: %d %s", r1.StatusCode, raw1)
	}
	r2, raw2 := ts.do(t, "POST", "/api/v1/pregen", tok, body)
	if r2.StatusCode != http.StatusConflict {
		t.Fatalf("在途=1 时二单应409: %d %s", r2.StatusCode, raw2)
	}
}
