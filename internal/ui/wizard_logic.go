package ui

// 设置页问卷/风格包的纯决策逻辑(不依赖 walk 窗口): 问卷三态换算、风格包预设、
// 勾选统计与摘要、回显文案、相位分配等。抽离便于单元测试(见 wizard_test.go)。

import (
	"hash/fnv"
	"sort"
	"strings"

	"wallpaper/internal/config"
	"wallpaper/internal/prompt"
	"wallpaper/internal/survey"
	"wallpaper/internal/taxonomy"
)

// attitudeOfWeight 按画像权重反推问卷三态(与落盘阈值一致: ≥0.6 喜欢 / ≤0.25 讨厌)。
func attitudeOfWeight(wgt float64) survey.Attitude {
	switch {
	case wgt >= 0.6:
		return survey.Like
	case wgt <= 0.25:
		return survey.Dislike
	default:
		return survey.Neutral
	}
}

// answersFromProfile 从画像反推全部维度的问卷勾选状态(五维三态; dict=词典缓存标签)。
func answersFromProfile(profile *config.Profile, dict []taxonomy.Dimension) map[string]survey.Attitude {
	answers := make(map[string]survey.Attitude)
	for _, d := range dict {
		for _, v := range d.Values {
			answers[config.Key(d.ID, v.ID)] = attitudeOfWeight(profile.Get(d.ID, v.ID))
		}
	}
	return answers
}

// defaultPackName 全新用户默认选中的风格包(单值来源: taxonomy.DefaultPackName)。
const defaultPackName = taxonomy.DefaultPackName

// packRowLabel 风格包行的标签文案(设置页共用, 宽度按此文测量锁定;
// 文案刻意短——长文案会在窄窗口折行, 语义已由汇总条/提示行承载)。
const packRowLabel = "风格包:"

// initSelectedPacks 初始选中风格包:
//   - 用户显式选择(profile.Packs 非 nil, 含显式清空)直接采用;
//   - 旧档(packs 字段为 nil)按画像权重推断最匹配的包(运行时推断, 不改写用户数据);
//   - 全新用户(无选择且零喜欢)预选默认包。
func initSelectedPacks(profile *config.Profile, packs []taxonomy.Pack) map[string]bool {
	sel := map[string]bool{}
	if profile == nil {
		sel[defaultPackName] = true
		return sel
	}
	if profile.Packs != nil {
		// 词典为空(断网无缓存)时原样保留包名, 不因缺词典丢选择
		if len(packs) == 0 {
			for _, n := range profile.Packs {
				sel[n] = true
			}
			return sel
		}
		for _, n := range profile.Packs {
			for _, p := range packs {
				if p.Name == n {
					sel[n] = true
					break
				}
			}
		}
		return sel
	}
	if profileHasLikes(profile) > 0 {
		for _, n := range prompt.InferPacks(profile, packs) {
			sel[n] = true
		}
		return sel
	}
	sel[defaultPackName] = true
	return sel
}

// profileHasLikes 统计画像权重中达到明确偏好阈值的项数(直接扫权重键, 不依赖词典)。
func profileHasLikes(profile *config.Profile) int {
	n := 0
	for _, w := range profile.Weights {
		if w >= prompt.HighPref {
			n++
		}
	}
	return n
}

// likesInProfile 按词典逐值统计明确偏好项数(dict 可空=按权重键近似)。
func likesInProfile(profile *config.Profile, dict []taxonomy.Dimension) int {
	if len(dict) == 0 {
		return profileHasLikes(profile)
	}
	n := 0
	for _, d := range dict {
		for _, v := range d.Values {
			if profile.Get(d.ID, v.ID) >= prompt.HighPref {
				n++
			}
		}
	}
	return n
}

// selectedPackNames 按词典包顺序返回选中包名; 词典里没有的选中名原样追加(未知包不丢)。
// 恒非 nil(落盘后引擎按显式选择执行, 不再推断)。
func selectedPackNames(sel map[string]bool, packs []taxonomy.Pack) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range packs {
		if sel[p.Name] {
			out = append(out, p.Name)
			seen[p.Name] = true
		}
	}
	var rest []string
	for n := range sel {
		if !seen[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// packSelEqual 判断两组选中包是否一致(避免重复落盘/重复信号)。
func packSelEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// copyPackSel 深拷贝选中包快照。
func copyPackSel(sel map[string]bool) map[string]bool {
	out := make(map[string]bool, len(sel))
	for k, v := range sel {
		out[k] = v
	}
	return out
}

// packSummaryNames 按给定顺序拼包摘要(名字列表可含本地词典没有的包名)。
func packSummaryNames(names []string) string {
	if len(names) == 0 {
		return "风格包: 未选(按喜好自由组合)"
	}
	return "风格包: " + strings.Join(names, " + ")
}

// profilePackNames 画像选中包的原名列表(nil 画像=默认包; Packs=nil 按喜好推断)。
// 不按本地词典过滤 —— 包名以服务端字典为准, 未知包名要原样往返展示与落盘。
func profilePackNames(profile *config.Profile, packs []taxonomy.Pack) []string {
	if profile == nil {
		return []string{defaultPackName}
	}
	if profile.Packs != nil {
		return append([]string{}, profile.Packs...)
	}
	return prompt.InferPacks(profile, packs)
}

// surveyLikesIn 统计勾选为"喜欢"的项数。
func surveyLikesIn(answers map[string]survey.Attitude) int {
	n := 0
	for _, a := range answers {
		if a == survey.Like {
			n++
		}
	}
	return n
}

// surveyDislikesIn 统计勾选为"讨厌"的项数。
func surveyDislikesIn(answers map[string]survey.Attitude) int {
	n := 0
	for _, a := range answers {
		if a == survey.Dislike {
			n++
		}
	}
	return n
}

// focusSummary 每维取前 2 个喜欢项组成"重点出图"摘要(最多 6 项); 无喜欢项则返回空串。
func focusSummary(answers map[string]survey.Attitude, dict []taxonomy.Dimension) string {
	var parts []string
	for _, d := range dict {
		n := 0
		for _, v := range d.Values {
			if answers[config.Key(d.ID, v.ID)] == survey.Like {
				parts = append(parts, v.NameCN)
				n++
				if n >= 2 {
					break
				}
			}
		}
	}
	if len(parts) > 6 {
		parts = parts[:6]
	}
	if len(parts) == 0 {
		return ""
	}
	return "  将重点出图: " + strings.Join(parts, " · ")
}

// surveyRecapNames 完成页回显所选风格包与偏好(按维度分组); 无包且无喜欢项则只回包状态。
// 包行按 selNames 原样回显(可含本地词典没有的包名)。
func surveyRecapNames(answers map[string]survey.Attitude, selNames []string, dict []taxonomy.Dimension) string {
	var groups []string
	for _, d := range dict {
		var names []string
		for _, v := range d.Values {
			if answers[config.Key(d.ID, v.ID)] == survey.Like {
				names = append(names, v.NameCN)
			}
		}
		if len(names) > 0 {
			groups = append(groups, d.NameCN+": "+strings.Join(names, " · "))
		}
	}
	lines := []string{packSummaryNames(selNames)}
	if len(groups) > 0 {
		lines = append(lines, "额外微调", strings.Join(groups, "\n"))
	}
	return strings.Join(lines, "\n")
}

// surveyEqual 判断两份勾选状态是否完全一致(用于避免重复落盘/重复信号)。
func surveyEqual(a, b map[string]survey.Attitude) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// cloneSurvey 深拷贝勾选状态快照。
func cloneSurvey(m map[string]survey.Attitude) map[string]survey.Attitude {
	out := make(map[string]survey.Attitude, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// phaseFromUser 按用户 ID 稳定分配 0-59 分钟相位(错峰调度, 避免整点集中出图)。
func phaseFromUser(userID string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(userID))
	return int(h.Sum64() % 60)
}

// maxInt 返回两整数较大者。
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
