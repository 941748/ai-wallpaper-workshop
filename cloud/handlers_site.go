package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// ---------- 官网 ----------

// handleSite 官网静态页(index.html 与 assets/); 非站点路径返回 404。
// /api/ 下未注册的路径: 浏览器 GET 误入(手输/书签)跳官网, API 客户端(POST 等)仍回 JSON 404。
func (a *API) handleSite(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/") {
		if r.Method == http.MethodGet {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		writeFail(w, http.StatusNotFound, "接口不存在")
		return
	}
	if p == "/" {
		p = "/index.html"
	}
	site, err := filepath.Abs(a.siteDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	fp, err := filepath.Abs(filepath.Join(site, filepath.Clean(p)))
	if err != nil || !strings.HasPrefix(fp, site+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	if p == "/index.html" {
		w.Header().Set("Cache-Control", "no-cache")
		if err := a.st.RecordSiteEvent("pv", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
			a.logf("官网计数失败: %v", err)
		}
	}
	if strings.HasPrefix(p, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeFile(w, r, fp)
}

// handleDownload 客户端安装包下载(支持 Range 断点续传)。
func (a *API) handleDownload(w http.ResponseWriter, r *http.Request) {
	fp := filepath.Join(a.dlDir, "AIWallpaper.exe")
	if _, err := os.Stat(fp); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="AIWallpaper-Setup.exe"`)
	if err := a.st.RecordSiteEvent("dl", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
		a.logf("官网计数失败: %v", err)
	}
	http.ServeFile(w, r, fp)
}

// handleGoDL 客户端下载: 记 dl 事件后由本机直出安装包(负责人 2026-12-02: PC/安卓包改杭州机器
// 直供, 不再302跳 Gitee——手机端跳转会报风险; Gitee 降为官网页面备用下载入口)。
// 文件按 releases/manifest.json 的 file 字段定位; 文件缺失时回退 302 Gitee 直链(下载不中断)。
// 计数语义不变(发起下载即记一次), 客户端自更新路径 /go/dl 不变, 全版本兼容。
func (a *API) handleGoDL(w http.ResponseWriter, r *http.Request) {
	if err := a.st.RecordSiteEvent("dl", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
		a.logf("下载计数失败: %v", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	if fp, name, ok := a.releaseFile("manifest.json"); ok {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
		http.ServeFile(w, r, fp)
		return
	}
	http.Redirect(w, r, giteeReleaseURL(a.version), http.StatusFound)
}

// releaseFile 按 releases/{manifestName} 的 file 字段定位安装包(直出下载源)。
func (a *API) releaseFile(manifestName string) (fp, name string, ok bool) {
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "releases", manifestName))
	if err != nil {
		return "", "", false
	}
	var m releaseManifest
	if json.Unmarshal(raw, &m) != nil || m.File == "" {
		return "", "", false
	}
	fp = filepath.Join(a.dataDir, "releases", m.File)
	if fi, err := os.Stat(fp); err != nil || fi.IsDir() {
		return "", "", false
	}
	return fp, m.File, true
}

// giteeReleaseURL 当前版本安装包的 Gitee Release 直链。
func giteeReleaseURL(ver string) string {
	return "https://gitee.com/QQ941748/ai-wallpaper-workshop/releases/download/v" + ver + "/AIWallpaper.exe"
}

// siteVisitorIP 取访客来源 IP(X-Real-IP / X-Forwarded-For / RemoteAddr)。
func siteVisitorIP(r *http.Request) string {
	ip := r.Header.Get("X-Real-IP")
	if ip == "" {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			ip = strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	if ip == "" {
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			ip = host
		} else {
			ip = r.RemoteAddr
		}
	}
	return ip
}

// siteVisitorHash 访客 IP 的匿名哈希(用于 UV 近似去重; 明文 IP 另存 site_events.ip)。
func siteVisitorHash(r *http.Request) string {
	sum := sha1.Sum([]byte("aw-site-uv:" + siteVisitorIP(r)))
	return hex.EncodeToString(sum[:6])
}

// handleGoAPK 安卓 APK 下载: 记 apk_dl 事件后本机直出(负责人 2026-12-02: 同 handleGoDL,
// 手机端直下不跳转防风险报错); 文件按 manifest-android.json 的 file 字段定位,
// 缺失时回退 302 Gitee 资产(下载不中断)。
func (a *API) handleGoAPK(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "releases", "manifest-android.json"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var m releaseManifest
	if json.Unmarshal(raw, &m) != nil || m.Version == "" {
		http.NotFound(w, r)
		return
	}
	if err := a.st.RecordSiteEvent("apk_dl", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
		a.logf("APK 下载计数失败: %v", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	if fp, name, ok := a.releaseFile("manifest-android.json"); ok {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
		http.ServeFile(w, r, fp)
		return
	}
	http.Redirect(w, r, giteeAPKURL(m.Version), http.StatusFound)
}

// giteeAPKURL 当前安卓版本安装包的 Gitee Release 直链。
func giteeAPKURL(ver string) string {
	return "https://gitee.com/QQ941748/ai-wallpaper-workshop/releases/download/android-v" + ver +
		"/AIWallpaper-Android-" + ver + ".apk"
}

// handleGoAgent 出图机代理下载计数中转: 记 agent_dl 事件后 302 到 Gitee Release 资产。
// 资产命名约定: tag=agent-v{ver}, 文件=aw-agent.exe(与 giteeAgentURL 对应)。
func (a *API) handleGoAgent(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "releases", "manifest-agent.json"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var m releaseManifest
	if json.Unmarshal(raw, &m) != nil || m.Version == "" {
		http.NotFound(w, r)
		return
	}
	if err := a.st.RecordSiteEvent("agent_dl", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
		a.logf("代理下载计数失败: %v", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, giteeAgentURL(m.Version), http.StatusFound)
}

// giteeAgentURL 当前代理版本的 Gitee Release 直链。
func giteeAgentURL(ver string) string {
	return "https://gitee.com/QQ941748/ai-wallpaper-workshop/releases/download/agent-v" + ver +
		"/aw-agent.exe"
}
