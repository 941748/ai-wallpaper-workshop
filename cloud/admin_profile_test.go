package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"wallpaper/internal/taxonomy"
)

// TestAdminUserProfileSave 词条直改端点: 鉴权/必填/失效词条修剪/抬 pv/保留 packs 三态。
func TestAdminUserProfileSave(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"
	uid, userTok := ts.register(t)

	// 预置画像: 活键 + 失效键 + 点踩(活键/死键/存量文本), packs 显式选中须保留
	pre := map[string]any{
		"profile_version": 3,
		"profile":         map[string]float64{"style/ink": 0.9, "style/ghost": 0.8},
		"disliked":        []string{"subject/weapons", "subject/ghostx", "legacy fragment"},
		"packs":           []string{"国风仙侠"},
	}
	if _, raw := ts.do(t, "POST", "/api/v1/profile", userTok, pre); len(raw) == 0 {
		t.Fatal("预置画像失败")
	}

	// 无 token → 404
	if code, _ := doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile", nil); code != http.StatusNotFound {
		t.Fatalf("无token应404: %d", code)
	}

	// 用户不存在 → 404(store 对不存在返回 (nil,nil), 不得放行插孤儿行)
	code, raw := doPromptsReq(t, ts, "POST", "/api/v1/admin/users/no-such-user/profile?token=adm-test",
		map[string]any{"profile": map[string]float64{}, "disliked": []string{}})
	if code != http.StatusNotFound {
		t.Fatalf("不存在用户应404: %d %s", code, raw)
	}

	// 缺 disliked → 400
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile?token=adm-test",
		map[string]any{"profile": map[string]float64{"style/ink": 0.9}})
	if code != http.StatusBadRequest {
		t.Fatalf("缺字段应400: %d %s", code, raw)
	}

	// 正常保存: 失效键 style/ghost、点踩死键 subject/ghostx 应被修剪; 活键与存量文本保留
	body := map[string]any{
		"profile":  map[string]float64{"style/ink": 0.7, "style/ghost": 0.8, "style/realism": 1.5},
		"disliked": []string{"subject/aurora", "subject/ghostx", "legacy fragment", "subject/aurora"},
	}
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile?token=adm-test", body)
	if code != http.StatusOK {
		t.Fatalf("保存应200: %d %s", code, raw)
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			ProfileVersion int `json:"profile_version"`
			PrunedW        int `json:"pruned_weights"`
			PrunedD        int `json:"pruned_disliked"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	// pv 链: 注册授1 → 预置 /api/v1/profile 授2 → 直改授3
	if !env.Success || env.Data.ProfileVersion != 3 {
		t.Fatalf("pv 应 2→3: %+v", env.Data)
	}
	if env.Data.PrunedW != 1 || env.Data.PrunedD != 1 {
		t.Fatalf("应修剪失效权重1/死点踩1: %+v", env.Data)
	}

	// 落库核验: 活键保留且裁剪、点踩去重、packs 三态未被动
	snap, err := ts.st.LoadProfileSnapshot(uid)
	if err != nil || snap == nil {
		t.Fatalf("读快照失败: %v", err)
	}
	var w map[string]float64
	_ = json.Unmarshal([]byte(snap.Profile), &w)
	if _, ok := w["style/ghost"]; ok {
		t.Fatalf("失效键应已删: %v", w)
	}
	if w["style/ink"] != 0.7 {
		t.Fatalf("活键应更新为0.7: %v", w)
	}
	if w["style/realism"] != 1 { // 1.5 裁剪到 1
		t.Fatalf("权重应裁剪到1: %v", w)
	}
	var d []string
	_ = json.Unmarshal([]byte(snap.Disliked), &d)
	if len(d) != 2 || d[0] != "subject/aurora" || d[1] != "legacy fragment" {
		t.Fatalf("点踩应去重+删死键+留文本: %v", d)
	}
	if snap.Packs != `["国风仙侠"]` {
		t.Fatalf("packs 三态不应被改动: %q", snap.Packs)
	}
	if snap.ProfileVersion != 3 {
		t.Fatalf("落库 pv 应3: %d", snap.ProfileVersion)
	}
}

// TestAdminUserProfilePacks 包三态透传 + 详情编辑原料(2026-12-02 三端统一微调)。
func TestAdminUserProfilePacks(t *testing.T) {
	ts := newTestServer(t, "", false)
	ts.api.adminToken = "adm-test"
	uid, _ := ts.register(t)

	// 详情初始: 注册默认落包(ensureDefaultSnapshot) + pack_list 全量预设包
	code, raw := doPromptsReq(t, ts, "GET", "/api/v1/admin/users/"+uid+"/detail?token=adm-test", nil)
	if code != http.StatusOK {
		t.Fatalf("detail应200: %d %s", code, raw)
	}
	var denv struct {
		Success bool `json:"success"`
		Data    struct {
			Edit struct {
				Packs    []string `json:"packs"`
				PackList []struct {
					Name   string   `json:"name"`
					Covers []string `json:"covers"`
				} `json:"pack_list"`
			} `json:"edit"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &denv); err != nil {
		t.Fatal(err)
	}
	if !denv.Success || len(denv.Data.Edit.Packs) != 1 || denv.Data.Edit.Packs[0] != taxonomy.DefaultPackName {
		t.Fatalf("初始包应为默认包: %+v", denv.Data.Edit.Packs)
	}
	if len(denv.Data.Edit.PackList) != len(taxonomy.Seed().Packs) {
		t.Fatalf("pack_list 应全量预设包: %d", len(denv.Data.Edit.PackList))
	}
	if len(denv.Data.Edit.PackList[0].Covers) == 0 {
		t.Fatal("包覆盖不应为空")
	}

	// 取一个非默认包做覆盖断言
	other := ""
	for _, p := range taxonomy.Seed().Packs {
		if p.Name != taxonomy.DefaultPackName {
			other = p.Name
			break
		}
	}
	if other == "" {
		t.Fatal("预设包应至少两个")
	}

	// 传 list 覆盖
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile?token=adm-test",
		map[string]any{"profile": map[string]float64{"style/ink": 0.9},
			"disliked": []string{}, "packs": []string{other}})
	if code != http.StatusOK {
		t.Fatalf("带包保存应200: %d %s", code, raw)
	}
	snap, _ := ts.st.LoadProfileSnapshot(uid)
	if snap == nil || snap.Packs != fmt.Sprintf("[%q]", other) {
		t.Fatalf("包应落库为 %q: %+v", other, snap)
	}
	if snap.ProfileVersion != 2 {
		t.Fatalf("pv应2: %d", snap.ProfileVersion)
	}

	// 清空(空数组 → "[]")
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile?token=adm-test",
		map[string]any{"profile": map[string]float64{"style/ink": 0.9},
			"disliked": []string{}, "packs": []string{}})
	if code != http.StatusOK {
		t.Fatalf("清空应200: %d %s", code, raw)
	}
	snap, _ = ts.st.LoadProfileSnapshot(uid)
	if snap == nil || snap.Packs != "[]" {
		t.Fatalf("包应清空为 []: %+v", snap)
	}

	// 非法包名 → 400
	code, raw = doPromptsReq(t, ts, "POST", "/api/v1/admin/users/"+uid+"/profile?token=adm-test",
		map[string]any{"profile": map[string]float64{"style/ink": 0.9},
			"disliked": []string{}, "packs": []string{"不存在的包"}})
	if code != http.StatusBadRequest {
		t.Fatalf("非法包应400: %d %s", code, raw)
	}
}
