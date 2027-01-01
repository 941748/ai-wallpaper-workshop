package main

import (
	"net/http"
	"strings"
	"testing"

	"wallpaper/cloud/store"
)

// 下载接口对"done 但无成品引用"(图片被删除后的任务行)应回 404 任务不存在,
// 客户端(安卓)据此丢弃断点续传记录转新出图; 未完成的任务仍回 409 成品尚未就绪。
func TestJobImageDeletedReturnsNotFound(t *testing.T) {
	ts := newTestServer(t, "http://127.0.0.1:1", false)
	uid, token := ts.register(t)

	// 未完成 → 409
	if err := ts.st.CreateJob(store.Job{
		JobID: "aaaaaaaaaaaaaaaa", UserID: uid, Kind: "gen", Priority: "normal",
		Positive: "p", Width: 1024, Height: 768, WorkflowID: "wf-base",
	}); err != nil {
		t.Fatal(err)
	}
	resp, raw := ts.do(t, "GET", "/api/v1/generate/aaaaaaaaaaaaaaaa/image", token, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("未完成应 409, got %d %s", resp.StatusCode, raw)
	}

	// done 但 image_path/oss_key 均为空(删除图片后) → 404 任务不存在
	if err := ts.st.CreateJob(store.Job{
		JobID: "bbbbbbbbbbbbbbbb", UserID: uid, Kind: "gen", Priority: "normal",
		Positive: "p", Width: 1024, Height: 768, WorkflowID: "wf-base",
	}); err != nil {
		t.Fatal(err)
	}
	if err := ts.st.SetJobStatus("bbbbbbbbbbbbbbbb", "done", "", ""); err != nil {
		t.Fatal(err)
	}
	resp, raw = ts.do(t, "GET", "/api/v1/generate/bbbbbbbbbbbbbbbb/image", token, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("已删成品应 404, got %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(string(raw), "任务不存在") {
		t.Fatalf("404 文案应为任务不存在: %s", raw)
	}
}
