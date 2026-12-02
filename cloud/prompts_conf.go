// 提示词外置配置(dataDir/prompts.json): 系统提示词与词条 Prompt/Menu 热更新。
// 2026-11-30 负责人拍板"提示词放配置文件, 不用重复编译"——按请求读文件,
// 上传即生效(免编译免重启, 与 manifest 同模式); 文件缺失/解析失败回退编译内置值。
// 2026-12-01 升级为运行时词典源: values 支持新增词条(带 dim/name), removed 软删;
// dict() 合成 = 内置 − removed + 新增 + 覆盖, 出图/下发/看板三链路统一消费。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"wallpaper/internal/taxonomy"
)

// promptsConf prompts.json 结构。覆盖语义: 字段有值即覆盖内置, 缺失回退。
type promptsConf struct {
	SystemPrompt string                        `json:"system_prompt,omitempty"`
	Values       map[string]promptValueOverride `json:"values,omitempty"`
	Removed      []string                      `json:"removed,omitempty"`
}

// promptValueOverride 单词条覆盖或新增(key=词条 value ID, 跨维唯一)。
// 已有 ID: 覆盖 prompt/menu/name; 不存在于内置的 ID: 按 Dim+Name 新增词条。
// Menu 用指针: nil=不覆盖内置, 空串=显式清空素材库。
type promptValueOverride struct {
	Prompt string  `json:"prompt,omitempty"`
	Menu   *string `json:"menu,omitempty"`
	Dim    string  `json:"dim,omitempty"`  // 新增词条: 所属维度(style/subject/palette/mood/composition)
	Name   string  `json:"name,omitempty"` // 新增词条: 中文名
}

// loadPrompts 读取 prompts.json; 文件缺失或解析失败返回零值(全量回退内置)。
func (a *API) loadPrompts() promptsConf {
	var c promptsConf
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "prompts.json"))
	if err != nil {
		return c
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		a.logf("prompts.json 解析失败, 回退内置提示词: %v", err)
		return promptsConf{}
	}
	return c
}

// dict 合成运行时词典: 内置 − removed + 新增 + 覆盖。
// 返回值为新切片(不共享内置底层数组), 调用方可安全持有;
// 确定性: 新增词条按 ID 排序追加, 避免 map 遍历乱序导致每次出图词典顺序漂移。
func (pc promptsConf) dict() []taxonomy.Dimension {
	removed := make(map[string]bool, len(pc.Removed))
	for _, id := range pc.Removed {
		removed[id] = true
	}
	// 内置 ID 索引: values 里存在但内置没有的即新增词条
	builtin := map[string]bool{}
	for _, d := range taxonomy.Dimensions {
		for _, v := range d.Values {
			builtin[v.ID] = true
		}
	}
	// 新增词条按维度分组, 组内按 ID 排序(确定性)
	added := map[string][]string{} // dimID -> valueIDs
	for id, ov := range pc.Values {
		if builtin[id] || removed[id] || ov.Dim == "" {
			continue
		}
		added[ov.Dim] = append(added[ov.Dim], id)
	}

	out := make([]taxonomy.Dimension, 0, len(taxonomy.Dimensions))
	for _, d := range taxonomy.Dimensions {
		nd := taxonomy.Dimension{ID: d.ID, NameCN: d.NameCN}
		for _, v := range d.Values {
			if removed[v.ID] {
				continue
			}
			if ov, ok := pc.Values[v.ID]; ok {
				if ov.Prompt != "" {
					v.Prompt = ov.Prompt
				}
				if ov.Menu != nil {
					v.Menu = *ov.Menu
				}
				if ov.Name != "" {
					v.NameCN = ov.Name
				}
			}
			nd.Values = append(nd.Values, v)
		}
		if ids := added[d.ID]; len(ids) > 0 {
			sort.Strings(ids)
			for _, id := range ids {
				ov := pc.Values[id]
				nd.Values = append(nd.Values, taxonomy.Value{
					ID: id, NameCN: ov.Name, Prompt: ov.Prompt,
					Menu: strDeref(ov.Menu),
				})
			}
		}
		out = append(out, nd)
	}
	return out
}

func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// promptsConfStatus 外置配置活状态摘要(看板/核验用): "系统词外置 · 词条N(删M)" / "内置"。
func (a *API) promptsConfStatus() string {
	pc := a.loadPrompts()
	if pc.SystemPrompt == "" && len(pc.Values) == 0 && len(pc.Removed) == 0 {
		return "内置"
	}
	sys := "系统词内置"
	if pc.SystemPrompt != "" {
		sys = "系统词外置"
	}
	dict := pc.dict()
	n := 0
	for _, d := range dict {
		n += len(d.Values)
	}
	s := sys + " · 词条" + strconv.Itoa(n)
	if len(pc.Removed) > 0 {
		s += "(删" + strconv.Itoa(len(pc.Removed)) + ")"
	}
	return s
}
