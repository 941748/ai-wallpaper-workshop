package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// ---------- 出图模型选择(面板) + 工作流模板下发(agent) ----------

// handleAdminWorkflowGet GET /api/v1/admin/workflow 面板读当前模型与白名单。
func (a *API) handleAdminWorkflowGet(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	writeOK(w, map[string]any{
		"default": a.reg.DefaultID(),
		"list":    a.reg.List(),
	})
}

// handleAdminWorkflowSet POST /api/v1/admin/workflow {default} 面板切换当前出图模型。
// 即时生效: 后续 next/pregen/generate 的 Resolve("") 全部跟随; 在途任务不变。
func (a *API) handleAdminWorkflowSet(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Default string `json:"default"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || body.Default == "" {
		writeFail(w, http.StatusBadRequest, "bad request")
		return
	}
	if !a.reg.SetDefault(body.Default) {
		writeFail(w, http.StatusNotFound, "工作流不在白名单")
		return
	}
	a.logf("出图模型切换 → %s (面板)", body.Default)
	writeOK(w, map[string]string{"default": body.Default})
}

// handleAgentTemplates GET /api/v1/agent/templates 出图机拉取全部工作流模板。
// 真源=data/workflows/(运行时文件, 启动时由内嵌模板补缺); aw-agent 启动+定期全量同步,
// 换模板/加模型后出图机自动跟上, 无需手工拷文件(负责人 2026-12-28: 保持 aw-agent 单文件)。
func (a *API) handleAgentTemplates(w http.ResponseWriter, r *http.Request) {
	if !a.authAgent(w, r) {
		return
	}
	dir := filepath.Join(a.dataDir, "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		// 目录缺失(全新环境/被清理): 内嵌模板补种后重读
		if seedErr := SeedTemplates(dir); seedErr != nil {
			writeFail(w, http.StatusInternalServerError, "模板目录不可读: "+err.Error())
			return
		}
		entries, err = os.ReadDir(dir)
		if err != nil {
			writeFail(w, http.StatusInternalServerError, "模板目录不可读: "+err.Error())
			return
		}
	}
	// 值按原文字符串下发(wf-base 含裸占位符 {{SEED}} 非严格 JSON, RawMessage 会破坏外层结构);
	// aw-agent 侧按字符串落盘即为模板文件。
	tpls := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			tpls[strings.TrimSuffix(e.Name(), ".json")] = string(b)
		}
	}
	writeOK(w, map[string]any{"templates": tpls})
}
