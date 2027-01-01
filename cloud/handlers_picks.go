package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

// ---------- 大神审美(推荐壁纸): 官网栏目 + 管理面板勾选 ----------

// handlePicksList GET /api/v1/picks 官网「大神的审美」栏目数据(公开只读)。
// 只回展示用签名缩略图与官网下载路由, 不含任何 OSS 凭据;
// 签名 24h 现签(页面每次请求刷新), 下载走 /go/pick/{id} 短时效现签。
func (a *API) handlePicksList(w http.ResponseWriter, r *http.Request) {
	rows, err := a.st.ListPicks(60)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		thumb, err := presignOSSGETThumb(p.OssKey, 24*time.Hour)
		if err != nil {
			continue // OSS 未配置: 该行跳过(不下发空图源)
		}
		items = append(items, map[string]any{
			"id":    p.JobID,
			"w":     p.Width,
			"h":     p.Height,
			"thumb": thumb,
			"dl":    "/go/pick/" + p.JobID,
			"tags":  p.Combo,
		})
	}
	writeOK(w, map[string]any{"items": items})
}

// 限流(负责人 2026-12-20): 同一 IP 滑动 10 分钟内已下载 3 张 → 第 4 次不下发,
// 跳首页弹 PC 客户端下载提示; 查询失败放行(fail-open 不挡正常用户)。
const (
	pickDLWindow = 10 * time.Minute
	pickDLMax    = 3
)

// handleGoPick GET /go/pick/{id} 推荐壁纸下载: 仅限已推荐(picked=1)归档图,
// 现签 OSS 原图 URL 302 直下(字节走 OSS, 服务器零带宽)。
// 签名 10 分钟短时效防转发白嫖; 计数 site_event "pick_dl"(接入看板统计)。
func (a *API) handleGoPick(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	row, err := a.st.PickOnly(id)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if row == nil || row.OssKey == "" {
		http.NotFound(w, r)
		return
	}
	if throttled, err := a.st.PickDLThrottled(siteVisitorIP(r), pickDLWindow, pickDLMax); err == nil && throttled {
		a.logf("壁纸下载限流 ip=%s (10分钟内已满%d张)", siteVisitorIP(r), pickDLMax)
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/?dl_limit=1", http.StatusFound)
		return
	}
	url, err := presignOSSGET(row.OssKey, 10*time.Minute)
	if err != nil || url == "" {
		writeFail(w, http.StatusServiceUnavailable, "OSS 未配置")
		return
	}
	if err := a.st.RecordSiteEvent("pick_dl", siteVisitorHash(r), siteVisitorIP(r)); err != nil {
		a.logf("优选下载计数失败: %v", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, url, http.StatusFound)
}

// adminPicksAuth 面板端点鉴权: adminToken 未配置或 token 不符 → 404(与 status 端点同口径)。
func (a *API) adminPicksAuth(w http.ResponseWriter, r *http.Request) bool {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return false
	}
	return true
}

// handleAdminPicksList GET /api/v1/admin/picks?page=&size=&only=&q=
// 面板大神审美页: 分页浏览全部生成壁纸(缩略图+原图签名, 供灯箱细看与勾选)。
func (a *API) handleAdminPicksList(w http.ResponseWriter, r *http.Request) {
	if !a.adminPicksAuth(w, r) {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	only := q.Get("only") == "1"
	kw := q.Get("q")
	rows, total, err := a.st.ListArchivePicked(page, size, only, kw)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		thumb, _ := presignOSSGETThumb(p.OssKey, time.Hour)
		orig, _ := presignOSSGET(p.OssKey, 30*time.Minute) // 灯箱看原图(选图细看)
		items = append(items, map[string]any{
			"id":      p.JobID,
			"w":       p.Width,
			"h":       p.Height,
			"pos":     p.Positive,
			"combo":   p.Combo,
			"wf":      p.WorkflowID,
			"wf_name": wfDisplayName(a.reg, p.WorkflowID),
			"created": p.CreatedAt,
			"picked":  p.Picked,
			"thumb":   thumb,
			"orig":    orig,
		})
	}
	writeOK(w, map[string]any{"items": items, "total": total, "page": page, "size": size})
}

// handleAdminPickToggle POST /api/v1/admin/picks/toggle {job_id, on}
// 勾选/取消推荐, 即时生效(官网下次请求即新列表, 零部署)。
func (a *API) handleAdminPickToggle(w http.ResponseWriter, r *http.Request) {
	if !a.adminPicksAuth(w, r) {
		return
	}
	var body struct {
		JobID string `json:"job_id"`
		On    bool   `json:"on"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || body.JobID == "" {
		writeFail(w, http.StatusBadRequest, "bad request")
		return
	}
	ok, err := a.st.TogglePick(body.JobID, body.On)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeFail(w, http.StatusNotFound, "归档不存在")
		return
	}
	a.logf("大神审美 %s job=%s", map[bool]string{true: "推荐", false: "取消推荐"}[body.On], body.JobID)
	writeOK(w, map[string]bool{"picked": body.On})
}

// wfDisplayName 出图模型展示名(面板大神审美灯箱): 注册表命中返回 Name(如 "Qwen-Image 2.1"),
// 未登记/旧数据(如 "std")回退原值; 空则空串(前端不显示模型段)。
func wfDisplayName(reg *Registry, id string) string {
	if reg != nil {
		if w, ok := reg.Get(id); ok && w.Name != "" {
			return w.Name
		}
	}
	return id
}
