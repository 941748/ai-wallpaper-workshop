// 看板「提示词」页签后端: 结构化读写 prompts.json(编辑器专用, 不暴露裸 JSON)。
// GET  返回编辑器全量视图(词条状态/引用风险/备份列表); POST 保存整份配置
// (校验 → 自动备份 → 原子写 → 热生效, 与 manifest 同模式)。
// 保存确认在前端做(系统词 diff / 词条摘要 / 删除引用风险), 服务端只做合法性校验。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"wallpaper/internal/taxonomy"
)

var (
	prIDRe      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	prBackupRe  = regexp.MustCompile(`^prompts-\d{10,}\.json$`)
	prBackupsN  = 10 // 备份保留份数
	prMaxPrompt = 4096
	prMaxMenu   = 8192
	prMaxSys    = 16384
)

// ---------- GET: 编辑器视图 ----------

type prEntry struct {
	Dim      string   `json:"dim"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Prompt   string   `json:"prompt"`
	Menu     string   `json:"menu,omitempty"`
	Status   string   `json:"status"`           // builtin | changed | added
	Removed  bool     `json:"removed,omitempty"` // 已软删(展示在已删除区)
	PackRefs []string `json:"pack_refs,omitempty"`
	UserRefs int      `json:"user_refs,omitempty"`
}

type prBackup struct {
	File string `json:"file"`
	At   string `json:"at"`
}

type prView struct {
	SystemPrompt string       `json:"system_prompt"` // 当前生效值(外置或内置)
	SystemSource string       `json:"system_source"` // file | builtin
	Dims         []map[string]string `json:"dims"`  // [{id,name}] 5 维中文名(编辑器下拉)
	Entries      []prEntry    `json:"entries"`       // 运行时词典全部词条(含 removed 标记)
	Backups      []prBackup   `json:"backups"`
	Status       string       `json:"status"` // promptsConfStatus 摘要
	Raw          promptsConf  `json:"raw"`    // 文件原始配置(编辑器工作副本, 保存时整份回传)
}

// builtinValueIndex 内置词条反查: id -> (dimID, value)。
func builtinValueIndex() (map[string]string, map[string]taxonomy.Value) {
	dimOf := map[string]string{}
	vals := map[string]taxonomy.Value{}
	for _, d := range taxonomy.Dimensions {
		for _, v := range d.Values {
			dimOf[v.ID] = d.ID
			vals[v.ID] = v
		}
	}
	return dimOf, vals
}

// userRefCount 扫全库画像: "dim/id" -> 引用用户数(权重键 + 点踩键)。
func (a *API) userRefCount() map[string]int {
	out := map[string]int{}
	rows, err := a.st.AdminUserPrefRows()
	if err != nil {
		return out
	}
	for _, pr := range rows {
		seen := map[string]bool{}
		if pr.Profile != "" {
			var w map[string]float64
			if json.Unmarshal([]byte(pr.Profile), &w) == nil {
				for k := range w {
					seen[k] = true
				}
			}
		}
		if pr.Disliked != "" {
			var arr []string
			if json.Unmarshal([]byte(pr.Disliked), &arr) == nil {
				for _, k := range arr {
					seen[k] = true
				}
			}
		}
		for k := range seen {
			out[k]++
		}
	}
	return out
}

// packRefCount 反查: "dim/id" -> 引用它的风格包名列表。
func packRefCount() map[string][]string {
	out := map[string][]string{}
	for i := range taxonomy.PresetPacks {
		p := &taxonomy.PresetPacks[i]
		for _, d := range taxonomy.Dimensions {
			for _, v := range p.Values(d.ID) {
				k := d.ID + "/" + v
				out[k] = append(out[k], p.Name)
			}
		}
	}
	return out
}

func (a *API) buildPromptsView() prView {
	pc := a.loadPrompts()
	dict := pc.dict()
	dimOf, builtinVals := builtinValueIndex()
	refs := a.userRefCount()
	packs := packRefCount()

	removedSet := map[string]bool{}
	for _, id := range pc.Removed {
		removedSet[id] = true
	}

	view := prView{
		SystemSource: "builtin",
		SystemPrompt: builtinSystemPrompt(),
		Status:       a.promptsConfStatus(),
	}
	for _, d := range taxonomy.Dimensions {
		view.Dims = append(view.Dims, map[string]string{"id": d.ID, "name": d.NameCN})
	}
	if pc.SystemPrompt != "" {
		view.SystemSource = "file"
		view.SystemPrompt = pc.SystemPrompt
	}

	for _, d := range dict {
		for _, v := range d.Values {
			e := prEntry{
				Dim: d.ID, ID: v.ID, Name: v.NameCN,
				Prompt: v.Prompt, Menu: v.Menu,
				Removed:  removedSet[v.ID],
				PackRefs: packs[d.ID+"/"+v.ID],
				UserRefs: refs[d.ID+"/"+v.ID],
			}
			bv, isBuiltin := builtinVals[v.ID]
			switch {
			case !isBuiltin:
				e.Status = "added"
			case v.Prompt != bv.Prompt || v.Menu != bv.Menu || v.NameCN != bv.NameCN:
				e.Status = "changed"
			default:
				e.Status = "builtin"
			}
			view.Entries = append(view.Entries, e)
		}
	}
	// removed 里已不在词典的(理论不应出现)兜底展示
	for _, id := range pc.Removed {
		if bv, ok := builtinVals[id]; ok {
			found := false
			for _, e := range view.Entries {
				if e.ID == id {
					found = true
					break
				}
			}
			if !found {
				view.Entries = append(view.Entries, prEntry{
					Dim: dimOf[id], ID: id, Name: bv.NameCN, Prompt: bv.Prompt,
					Menu: bv.Menu, Status: "builtin", Removed: true,
					PackRefs: packs[dimOf[id]+"/"+id], UserRefs: refs[dimOf[id]+"/"+id],
				})
			}
		}
	}
	sort.Slice(view.Entries, func(i, j int) bool {
		if view.Entries[i].Dim != view.Entries[j].Dim {
			return view.Entries[i].Dim < view.Entries[j].Dim
		}
		return view.Entries[i].ID < view.Entries[j].ID
	})

	view.Backups = a.listPromptBackups()
	view.Raw = pc
	return view
}

// ---------- 备份 ----------

func (a *API) backupDir() string {
	return filepath.Join(a.dataDir, "prompts-backups")
}

func (a *API) listPromptBackups() []prBackup {
	ents, err := os.ReadDir(a.backupDir())
	if err != nil {
		return nil
	}
	var out []prBackup
	for _, e := range ents {
		if e.IsDir() || !prBackupRe.MatchString(e.Name()) {
			continue
		}
		at := ""
		if fi, err := e.Info(); err == nil {
			at = fi.ModTime().Format("01-02 15:04:05")
		}
		out = append(out, prBackup{File: e.Name(), At: at})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File > out[j].File }) // 时间戳倒序
	return out
}

// backupPrompts 覆盖前备份当前文件(保留最近 prBackupsN 份)。
func (a *API) backupPrompts() {
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "prompts.json"))
	if err != nil {
		return // 尚无文件, 无需备份
	}
	dir := a.backupDir()
	_ = os.MkdirAll(dir, 0o755)
	name := fmt.Sprintf("prompts-%d.json", time.Now().UnixNano()/1e6)
	_ = os.WriteFile(filepath.Join(dir, name), raw, 0o644)
	// 裁剪
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && prBackupRe.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := prBackupsN; i < len(names); i++ {
		_ = os.Remove(filepath.Join(dir, names[i]))
	}
}

// savePrompts 原子写 prompts.json(先备份旧文件)。
func (a *API) savePrompts(c promptsConf) error {
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	a.backupPrompts()
	final := filepath.Join(a.dataDir, "prompts.json")
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

// ---------- 校验 ----------

func validatePrompts(c promptsConf) error {
	if len(c.SystemPrompt) > prMaxSys {
		return fmt.Errorf("系统提示词过长(%d>%d字符)", len(c.SystemPrompt), prMaxSys)
	}
	if len(c.Values) > 500 {
		return fmt.Errorf("词条数超限(%d>500)", len(c.Values))
	}
	if len(c.Removed) > 300 {
		return fmt.Errorf("删除数超限(%d>300)", len(c.Removed))
	}
	_, builtinVals := builtinValueIndex()
	validDim := map[string]bool{}
	for _, d := range taxonomy.Dimensions {
		validDim[d.ID] = true
	}
	removed := map[string]bool{}
	for _, id := range c.Removed {
		if _, ok := builtinVals[id]; !ok {
			return fmt.Errorf("removed 含非内置词条: %q(只能删除内置词条)", id)
		}
		removed[id] = true
	}
	for id, ov := range c.Values {
		if !prIDRe.MatchString(id) {
			return fmt.Errorf("非法词条 ID: %q(小写字母开头, 可含数字/_/-, ≤40)", id)
		}
		if len(ov.Prompt) > prMaxPrompt {
			return fmt.Errorf("词条 %s 的 prompt 过长(%d>%d)", id, len(ov.Prompt), prMaxPrompt)
		}
		if ov.Menu != nil && len(*ov.Menu) > prMaxMenu {
			return fmt.Errorf("词条 %s 的 menu 过长(%d>%d)", id, len(*ov.Menu), prMaxMenu)
		}
		if _, isBuiltin := builtinVals[id]; isBuiltin {
			if ov.Name != "" && len([]rune(ov.Name)) > 40 {
				return fmt.Errorf("词条 %s 中文名过长", id)
			}
			continue
		}
		// 新增词条: 必须带 dim + name + prompt
		if !validDim[ov.Dim] {
			return fmt.Errorf("新增词条 %s 缺少有效维度(dim)", id)
		}
		if strings.TrimSpace(ov.Name) == "" || len([]rune(ov.Name)) > 40 {
			return fmt.Errorf("新增词条 %s 需要 1~40 字中文名", id)
		}
		if strings.TrimSpace(ov.Prompt) == "" {
			return fmt.Errorf("新增词条 %s 缺少 prompt", id)
		}
		if removed[id] {
			return fmt.Errorf("词条 %s 已在删除列表, 不能同时新增", id)
		}
	}
	return nil
}

// normalizePrompts 保存前归一化: 与内置完全一致的覆盖剥除(保持文件干净、徽标"同内置"诚实);
// 系统词与内置一致时清空外置。
func normalizePrompts(c *promptsConf) {
	if c.SystemPrompt != "" && c.SystemPrompt == builtinSystemPrompt() {
		c.SystemPrompt = ""
	}
	_, builtinVals := builtinValueIndex()
	for id, ov := range c.Values {
		bv, isBuiltin := builtinVals[id]
		if !isBuiltin {
			continue
		}
		if ov.Prompt == bv.Prompt {
			ov.Prompt = ""
		}
		if ov.Menu != nil && *ov.Menu == bv.Menu {
			ov.Menu = nil
		}
		if ov.Name == "" || ov.Name == bv.NameCN {
			ov.Name = ""
		}
		if ov.Prompt == "" && ov.Menu == nil && ov.Name == "" {
			delete(c.Values, id) // 无有效差异 → 整条剥除
			continue
		}
		c.Values[id] = ov
	}
}

// ---------- handlers ----------

// handleAdminPromptsGet GET /api/v1/admin/prompts
func (a *API) handleAdminPromptsGet(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	writeOK(w, a.buildPromptsView())
}

// handleAdminPromptsSave POST /api/v1/admin/prompts
// body = 整份配置 {system_prompt, values, removed}; 服务端校验+备份+原子写, 响应新视图。
func (a *API) handleAdminPromptsSave(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var c promptsConf
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&c); err != nil {
		writeFail(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	normalizePrompts(&c) // 先剥离与内置一致的无差异覆盖, 再校验
	if err := validatePrompts(c); err != nil {
		writeFail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.savePrompts(c); err != nil {
		writeFail(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	a.logf("prompts.json 已保存(词条%d 删除%d 系统词%d字)",
		len(c.Values), len(c.Removed), len(c.SystemPrompt))
	writeOK(w, a.buildPromptsView())
}

// handleAdminPromptsRollback POST /api/v1/admin/prompts/rollback {file}
func (a *API) handleAdminPromptsRollback(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var body struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || body.File == "" {
		writeFail(w, http.StatusBadRequest, "bad request")
		return
	}
	if !prBackupRe.MatchString(body.File) {
		writeFail(w, http.StatusBadRequest, "非法备份名")
		return
	}
	raw, err := os.ReadFile(filepath.Join(a.backupDir(), body.File))
	if err != nil {
		writeFail(w, http.StatusNotFound, "备份不存在")
		return
	}
	var c promptsConf
	if err := json.Unmarshal(raw, &c); err != nil {
		writeFail(w, http.StatusBadRequest, "备份内容不是合法 prompts.json")
		return
	}
	if err := a.savePrompts(c); err != nil { // save 内部会先备份当前(再覆盖不丢)
		writeFail(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	a.logf("prompts.json 已回滚到 %s", body.File)
	writeOK(w, a.buildPromptsView())
}
