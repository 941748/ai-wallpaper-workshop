package main

import (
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

// TestGoDownload302 下载计数中转 302 跳 Gitee(负责人 2026-12-03: 杭州实测下载慢,
// 下载源改回 Gitee, 字节由 Gitee 承载): /go/dl 恒 302 当前版直链;
// /go/apk 版本取 manifest-android.json(缺失 404), 有则 302 资产直链。
func TestGoDownload302(t *testing.T) {
	ts := newTestServer(t, "", false)
	rel := filepath.Join(ts.data, "releases")
	if err := os.MkdirAll(rel, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1) /go/dl 不依赖 manifest → 恒 302 Gitee 当前版直链(计数在跳转前落库)
	resp := doNoRedirect(t, ts, "/go/dl")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("/go/dl 应302: %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "gitee.com") ||
		!strings.Contains(loc, "AIWallpaper.exe") {
		t.Fatalf("/go/dl 应302到Gitee直链: %s", loc)
	}

	// 2) /go/apk: 无 manifest-android → 404
	resp = doNoRedirect(t, ts, "/go/apk")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("无APK manifest应404: %d", resp.StatusCode)
	}

	// 3) /go/apk: manifest 齐 → 302 Gitee 资产直链(tag=android-v{ver})
	if err := os.WriteFile(filepath.Join(rel, "manifest-android.json"),
		[]byte(`{"version":"1.1.18","file":"AIWallpaper-Android-1.1.18.apk"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	resp = doNoRedirect(t, ts, "/go/apk")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("/go/apk 应302: %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "android-v1.1.18") ||
		!strings.Contains(loc, "AIWallpaper-Android-1.1.18.apk") {
		t.Fatalf("/go/apk 应302到Gitee资产直链: %s", loc)
	}
}
