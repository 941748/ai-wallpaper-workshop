package main

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestAgentStreamPush SSE 长连接(任务门铃): 鉴权 → hello 事件 → notifyNewJob 唤醒 → task 事件。
// 语义: SSE 只推唤醒信号, 领任务仍走 claim 端点(原子性不变)。
func TestAgentStreamPush(t *testing.T) {
	ts := newTestServer(t, "", false)
	t.Setenv("AW_AGENT_TOKEN", "tok-sse-test")

	// 未鉴权 → 401
	resp0, err := http.Get(ts.srv.URL + "/api/v1/agent/stream")
	if err != nil {
		t.Fatal(err)
	}
	resp0.Body.Close()
	if resp0.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无 token 应401: %d", resp0.StatusCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.srv.URL+"/api/v1/agent/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer tok-sse-test")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("应200: %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type 错: %q", ct)
	}
	// 鉴权即刷心跳(按 X-Agent-Id 分台; 无此头归 default)
	ts.api.agentMu.Lock()
	a := ts.api.agentSeen[agentIDOf(req)]
	ts.api.agentMu.Unlock()
	if a == 0 {
		t.Fatal("连接建立应刷新 agentSeen")
	}

	// 连接后 300ms 触发新任务唤醒
	go func() {
		time.Sleep(300 * time.Millisecond)
		ts.api.notifyNewJob()
	}()

	sc := bufio.NewScanner(resp.Body)
	phase := 0 // 0=等 hello, 1=等 task
	for sc.Scan() {
		line := sc.Text()
		switch {
		case phase == 0 && strings.Contains(line, "event: hello"):
			phase = 1
		case phase == 1 && strings.Contains(line, "event: task"):
			t.Log("收到 task 唤醒事件 ✓")
			return
		}
	}
	t.Fatalf("流结束仍未收到 task 事件(scanner err=%v, phase=%d)", sc.Err(), phase)
}

// TestNotifyNewJobNoop jobNotify 为 nil(如面板模式)时 notify 必须安全空操作。
func TestNotifyNewJobNoop(t *testing.T) {
	a := &API{}
	a.notifyNewJob() // 不 panic 即通过
}
