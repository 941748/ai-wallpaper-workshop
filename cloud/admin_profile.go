// 看板直改用户词条(2026-12-02 负责人拍板: 放弃全库扫描+批量修复, 改为按用户手动直改)。
// 语义: 管理员在详情抽屉编辑该用户的权重/点踩 → 服务端按运行时词典修剪失效词条
// ("已经没有的词条直接删掉, 按照新的来") → 抬 profile_version → 客户端下次同步自动应用(新者胜)。
package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"wallpaper/cloud/store"
	"wallpaper/internal/taxonomy"
)

// handleAdminUserProfileSave POST /api/v1/admin/users/{uid}/profile
// body = {profile: map[dim/val]weight, disliked: []string}; 两字段必填(整份替换)。
// 修剪规则: 权重键/点踩键(已知维度的 dim/val)必须存在于运行时词典, 否则删除并计数;
// 点踩中的纯文本片段(问卷存量)原样保留。权重裁剪到 0~1。
func (a *API) handleAdminUserProfileSave(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	uid := r.PathValue("uid")
	if uid == "" {
		writeFail(w, http.StatusBadRequest, "missing uid")
		return
	}
	if u, err := a.st.UserByID(uid); err != nil || u == nil { // store 对不存在用户返回 (nil, nil)
		writeFail(w, http.StatusNotFound, "用户不存在")
		return
	}
	var req struct {
		Profile  *map[string]float64 `json:"profile"`
		Disliked *[]string           `json:"disliked"`
		Packs    *[]string           `json:"packs"` // 缺省=不动(保持原三态); []=清空; [...]=选中(2026-12-02 三端统一)
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&req); err != nil {
		writeFail(w, http.StatusBadRequest, "请求体解析失败")
		return
	}
	if req.Profile == nil || req.Disliked == nil {
		writeFail(w, http.StatusBadRequest, "profile 与 disliked 均必填(整份替换)")
		return
	}
	if req.Packs != nil {
		cfgPacks := a.loadPrompts().Packs
		for _, n := range *req.Packs {
			found := false
			for _, p := range cfgPacks {
				if p.Name == n {
					found = true
					break
				}
			}
			if !found {
				writeFail(w, http.StatusBadRequest, "未知风格包: "+n)
				return
			}
		}
	}

	dict := a.loadPrompts().Dict()
	prunedW, prunedD := 0, 0
	for k, v := range *req.Profile {
		dim, val, ok := strings.Cut(k, "/")
		if !ok || taxonomy.ValueOfIn(dict, dim, val) == nil {
			delete(*req.Profile, k) // 失效词条直接删, 按照新的来
			prunedW++
			continue
		}
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		(*req.Profile)[k] = v
	}
	dis := make([]string, 0, len(*req.Disliked))
	seen := map[string]bool{}
	for _, e := range *req.Disliked {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue
		}
		if dim, val, ok := strings.Cut(e, "/"); ok && dimKnownIn(dict, dim) &&
			taxonomy.ValueOfIn(dict, dim, val) == nil {
			prunedD++ // 点踩死键删除
			continue
		}
		seen[e] = true
		dis = append(dis, e)
	}

	old, _ := a.st.LoadProfileSnapshot(uid)
	newPv := 1
	snap := store.ProfileSnapshot{UserID: uid, ProfileVersion: 1}
	if old != nil {
		newPv = old.ProfileVersion + 1
		snap = *old // 保留 screen/custom/packs 三态
		snap.ProfileVersion = newPv
	}
	if b, err := json.Marshal(*req.Profile); err == nil {
		snap.Profile = string(b)
	}
	if b, err := json.Marshal(dis); err == nil {
		snap.Disliked = string(b)
	}
	if req.Packs != nil {
		if b, err := json.Marshal(*req.Packs); err == nil {
			snap.Packs = string(b) // [] → "[]"(清空), [...] → 列表; 缺省不进此分支保持原三态
		}
	}
	if err := a.st.SaveProfileSnapshot(snap); err != nil {
		writeFail(w, http.StatusInternalServerError, "保存失败")
		return
	}
	a.logf("看板偏好微调 user=%s pv→%d 修剪失效: 权重%d 点踩%d 包改动=%v",
		uid, newPv, prunedW, prunedD, req.Packs != nil)
	writeOK(w, map[string]any{
		"profile_version":    newPv,
		"pruned_weights":     prunedW,
		"pruned_disliked":    prunedD,
		"weights_remaining":  len(*req.Profile),
		"disliked_remaining": len(dis),
	})
}

// dimKnownIn 维度 ID 是否在词典中。
func dimKnownIn(dict []taxonomy.Dimension, dim string) bool {
	for i := range dict {
		if dict[i].ID == dim {
			return true
		}
	}
	return false
}
