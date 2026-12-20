package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"wallpaper/cloud/store"
)

// agentPostAs 以指定出图机身份(X-Agent-Id) POST 代理端点。
func agentPostAs(t *testing.T, ts *testServer, agentID, path string, payload any) (int, []byte) {
	t.Helper()
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, ts.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+os.Getenv("AW_AGENT_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Id", agentID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, readAll(resp)
}

// openSSE 建一条带身份的 SSE 连接并读到 hello; 返回 scanner 与释放函数。
func openSSE(t *testing.T, ts *testServer, agentID string) (*bufio.Scanner, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.srv.URL+"/api/v1/agent/stream", nil)
	req.Header.Set("Authorization", "Bearer "+os.Getenv("AW_AGENT_TOKEN"))
	req.Header.Set("X-Agent-Id", agentID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	sc := bufio.NewScanner(resp.Body)
	hello := false
	for sc.Scan() {
		if strings.Contains(sc.Text(), "event: hello") {
			hello = true
			break
		}
	}
	if !hello {
		resp.Body.Close()
		cancel()
		t.Fatalf("未收到 hello: err=%v", sc.Err())
	}
	return sc, func() { resp.Body.Close(); cancel() }
}

// scanUntilTask 从当前位置读到 task 事件(整体受 openSSE 的 ctx 超时兜底)。
func scanUntilTask(t *testing.T, sc *bufio.Scanner, who string) {
	t.Helper()
	for sc.Scan() {
		if strings.Contains(sc.Text(), "event: task") {
			return
		}
	}
	t.Fatalf("%s 流结束仍未收到 task 事件: err=%v", who, sc.Err())
}

// TestMultiAgentSSEBroadcast 多出图机: 两条 SSE 连接都收到任务唤醒(广播不竞争单 channel)。
// 单 channel 时代只有先到的连接能收到, 另一台只能等 60s 兜底——广播后各收各的。
func TestMultiAgentSSEBroadcast(t *testing.T) {
	ts := newTestServer(t, "", false)
	t.Setenv("AW_AGENT_TOKEN", "tok-bcast")

	scA, doneA := openSSE(t, ts, "pc-a")
	defer doneA()
	scB, doneB := openSSE(t, ts, "pc-b")
	defer doneB()

	ts.api.notifyNewJob()
	scanUntilTask(t, scA, "pc-a")
	scanUntilTask(t, scB, "pc-b")
}

// TestAgentOwnership 多机任务归属: a 领任务记机器名; b 回报被拒(409); a 回报成功落 done。
func TestAgentOwnership(t *testing.T) {
	ts := newTestServer(t, "", false)
	uid, _ := ts.register(t)
	t.Setenv("AW_AGENT_TOKEN", "tok-own")

	if err := ts.st.CreateJob(store.Job{
		JobID: "own1", UserID: uid, Kind: "gen", Priority: "normal",
		Positive: "p", Width: 100, Height: 100, WorkflowID: "std",
	}); err != nil {
		t.Fatal(err)
	}

	// pc-a 领走 → 归属记录为 pc-a
	if code, raw := agentPostAs(t, ts, "pc-a", "/api/v1/agent/claim", map[string]any{"version": "1.2.0"}); code != 200 {
		t.Fatalf("pc-a claim: %d %s", code, raw)
	}
	if j, _ := ts.st.Job("own1"); j == nil || j.AgentID != "pc-a" {
		t.Fatalf("认领者应记 pc-a: %+v", j)
	}

	// pc-b 回报他机任务 → 409, 任务保持 running
	code, _ := agentPostAs(t, ts, "pc-b", "/api/v1/agent/rendered", map[string]any{
		"job_id": "own1", "ok": true, "oss_key": "u/" + uid + "/100x100/own1.jpg",
	})
	if code != http.StatusConflict {
		t.Fatalf("他机回报应409, got %d", code)
	}
	if j, _ := ts.st.Job("own1"); j == nil || j.Status != "running" {
		t.Fatalf("409 后任务应保持 running: %+v", j)
	}

	// pc-a 自己回报 → 成功
	code, raw := agentPostAs(t, ts, "pc-a", "/api/v1/agent/rendered", map[string]any{
		"job_id": "own1", "ok": true, "oss_key": "u/" + uid + "/100x100/own1.jpg",
	})
	if code != 200 {
		t.Fatalf("本机回报应200: %d %s", code, raw)
	}
	if j, _ := ts.st.Job("own1"); j == nil || j.Status != "done" {
		t.Fatalf("本机回报应落 done: %+v", j)
	}

	// 无主任务(存量 agent_id='')由具名代理代报 → 409(严格归属: 谁领谁报, 无豁免)
	if err := ts.st.CreateJob(store.Job{
		JobID: "own2", UserID: uid, Kind: "gen", Priority: "normal", Positive: "p", Width: 100, Height: 100,
	}); err != nil {
		t.Fatal(err)
	}
	code, raw = agentPostAs(t, ts, "pc-a", "/api/v1/agent/rendered", map[string]any{
		"job_id": "own2", "ok": true, "oss_key": "u/" + uid + "/100x100/own2.jpg",
	})
	if code != http.StatusConflict {
		t.Fatalf("无主任务代报应409(严格归属): %d %s", code, raw)
	}
}

// TestMultiAgentHealthAndBoard 多机: 任一台在线即 health render_ok=true, agent_version 去重拼接;
// 看板单台保持原文案、多台逐台列出机器名。
func TestMultiAgentHealthAndBoard(t *testing.T) {
	ts := newTestServer(t, "", false)
	t.Setenv("AW_AGENT_TOKEN", "tok-hb")

	// 台1 上线 → 单台也显示机器名(2026-12-20: 任何时候都看到是哪台)
	if code, _ := agentPostAs(t, ts, "pc-a", "/api/v1/agent/claim", map[string]any{"version": "1.2.0"}); code != 200 {
		t.Fatalf("pc-a claim: %d", code)
	}
	if txt := ts.api.agentStatusText(); !strings.Contains(txt, "pc-a") || !strings.Contains(txt, "在线") {
		t.Fatalf("单台看板应显示机器名: %q", txt)
	}
	// 台2 上线 → 逐台列出
	if code, _ := agentPostAs(t, ts, "pc-b", "/api/v1/agent/claim", map[string]any{"version": "1.2.0"}); code != 200 {
		t.Fatalf("pc-b claim: %d", code)
	}
	txt := ts.api.agentStatusText()
	if !strings.Contains(txt, "pc-a") || !strings.Contains(txt, "pc-b") || !strings.Contains(txt, "在线") {
		t.Fatalf("多台看板应逐台列出: %q", txt)
	}

	// health: 任一台在线 → render_ok; 版本去重
	_, raw := ts.do(t, "GET", "/api/v1/health", "", nil)
	var henv struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(raw, &henv)
	if henv.Data["render_ok"] != true {
		t.Fatalf("任一台在线 render_ok 应 true: %v", henv.Data)
	}
	if henv.Data["agent_version"] != "1.2.0" {
		t.Fatalf("同版本应去重为单值: %v", henv.Data)
	}
}
