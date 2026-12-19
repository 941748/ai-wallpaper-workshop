// Package taxonomy 定义 5 维偏好属性的类型与常量。
// 词条/风格包数据的唯一真源在服务端 prompts.json(种子 prompts_default.json 由 go:embed 打入,
// 供云服务兜底恢复与测试使用); 本包保留类型、维度 ID 常量、权重迁移与查表辅助;
// 客户端生产代码只持有标签(id/name), 不依赖种子。
package taxonomy

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed prompts_default.json
var seedBytes []byte

// FilePrompts prompts.json / prompts_default.json 的全量真源格式(两文件同构, 单一格式)。
type FilePrompts struct {
	SystemPrompt string    `json:"system_prompt,omitempty"`
	Dimensions   []FileDim `json:"dimensions"`
	Packs        []Pack    `json:"packs,omitempty"`
}

// FileDim 一个维度及其词条。
type FileDim struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Values []FileVal `json:"values"`
}

// FileVal 单词条: 方向词为给 LLM 的参考全文; Free=豁免一图一包过滤(新增词条默认开)。
type FileVal struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Prompt   string `json:"prompt"`
	Fallback string `json:"fallback,omitempty"`
	Free     bool   `json:"free,omitempty"`
}

// Dict 文件 → 运行时词典([]Dimension, 保序)。
func (f FilePrompts) Dict() []Dimension {
	out := make([]Dimension, 0, len(f.Dimensions))
	for _, d := range f.Dimensions {
		nd := Dimension{ID: d.ID, NameCN: d.Name}
		for _, v := range d.Values {
			nd.Values = append(nd.Values, Value{ID: v.ID, NameCN: v.Name, Prompt: v.Prompt, Fallback: v.Fallback, Free: v.Free})
		}
		out = append(out, nd)
	}
	return out
}

var (
	seedOnce sync.Once
	seedFile FilePrompts
)

// Seed 解析内嵌种子(单次缓存, 解析失败 panic——种子随二进制发布, 构建期即应保证合法)。
func Seed() FilePrompts {
	seedOnce.Do(func() {
		if err := json.Unmarshal(seedBytes, &seedFile); err != nil {
			panic("taxonomy: prompts_default.json 解析失败: " + err.Error())
		}
	})
	return seedFile
}

// Value 一个属性值。词条数据唯一真源 = 服务端 prompts.json(种子 prompts_default.json),
// 客户端只拿标签(id/name/free), 方向词只在服务端喂给 LLM。
type Value struct {
	ID       string // 英文键(画像与组合引用)
	NameCN   string // 中文名(界面展示)
	Prompt   string // 方向词: 给 LLM 的参考全文(自由多行格式, 方向句+素材由管理员合并维护)
	Fallback string // 回退精简词: LLM 超时/失败时直接发给出图机的短语(管理面板可编辑; 留空取方向词首行)
	Free     bool   // 豁免一图一包过滤(管理面板新增词条默认开; 种子词条为 false, 保持既有九包采样语义)
}

// Dimension 一个偏好维度。
type Dimension struct {
	ID     string // style | subject | palette | mood | composition
	NameCN string
	Values []Value
}

// DimStyle / DimSubject / ... 维度 ID 常量。
const (
	DimStyle       = "style"
	DimSubject     = "subject"
	DimPalette     = "palette"
	DimMood        = "mood"
	DimComposition = "composition"
)

// BaseNegative 通用负面提示词。
const BaseNegative = "lowres, blurry, jpeg artifacts, watermark, text, signature, " +
	"deformed, disfigured, out of frame, worst quality, low quality, " +
	"plastic skin, oversaturated, deformed hands, extra fingers, fused fingers, mutated hands, " +
	"deformed arms, deformed legs, malformed limbs, extra limbs, bad anatomy"

// QualitySuffix 正向提示词质量后缀。
const QualitySuffix = "high detail, sharp focus, professional composition, 4k wallpaper"

// DefaultPackName 全新用户默认风格包(避免空白起步, 可再自行调整或清空)。
// 双端首装共用: PC FirstRunSetup 显式落盘; 服务端注册时写入画像快照(安卓无本地画像靠它下发)。
const DefaultPackName = "治愈日常"

// Pack 风格包(prompts.json packs 段): 单值骨架(风格/题材/色调/情绪各 1, 构图 1~3, 2026-11-27 定稿)——
// 包只给最小基线, 细节维度由用户在 5 维问卷自己微调扩充;
// 出图按包整体采样(一图一包), 绝不跨包拆混关键词。
type Pack struct {
	Name        string   `json:"name"` // 界面按钮文案
	Style       []string `json:"style"`
	Subject     []string `json:"subject"`
	Palette     []string `json:"palette"`
	Mood        []string `json:"mood"`
	Composition []string `json:"composition"` // 构图 1~3, 由题材反推镜头/场景
}

// Values 返回该包在指定维度的值 ID 列表; 未知维度返回 nil。
func (p Pack) Values(dimID string) []string {
	switch dimID {
	case DimStyle:
		return p.Style
	case DimSubject:
		return p.Subject
	case DimPalette:
		return p.Palette
	case DimMood:
		return p.Mood
	case DimComposition:
		return p.Composition
	}
	return nil
}

// MigrateWeights 画像权重键归位迁移(2026-11-27 方案一维度归位):
// 赛博朋克/蒸汽朋克 风格→题材, 电影级打光 色调→构图。
// 旧键存在时搬到新键(新键不可能先存在——挪维前该值不在目标维), 删旧键; 幂等可重入。
// Disliked 存的是提示词片段、Packs 存包名, 均不涉及键位, 无需迁移。
// 调用方: PC config.LoadProfile / 服务端 store.LoadProfileSnapshot。
func MigrateWeights(w map[string]float64) {
	if w == nil {
		return
	}
	moves := [][2]string{
		{"style/cyberpunk", "subject/cyberpunk"},
		{"style/steampunk", "subject/steampunk"},
		{"palette/cinematic", "composition/cinematic"},
	}
	for _, m := range moves {
		if v, ok := w[m[0]]; ok {
			if _, exists := w[m[1]]; !exists {
				w[m[1]] = v
			}
			delete(w, m[0])
		}
	}
}

// ValueOfIn 在给定词典中查维度值(dict=服务端运行时合成词典; nil 回退内置)。
func ValueOfIn(dict []Dimension, dimID, valID string) *Value {
	for i := range dict {
		if dict[i].ID != dimID {
			continue
		}
		for j := range dict[i].Values {
			if dict[i].Values[j].ID == valID {
				return &dict[i].Values[j]
			}
		}
		return nil
	}
	return nil
}

// NameCNIn 在给定词典中查 "维度-值" 中文描述(dict=nil 回退内置; 查不到回退原键)。
func NameCNIn(dict []Dimension, dimID, valID string) string {
	for i := range dict {
		if dict[i].ID != dimID {
			continue
		}
		for _, v := range dict[i].Values {
			if v.ID == valID {
				return dict[i].NameCN + "-" + v.NameCN
			}
		}
		return valID
	}
	return valID
}
