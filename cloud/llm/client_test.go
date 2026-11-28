package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTokenPlanStatus 官方套餐余量端点(credits-get)的解析、鉴权头与错误路径。
func TestTokenPlanStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/platform/token_plan" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tp-test" {
			http.Error(w, `{"error":{"message":"Invalid API key.","type":"invalid_request_error"}}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"token_plan","plan_code":"lite:year",` +
			`"period":{"start_at":"2026-10-03 14:36:44","end_at":"2027-10-03 23:59:59"},` +
			`"quota":{"total_credits":49200000000,"used_credits":25883405252,"remaining_credits":23316594748},` +
			`"auto_renew":false,"claw_enabled":false}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/v1", "tp-test", "mimo-v2.6-flash")
	info, err := c.TokenPlanStatus(context.Background())
	if err != nil {
		t.Fatalf("成功路径应无错: %v", err)
	}
	if info.PlanCode != "lite:year" {
		t.Fatalf("plan_code = %q", info.PlanCode)
	}
	if info.Quota.TotalCredits != 49200000000 || info.Quota.RemainingCredits != 23316594748 {
		t.Fatalf("quota 解析错误: %+v", info.Quota)
	}
	if info.Period.EndAt != "2027-10-03 23:59:59" || info.AutoRenew {
		t.Fatalf("period/auto_renew 解析错误: end=%q renew=%v", info.Period.EndAt, info.AutoRenew)
	}

	// 未配置密钥: 不发请求直接报错
	if _, err := New(srv.URL+"/v1", "", "").TokenPlanStatus(context.Background()); err == nil {
		t.Fatal("未配置密钥应报错")
	}

	// 错误 key: 401 透传为可读错误(不含密钥)
	_, err = New(srv.URL+"/v1", "tp-wrong", "").TokenPlanStatus(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("401 应透传, got %v", err)
	}
	if strings.Contains(err.Error(), "tp-wrong") {
		t.Fatal("错误信息不得回显密钥")
	}
}
