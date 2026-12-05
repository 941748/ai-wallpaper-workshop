// 提示词外置配置(dataDir/prompts.json): 全量真源格式, 与内嵌种子 taxonomy/prompts_default.json 同构。
// 2026-12-03 架构定稿(负责人): 词条/风格包/系统提示词唯一真源=本文件, 管理面板直接编辑,
// 优化给 MiMo 的文本零编译零部署; Go 代码不再硬编码词典。
// 读取语义: 文件缺失/损坏 → 回退内嵌种子(taxonomy.Seed); 旧覆盖式格式(values/removed)
// 首次加载自动迁移为全量格式(先备份原文件, 幂等)。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"wallpaper/internal/taxonomy"
)

// promptsConf 即 taxonomy.FilePrompts(全量真源文件结构, 别名保持调用点可读)。
type promptsConf = taxonomy.FilePrompts

// oldPromptsFile 旧覆盖式格式(2026-11-30~12-03): values=按词条覆盖, removed=软删。
type oldPromptsFile struct {
	SystemPrompt string            `json:"system_prompt"`
	Values       map[string]oldVal `json:"values"`
	Removed      []string          `json:"removed"`
}

// oldVal 旧单词条覆盖字段(Menu 与 Prompt 分列, 语义=有值即覆盖内置)。
type oldVal struct {
	Prompt string  `json:"prompt"`
	Menu   *string `json:"menu"`
	Dim    string  `json:"dim"`
	Name   string  `json:"name"`
}

// loadPrompts 读 prompts.json(热读, 按请求)。旧格式自动迁移; 缺失/损坏回退种子。
func (a *API) loadPrompts() promptsConf {
	path := filepath.Join(a.dataDir, "prompts.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return taxonomy.Seed()
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		a.logf("prompts.json 解析失败, 回退种子词典: %v", err)
		return taxonomy.Seed()
	}
	_, hasValues := probe["values"]
	_, hasDims := probe["dimensions"]
	if hasValues || !hasDims {
		return a.migrateOldPrompts(raw)
	}
	var c promptsConf
	if err := json.Unmarshal(raw, &c); err != nil || len(c.Dimensions) == 0 {
		a.logf("prompts.json 无效(空词典), 回退种子词典: %v", err)
		return taxonomy.Seed()
	}
	return c
}

// migrateOldPrompts 旧覆盖式 → 全量真源并写回(幂等: 写回后即新格式; 失败仅记日志)。
func (a *API) migrateOldPrompts(raw []byte) promptsConf {
	out := a.migrateOldPromptsNoWrite(raw)
	if err := a.savePrompts(out); err != nil {
		a.logf("prompts.json 迁移写回失败(内存结果仍生效): %v", err)
	} else {
		a.logf("prompts.json 已迁移为全量真源格式(词条%d 包%d)", countVals(out), len(out.Packs))
	}
	return out
}

// migrateOldPromptsNoWrite 纯转换不落盘(回滚路径复用: 转换后由调用方决定写盘)。
func (a *API) migrateOldPromptsNoWrite(raw []byte) promptsConf {
	var old oldPromptsFile
	if err := json.Unmarshal(raw, &old); err != nil {
		a.logf("prompts.json 旧格式解析失败, 回退种子词典: %v", err)
		return taxonomy.Seed()
	}
	// 过期内置系统词清洗: 含旧第9条(素材库)或已删词组 soft flawless skin 的 system_prompt
	// 视为旧内置副本(含其改写变体), 清空回种子终稿; 真正的自定义文本不含这些标记, 原样保留。
	if strings.Contains(old.SystemPrompt, "题材词条若提供素材库") ||
		strings.Contains(old.SystemPrompt, "soft flawless skin") {
		old.SystemPrompt = ""
	}
	seed := taxonomy.Seed()
	removed := map[string]bool{}
	for _, id := range old.Removed {
		removed[id] = true
	}
	out := promptsConf{SystemPrompt: old.SystemPrompt, Packs: append([]taxonomy.Pack(nil), seed.Packs...)}
	seedIdx := map[string]bool{} // 种子词条 ID(区分覆盖与新增)
	for _, d := range seed.Dimensions {
		nd := taxonomy.FileDim{ID: d.ID, Name: d.Name}
		for _, v := range d.Values {
			seedIdx[v.ID] = true
			if removed[v.ID] {
				continue
			}
			prompt, name := v.Prompt, v.Name
			if ov, has := old.Values[v.ID]; has {
				dir, menu := splitSeedPrompt(v.Prompt)
				if ov.Prompt != "" {
					dir = ov.Prompt
				}
				if ov.Menu != nil {
					menu = *ov.Menu
				}
				prompt = joinDirMenu(dir, menu)
				if ov.Name != "" {
					name = ov.Name
				}
			}
			nd.Values = append(nd.Values, taxonomy.FileVal{ID: v.ID, Name: name, Prompt: prompt})
		}
		out.Dimensions = append(out.Dimensions, nd)
	}
	// 旧格式新增词条(不在种子): 按维度归入, 组内按 ID 排序(确定性, 与旧合成语义一致)
	added := map[string][]string{} // dimID -> valueIDs
	for id := range old.Values {
		if seedIdx[id] || removed[id] {
			continue
		}
		ov := old.Values[id]
		if ov.Dim == "" {
			continue
		}
		added[ov.Dim] = append(added[ov.Dim], id)
	}
	for i := range out.Dimensions {
		ids := added[out.Dimensions[i].ID]
		if len(ids) == 0 {
			continue
		}
		sort.Strings(ids)
		for _, id := range ids {
			ov := old.Values[id]
			out.Dimensions[i].Values = append(out.Dimensions[i].Values, taxonomy.FileVal{
				ID: id, Name: ov.Name,
				Prompt: joinDirMenu(ov.Prompt, deref(ov.Menu)),
				Free:   true, // 旧"外置新增"= 豁免包过滤(方案B), 迁移保留语义
			})
		}
	}
	return out
}

// splitSeedPrompt 种子方向词按首个换行拆(方向句 / 素材段; 无换行=纯方向句)。
func splitSeedPrompt(p string) (dir, menu string) {
	if i := strings.Index(p, "\n"); i >= 0 {
		return p[:i], p[i+1:]
	}
	return p, ""
}

// joinDirMenu 方向句与素材段合并为单字段方向词。
func joinDirMenu(dir, menu string) string {
	dir, menu = strings.TrimSpace(dir), strings.TrimSpace(menu)
	switch {
	case dir == "":
		return menu
	case menu == "":
		return dir
	}
	return dir + "\n" + menu
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func countVals(c promptsConf) int {
	n := 0
	for _, d := range c.Dimensions {
		n += len(d.Values)
	}
	return n
}

// systemPromptText 当前生效系统提示词: 文件自定义优先, 否则种子默认(负责人终稿)。
func systemPromptText(c promptsConf) string {
	if c.SystemPrompt != "" {
		return c.SystemPrompt
	}
	return taxonomy.Seed().SystemPrompt
}

// promptsConfStatus 看板状态摘要。
func (a *API) promptsConfStatus() string {
	pc := a.loadPrompts()
	sys := "系统词默认"
	if pc.SystemPrompt != "" && pc.SystemPrompt != taxonomy.Seed().SystemPrompt {
		sys = "系统词自定义"
	}
	return sys + " · 词条" + strconv.Itoa(countVals(pc)) + " · 包" + strconv.Itoa(len(pc.Packs))
}
