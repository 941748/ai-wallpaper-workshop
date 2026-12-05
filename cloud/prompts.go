package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"wallpaper/internal/almanac"
	"wallpaper/internal/config"
	"wallpaper/internal/prompt"
	"wallpaper/internal/taxonomy"
)

// nextReq 客户端请求本轮提示词。
type nextReq struct {
	ProfileVersion int                `json:"profile_version"`
	Profile        map[string]float64 `json:"profile"`
	Disliked       []string           `json:"disliked"`
	CustomKeywords []string           `json:"custom_keywords"`
	Packs          []string           `json:"packs"` // 选中的风格包名(一图一包; 缺省按权重推断)
	RecentRounds   []roundItem        `json:"recent_rounds"`
	PendingSignals []signalItem       `json:"pending_signals"`
	ScreenW        int                `json:"screen_w"`
	ScreenH        int                `json:"screen_h"`
	DeviceID       string             `json:"device_id"` // 可选: 设备标识(安卓必带/新 PC 带), 旧客户端不带则忽略
	ForceShake     bool               `json:"force_shake"`
	DisableContext bool               `json:"disable_context"`
}

type roundItem struct {
	At     time.Time         `json:"at"`
	Combo  map[string]string `json:"combo"`
	Source string            `json:"source"`
}

type signalItem struct {
	ID     string         `json:"id"`
	At     time.Time      `json:"at"`
	Type   string         `json:"type"`
	Detail string         `json:"detail"`
	Extra  map[string]any `json:"extra"`
}

// nextResp 云端决策结果(提示词 + 尺寸 + 工作流)。
type nextResp struct {
	Positive   string            `json:"positive"`
	Negative   string            `json:"negative"`
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	WorkflowID string            `json:"workflow_id"`
	Combo      map[string]string `json:"combo,omitempty"`
	Seed       int64             `json:"seed"`
	Reason     string            `json:"reason"`
	Source     string            `json:"source"` // llm | local
}

// decidePrompt 生成本轮决策: 五维组合由本地引擎按画像确定(风格/内容严格跟随偏好),
// LLM 仅负责把组合润色为自然语言画面描述(可融入语境, 不得改动组合); 失败回退本地拼装。
func (a *API) decidePrompt(ctx context.Context, userID string, req nextReq) nextResp {
	wf := a.reg.Resolve("")
	pc := a.loadPrompts() // prompts.json 热读: 改文件即生效, 免编译免重启
	dict := pc.Dict()     // 运行时词典单次合成(内置−删+增+覆盖), 采样/组装/LLM 参考共用
	spec := localCompose(req, dict, pc.Packs)
	// P5: 下单尺寸=设备物理屏(全链路物理口径); 渲染限宽由出图机按自身 max_side 自算
	// (8GB 显存=2048, 更大显存放开直出物理)并放大回物理再交付。屏缺失(0)时回 0, 客户端回退本地兜底尺寸。
	resp := nextResp{
		Positive: spec.Positive, Negative: spec.Negative,
		Width: req.ScreenW, Height: req.ScreenH, WorkflowID: wf.ID,
		Combo: spec.Combo, Seed: spec.Seed,
		Reason: "本地引擎(画像加权采样)", Source: "local",
	}
	if a.llm.Enabled() {
		system := a.systemPrompt(pc)
		user := a.userPrompt(userID, req, spec.Combo, dict)
		start := time.Now()
		content, err := a.llm.ChatJSON(ctx, system, user)
		if err == nil {
			if pos, reason, ok := parsePolish(content); ok {
				resp.Positive = pos
				if reason != "" {
					resp.Reason = reason
				}
				resp.Source = "llm"
				a.logf("LLM 文案成功(耗时 %dms) (user=%s)", time.Since(start).Milliseconds(), userID)
				return resp
			}
			a.logf("LLM 文案校验失败, 回退本地拼装 (user=%s, out=%s)", userID, snippet(content, 300))
		} else {
			a.logf("LLM 调用失败(耗时 %dms, ctxErr=%v): %v (user=%s)",
				time.Since(start).Milliseconds(), ctx.Err(), err, userID)
		}
	}
	return resp
}

// snippet 截断字符串用于日志(rune 安全)。
func snippet(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// parsePolish 解析并校验 LLM 文案输出: 仅取 positive(画面描述)与 reason;
// 兼容 markdown 包裹与多余字段; positive 缺失视为无效。
func parsePolish(content string) (string, string, bool) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(extractJSON(content)), &raw); err != nil {
		return "", "", false
	}
	pos := strings.TrimSpace(strOf(raw["positive"]))
	if pos == "" {
		return "", "", false
	}
	if len(pos) > 1200 {
		pos = pos[:1200]
	}
	return pos, strOf(raw["reason"]), true
}

// strOf 宽容取字符串(非字符串返回空)。
func strOf(v any) string {
	s, _ := v.(string)
	return s
}

// extractJSON 容错提取 JSON(LLM 偶尔包 markdown 代码块)。
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "{"); i >= 0 {
		if j := strings.LastIndex(s, "}"); j > i {
			return s[i : j+1]
		}
	}
	return s
}

// localCompose 本地引擎(与客户端一致的加权采样/去重规则; 组合由画像确定, 也是兜底文案的拼装器)。
// 风格包走"一图一包"采样, 与客户端引擎同规则。dict/packs 来自 prompts.json 全量真源。
func localCompose(req nextReq, dict []taxonomy.Dimension, packs []taxonomy.Pack) prompt.Spec {
	p := config.NewProfile()
	p.Weights = map[string]float64{}
	for k, v := range req.Profile {
		p.Weights[k] = v
	}
	p.Disliked = req.Disliked
	p.Packs = req.Packs
	var hist []prompt.HistoryEntry
	for _, r := range req.RecentRounds {
		hist = append(hist, prompt.HistoryEntry{At: r.At, Combo: r.Combo, Source: r.Source})
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	return prompt.Compose(p, rng, prompt.Options{ForceShake: req.ForceShake, History: hist,
		CustomKeywords: req.CustomKeywords, Dict: dict, Packs: packs})
}

// signalDesc 将漂移事件转为供 LLM 理解的描述; 评价类事件附带画面组合。
// dict=运行时词典(nil 回退内置), 供新词条/改名词条显示中文名。
func signalDesc(typ string, extra map[string]any, dict []taxonomy.Dimension) string {
	if typ == "liked" || typ == "disliked" {
		if combo := anyCombo(extra); len(combo) > 0 {
			if typ == "liked" {
				return "liked(用户点了喜欢: " + comboDesc(combo, dict) + ")"
			}
			return "disliked(用户点了不喜欢: " + comboDesc(combo, dict) + ")"
		}
	}
	return typ
}

// contextHints 构建"近期节日节气"语境条目(关闭开关或无事件时返回 nil)。
func contextHints(now time.Time, disable bool) []string {
	if disable {
		return nil
	}
	evs := almanac.Within(now, 3)
	if len(evs) == 0 {
		return nil
	}
	out := make([]string, 0, len(evs))
	for _, e := range evs {
		line := e.Date.Format("01-02") + " " + e.Name + ": " + e.Scene
		if e.Sensitive {
			line += "(庄重含蓄, 提醒非庆祝)"
		}
		out = append(out, line)
	}
	return out
}

// anyCombo 从事件 Extra 中提取五维组合(JSON 反序列化后为 map[string]any)。
func anyCombo(extra map[string]any) map[string]string {
	if extra == nil {
		return nil
	}
	m, ok := extra["combo"].(map[string]any)
	if !ok {
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// ---------- LLM 提示词 ----------

// systemPrompt 生成者角色: 组合已定, 只写画面; 矛盾/违和组合可在不偏离偏好的前提下自行取舍发挥。
// 人物不强加; 女性人物走"精致美女"标准, 性感走含蓄路线, 底线是衣着得体(2026-11-08 定稿)。
// systemPrompt 系统提示词: prompts.json 的 system_prompt 有值即热覆盖, 否则用种子默认(负责人终稿)。
func (a *API) systemPrompt(pc promptsConf) string {
	return systemPromptText(pc)
}

// userPrompt 构造润色请求: 已定组合(中文 + 各维方向词全文)、点踩清单与语境(最近/漂移/节日/自定义词)。
// dict=运行时词典(词条方向词=给 MiMo 的参考全文, 自由多行格式)。
func (a *API) userPrompt(userID string, req nextReq, combo map[string]string, dict []taxonomy.Dimension) string {
	var refs []string
	for _, d := range dict {
		v := taxonomy.ValueOfIn(dict, d.ID, combo[d.ID])
		if v == nil {
			continue
		}
		// 方向词全文直接给 MiMo(2026-12-03 架构: 素材库并入方向词, 单字段自由格式)
		refs = append(refs, d.ID+"("+v.NameCN+"): "+v.Prompt)
	}

	// 最近壁纸记录: 优先服务端 prompt_records(combo+画面描述摘要), 供 LLM 做画面级去重
	// (2026-11-27 负责人拍板方案1: 单值骨架组合恒定, 只喂标签会文案雷同); 服务端无记录
	// (新用户)时退回客户端上送的组合标签。
	var recent []string
	if recs, err := a.st.RecentPrompts(userID, 10); err == nil {
		for _, rec := range recs {
			if len(recent) >= 10 {
				break
			}
			var c map[string]string
			if rec.Combo != "" {
				_ = json.Unmarshal([]byte(rec.Combo), &c)
			}
			entry := comboDesc(c, dict)
			if pos := strings.TrimSpace(rec.Positive); pos != "" {
				entry += " / 画面: " + snippet(pos, 160)
			}
			recent = append(recent, entry)
		}
	}
	if len(recent) == 0 {
		for _, r := range req.RecentRounds {
			if len(recent) >= 10 {
				break
			}
			recent = append(recent, comboDesc(r.Combo, dict))
		}
	}

	var sigs []string
	for _, s := range req.PendingSignals {
		sigs = append(sigs, signalDesc(s.Type, s.Extra, dict))
	}
	if len(sigs) == 0 {
		if evs, err := a.st.RecentSignals(userID, time.Now().AddDate(0, 0, -7), 20); err == nil {
			for _, e := range evs {
				sigs = append(sigs, e.Type)
			}
		}
	}
	if len(sigs) == 0 {
		sigs = append(sigs, "(近一周无漂移事件)")
	}

	// 点踩清单(负责人 2026-12-03): 传给 MiMo 让正向输出避开; "dim/val" 键查词典,
	// 标签已弃用(词典查不到)忽略不发; 存量纯文本片段原样带给 LLM 理解。
	var dis []string
	for _, e := range req.Disliked {
		if dim, val, ok := strings.Cut(e, "/"); ok {
			v := taxonomy.ValueOfIn(dict, dim, val)
			if v == nil {
				continue
			}
			dir, _ := splitSeedPrompt(v.Prompt)
			if len(dir) > 160 {
				dir = dir[:160]
			}
			dis = append(dis, v.NameCN+"("+dir+")")
			continue
		}
		dis = append(dis, e)
	}

	body := map[string]any{
		"组合":        comboDesc(combo, dict),
		"方向词":       refs,
		"最近壁纸记录":    recent,
		"漂移事件(近一周)": sigs,
	}
	if len(dis) > 0 {
		body["点踩(画面须避开的概念)"] = dis
	}
	if len(req.CustomKeywords) > 0 {
		body["自定义偏好关键词"] = req.CustomKeywords
	}
	if hints := contextHints(time.Now(), req.DisableContext); len(hints) > 0 {
		body["近期节日节气"] = hints
	}
	b, _ := json.Marshal(body)
	return string(b)
}

// comboDesc 组合转中文描述(如 "摄影写实+猫"); dict 来自 prompts.json 全量真源。
func comboDesc(combo map[string]string, dict []taxonomy.Dimension) string {
	if len(combo) == 0 {
		return "(无记录)"
	}
	var parts []string
	for _, d := range dict {
		if v, ok := combo[d.ID]; ok && v != "" {
			parts = append(parts, taxonomy.NameCNIn(dict, d.ID, v))
		}
	}
	if len(parts) == 0 {
		return "(无记录)"
	}
	return strings.Join(parts, "+")
}

// ---------- 漂移摘要 ----------

// driftSummary 生成用户近一周漂移摘要(规则版; LLM 已用于每轮决策)。
func (a *API) driftSummary(userID string) string {
	since := time.Now().AddDate(0, 0, -7)
	rej, _ := a.st.CountSignals(userID, "style_reject", since)
	keep, _ := a.st.CountSignals(userID, "style_keep", since)
	conf, _ := a.st.CountSignals(userID, "reconfigure", since)
	rea, _ := a.st.CountSignals(userID, "reapply", since)
	var parts []string
	if rej > 0 {
		parts = append(parts, fmt.Sprintf("主动换风格 %d 次", rej))
	}
	if keep > 0 {
		parts = append(parts, fmt.Sprintf("确认满意 %d 次", keep))
	}
	if conf > 0 {
		parts = append(parts, fmt.Sprintf("重新配置 %d 次", conf))
	}
	if rea > 0 {
		parts = append(parts, fmt.Sprintf("重应用历史壁纸 %d 次", rea))
	}
	if len(parts) == 0 {
		return "近一周无明显偏好漂移"
	}
	return "近一周: " + strings.Join(parts, ", ")
}
