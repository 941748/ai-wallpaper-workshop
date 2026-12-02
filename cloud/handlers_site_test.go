package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// doNoRedirect GET 请求但不跟随重定向(302 断言用; 默认 client 会跳到 Gitee 拿到对方响应)。
func doNoRedirect(t *testing.T, ts *testServer, path string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(ts.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// TestGoDownloadDirect 下载直出(负责人 2026-12-02: PC/安卓包杭州机器直供, 不再302跳 Gitee
// ——手机端跳转会报风险; Gitee 降为页面备用): releases/ 文件齐全 → 200 直出带附件头;
// 文件缺失 → 回退 302 Gitee 直链(下载不中断)。
func TestGoDownloadDirect(t *testing.T) {
	ts := newTestServer(t, "", false)
	rel := filepath.Join(ts.data, "releases")
	if err := os.MkdirAll(rel, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1) manifest 缺失 → /go/dl 回退 302 Gitee
	resp := doNoRedirect(t, ts, "/go/dl")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("无manifest应302回退: %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "gitee.com") {
		t.Fatalf("应回退Gitee直链: %s", loc)
	}

	// 2) manifest+文件齐全 → 200 直出, 附件头带文件名
	if err := os.WriteFile(filepath.Join(rel, "manifest.json"),
		[]byte(`{"version":"1.2.15","file":"AIWallpaper-1.2.15.exe"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rel, "AIWallpaper-1.2.15.exe"),
		[]byte("EXE-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp = doNoRedirect(t, ts, "/go/dl")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("直出应200: %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "EXE-BYTES" {
		t.Fatalf("直出内容不符: %q", body)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "AIWallpaper-1.2.15.exe") {
		t.Fatalf("附件头应带文件名: %s", cd)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "octet-stream") {
		t.Fatalf("Content-Type 应 octet-stream: %s", ct)
	}

	// 3) /go/apk: 无 manifest-android → 404; 有 → 200 直出
	resp = doNoRedirect(t, ts, "/go/apk")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("无APK manifest应404: %d", resp.StatusCode)
	}
	if err := os.WriteFile(filepath.Join(rel, "manifest-android.json"),
		[]byte(`{"version":"1.1.18","file":"AIWallpaper-Android-1.1.18.apk"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rel, "AIWallpaper-Android-1.1.18.apk"),
		[]byte("APK-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp = doNoRedirect(t, ts, "/go/apk")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("APK直出应200: %d", resp.StatusCode)
	}
	body, _ = io.ReadAll(resp.Body)
	if string(body) != "APK-BYTES" {
		t.Fatalf("APK直出内容不符: %q", body)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "AIWallpaper-Android-1.1.18.apk") {
		t.Fatalf("APK附件头应带文件名: %s", cd)
	}
}
