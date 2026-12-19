// 看板「提示词」页签后端: 结构化读写 prompts.json(全量真源, 编辑器专用, 不暴露裸 JSON)。
// GET  返回编辑器全量视图(词条状态/引用风险/备份列表); POST 保存整份配置
// (校验 → 自动备份 → 原子写 → 热生效, 与 manifest 同模式)。
// 2026-12-03 架构: 单字段方向词(素材库已并入), 风格包随整份配置增删改查;
// 删除词条=从 dimensions 移除(恢复走备份回滚), 旧 removed 软删随格式迁移退役。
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
	prIDRe        = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	prBackupRe    = regexp.MustCompile(`^prompts-\d{10,}\.json$`)
	prBackupsN    = 10    // 备份保留份数
	prMaxPrompt   = 16384 // 单词条方向词上限(含并入的素材段)
	prMaxFallback = 512   // 回退精简词上限(LLM 超时直接发给出图机的短语)
	prMaxSys      = 16384 // 系统提示词上限
)

// ---------- GET: 编辑器视图 ----------

type prEntry struct {
	Dim      string   `json:"dim"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Prompt   string   `json:"prompt"`
	Fallback string   `json:"fallback,omitempty"`
	Free     bool     `json:"free,omitempty"`
	Status   string   `json:"status"` // same | changed | added
	PackRefs []string `json:"pack_refs,omitempty"`
	UserRefs int      `json:"user_refs,omitempty"`
}

type prBackup struct {
	File string `json:"file"`
	At   string `json:"at"`
}

type prView struct {
	SystemPrompt string              `json:"system_prompt"` // 当前生效值(文件自定义或种子默认)
	SystemSource string              `json:"system_source"` // file | seed
	Dims         []map[string]string `json:"dims"`          // [{id,name}] 5 维中文名(编辑器下拉)
	Entries      []prEntry           `json:"entries"`       // 运行时词典全部词条
	Backups      []prBackup          `json:"backups"`
	Status       string              `json:"status"` // promptsConfStatus 摘要
	Raw          promptsConf         `json:"raw"`    // 文件原始配置(编辑器工作副本, 保存时整份回传)
}

// seedIndex 种子词条索引: id -> (dimID, value)。状态徽标"同默认/已改"的对照基准。
func seedIndex() (map[string]string, map[string]taxonomy.FileVal) {
	dimOf := map[string]string{}
	vals := map[string]taxonomy.FileVal{}
	for _, d := range taxonomy.Seed().Dimensions {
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

// packRefCount 反查: "dim/id" -> 引用它的风格包名列表(配置包为准)。
func packRefCount(packs []taxonomy.Pack, dict []taxonomy.Dimension) map[string][]string {
	out := map[string][]string{}
	for _, p := range packs {
		for _, d := range dict {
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
	dict := pc.Dict()
	_, seedVals := seedIndex()
	refs := a.userRefCount()
	packs := packRefCount(pc.Packs, dict)

	view := prView{
		SystemSource: "seed",
		SystemPrompt: systemPromptText(pc),
		Status:       a.promptsConfStatus(),
	}
	if pc.SystemPrompt != "" && pc.SystemPrompt != taxonomy.Seed().SystemPrompt {
		view.SystemSource = "file"
	}
	for _, d := range pc.Dimensions {
		view.Dims = append(view.Dims, map[string]string{"id": d.ID, "name": d.Name})
	}

	for _, d := range dict {
		for _, v := range d.Values {
			e := prEntry{
				Dim: d.ID, ID: v.ID, Name: v.NameCN,
				Prompt: v.Prompt, Fallback: v.Fallback, Free: v.Free,
				PackRefs: packs[d.ID+"/"+v.ID],
				UserRefs: refs[d.ID+"/"+v.ID],
			}
			sv, inSeed := seedVals[v.ID]
			switch {
			case !inSeed:
				e.Status = "added"
			case v.Prompt != sv.Prompt || v.NameCN != sv.Name:
				e.Status = "changed"
			default:
				e.Status = "same"
			}
			view.Entries = append(view.Entries, e)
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
	if len(c.Dimensions) == 0 {
		return fmt.Errorf("词典不能为空(至少保留 5 个维度)")
	}
	validDim := map[string]bool{
		taxonomy.DimStyle: true, taxonomy.DimSubject: true, taxonomy.DimPalette: true,
		taxonomy.DimMood: true, taxonomy.DimComposition: true,
	}
	seenID := map[string]bool{}
	total := 0
	dimHas := map[string]bool{}
	for _, d := range c.Dimensions {
		if !validDim[d.ID] {
			return fmt.Errorf("非法维度: %q", d.ID)
		}
		if dimHas[d.ID] {
			return fmt.Errorf("维度重复: %q", d.ID)
		}
		dimHas[d.ID] = true
		for _, v := range d.Values {
			total++
			if total > 500 {
				return fmt.Errorf("词条数超限(>500)")
			}
			if !prIDRe.MatchString(v.ID) {
				return fmt.Errorf("非法词条 ID: %q(小写字母开头, 可含数字/_/-, ≤40)", v.ID)
			}
			if seenID[v.ID] {
				return fmt.Errorf("词条 ID 重复: %q(跨维唯一)", v.ID)
			}
			seenID[v.ID] = true
			if len(v.Prompt) == 0 || strings.TrimSpace(v.Prompt) == "" {
				return fmt.Errorf("词条 %s 缺少方向词", v.ID)
			}
			if len(v.Prompt) > prMaxPrompt {
				return fmt.Errorf("词条 %s 的方向词过长(%d>%d)", v.ID, len(v.Prompt), prMaxPrompt)
			}
			if len(v.Fallback) > prMaxFallback {
				return fmt.Errorf("词条 %s 的回退短语过长(%d>%d)", v.ID, len(v.Fallback), prMaxFallback)
			}
			if strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 40 {
				return fmt.Errorf("词条 %s 需要 1~40 字中文名", v.ID)
			}
		}
	}
	for _, d := range []string{taxonomy.DimStyle, taxonomy.DimSubject, taxonomy.DimPalette,
		taxonomy.DimMood, taxonomy.DimComposition} {
		if !dimHas[d] {
			return fmt.Errorf("缺少维度: %q", d)
		}
	}
	// 风格包: 单值骨架(风格/题材/色调/情绪各 1, 构图 1~3; 2026-11-27 定稿) + 引用必须存在
	if len(c.Packs) > 50 {
		return fmt.Errorf("风格包数超限(>50)")
	}
	packNames := map[string]bool{}
	for _, p := range c.Packs {
		name := strings.TrimSpace(p.Name)
		if name == "" || len([]rune(name)) > 40 {
			return fmt.Errorf("风格包需要 1~40 字名称")
		}
		if packNames[name] {
			return fmt.Errorf("风格包名重复: %q", name)
		}
		packNames[name] = true
		for dimID, vals := range map[string][]string{
			taxonomy.DimStyle: p.Style, taxonomy.DimSubject: p.Subject,
			taxonomy.DimPalette: p.Palette, taxonomy.DimMood: p.Mood,
			taxonomy.DimComposition: p.Composition,
		} {
			lo, hi := 1, 1
			if dimID == taxonomy.DimComposition {
				lo, hi = 1, 3
			}
			if len(vals) < lo || len(vals) > hi {
				return fmt.Errorf("风格包「%s」%s 需 %d~%d 个词条", name, dimID, lo, hi)
			}
			for _, v := range vals {
				if !seenID[v] {
					return fmt.Errorf("风格包「%s」引用了不存在的词条: %q", name, v)
				}
			}
		}
	}
	return nil
}

// normalizePrompts 保存前归一化: 系统词与种子默认一致时清空(保持文件干净、状态徽标诚实)。
func normalizePrompts(c *promptsConf) {
	if c.SystemPrompt != "" && c.SystemPrompt == taxonomy.Seed().SystemPrompt {
		c.SystemPrompt = ""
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
// body = 整份全量配置 {system_prompt, dimensions, packs}; 服务端校验+备份+原子写, 响应新视图。
func (a *API) handleAdminPromptsSave(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var c promptsConf
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&c); err != nil {
		writeFail(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	normalizePrompts(&c)
	if err := validatePrompts(c); err != nil {
		writeFail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.savePrompts(c); err != nil {
		writeFail(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	a.logf("prompts.json 已保存(词条%d 包%d 系统词%d字)",
		countVals(c), len(c.Packs), len(c.SystemPrompt))
	writeOK(w, a.buildPromptsView())
}

// handleAdminPromptsRollback POST /api/v1/admin/prompts/rollback {file}
// 备份可能是旧覆盖式格式(迁移期产生) → 先迁移为全量格式再落盘。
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
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		writeFail(w, http.StatusBadRequest, "备份内容不是合法 JSON")
		return
	}
	if _, old := probe["values"]; old {
		// 旧格式备份: 迁移(内部会备份当前文件并写回全量格式)
		if err := a.savePrompts(a.migrateOldPromptsNoWrite(raw)); err != nil {
			writeFail(w, http.StatusInternalServerError, "写入失败: "+err.Error())
			return
		}
		a.logf("prompts.json 已回滚到 %s(旧格式, 已迁移为全量)", body.File)
		writeOK(w, a.buildPromptsView())
		return
	}
	var c promptsConf
	if err := json.Unmarshal(raw, &c); err != nil || len(c.Dimensions) == 0 {
		writeFail(w, http.StatusBadRequest, "备份内容不是有效的全量 prompts.json")
		return
	}
	if err := a.savePrompts(c); err != nil { // save 内部会先备份当前(再覆盖不丢)
		writeFail(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	a.logf("prompts.json 已回滚到 %s", body.File)
	writeOK(w, a.buildPromptsView())
}
