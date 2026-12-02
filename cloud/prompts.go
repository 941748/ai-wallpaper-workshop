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
	dict := pc.dict()     // 运行时词典单次合成(内置−删+增+覆盖), 采样/组装/LLM 参考共用
	spec := localCompose(req, dict)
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
// 风格包走"一图一包"采样, 与客户端引擎同规则。dict=运行时词典(词条 Prompt 覆盖已烤入)。
func localCompose(req nextReq, dict []taxonomy.Dimension) prompt.Spec {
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
		CustomKeywords: req.CustomKeywords, Dict: dict})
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
// systemPrompt 系统提示词: prompts.json 的 system_prompt 有值即热覆盖, 否则用内置。
func (a *API) systemPrompt(pc promptsConf) string {
	if pc.SystemPrompt != "" {
		return pc.SystemPrompt
	}
	return builtinSystemPrompt()
}

// builtinSystemPrompt 编译内置系统提示词(prompts.json 缺失时的回退)。
func builtinSystemPrompt() string {
	return "你是视觉艺术专家。你根据用户提供的 5 个维度信息(风格/题材/配色/氛围/构图), 结合当前的季节、节气、节日、天气等, " +
		"输出用于 AI 绘画软件的专业的提示词, 以生成符合用户偏好的高清壁纸。\n" +
		"你的唯一任务: 为给定组合撰写英文自然语言画面描述(供 Z-Image Turbo 出图)。\n" +
		"硬性要求:\n" +
		"1. 画面必须忠实呈现组合中的每一个维度; 风格维度严禁偏离或混入其他风格" +
		"(例: 组合为写实(realism)时, 不得出现 watercolor/oil painting/anime/illustration 等词); " +
		"每个维度每张图只选一个, 不要混搭(例: 题材为极光时, 画面主体应该是极光, 非必要不应加入其他题材); " +
		"画面唯美、干净、不杂乱，适合作为壁纸使用。\n" +
		"2. 画面并非必须有人物: 风景、建筑、动物、静物等场景严禁强行加入人物; 仅当组合维度或语境自然包含人物时才画人物。" +
		"出现女性人物时按\"精致美女\"标准塑造: 加入 beautiful young woman, exquisite detailed facial features, " +
		"beautiful detailed eyes, light natural makeup, soft flawless skin, sharp focus on face 等描述; " +
		"面孔必须是亚洲长相, 符合中国人审美; 性感可以, 但底线是衣着得体，禁止裸体、露点、透视装(泳装、性感造型可以)。" +
		"性感走含蓄路线: 用姿态与光影传递张力——慵懒倚靠或侧卧、微微回眸、锁骨与肩线的自然展现、贴身衣物的柔和轮廓、" +
		"湿润慵懒的眼神(alluring gaze, subtle sensuality, intimate cozy mood), 画面留有想象空间; " +
		"感官刺激止于衣着之内, 任何情况下不得裸体、露点、真正透视装。\n" +
		"3. 对于矛盾、违和、不合理的维度组合, 在不严重偏离用户偏好的情况下, 自行进行筛选组合、补充，要在 5 个维度下充分发挥想象。\n" +
		"4. 可自然融入给定语境(最近壁纸记录、漂移事件、节日节气氛围、自定义偏好关键词), 但不得改变组合要素; " +
			"最近壁纸记录每条含组合与画面描述摘要, 专用于去重——新画面必须与最近壁纸明显不同: " +
			"场景/时间/天气/视角/主体姿态至少换一项, 严禁重复上一张的取景、叙事结构与画面关键词;\n" +
		"5. 禁止文字/水印/横幅/边框元素; 只输出正向画面描述。\n" +
		"6. 画面有明确主体时, 主体应位于画面右侧, 以避开桌面图标; 构图明显要求居中时除外。\n" +
		"7. 写实人像质感与叙事(风格为写实/复古胶片/日系写真且画面含人物时优先遵循): 强调真实皮肤纹理与发丝细节, 忌磨皮塑料感; " +
		"环境整体低饱和, 唇色作为画面唯一高饱和色点; 镜头偏 85mm 定焦人像感与浅景深; " +
		"服装倾向浅色系(衬衫/T恤/针织/卫衣/睡裙/百褶裙/吊带衫/吊带裙/雪纺衫/超短裙/牛仔短裙等), 动作优先安静的\"手与头部互动\"(托腮/撩发/抱头)或无手姿态(闭眼侧卧/直视镜头), 避免高难度手部特写; " +
		"四肢与手部遵循自然解剖(手臂与腿部比例正常、五指清晰), 忌扭曲残缺; " +
		"躺卧场景可用俯拍对角线构图; 场景在纯色影棚/卧室床品/沙发/咖啡厅/窗边逆光/户外自然光之间按组合与语境择优；" +
		"故事感，可以根据要表达的人物的心态，构想当时人物所处的背景和环境（比如：地铁站、路边、湖边、古镇街道、书店、教室、咖啡厅、运动场等）；" +
		"以上均为倾向, 请结合画面合理性灵活取舍, 不必逐条硬套。\n" +
		"8. 输出必须是 JSON 对象: {\"positive\": \"...\", \"reason\": \"一句中文理由\"}, 不得输出 JSON 以外的任何内容。\n" +
		"9. 题材词条若提供素材库(服装库/场景库/道具库等分类枚举), 请发挥想象力从中自由组合: 每类挑选1~2项构成连贯合理的生活场景, 不要照抄堆砌全部词条; 具体穿戴、场景与道具的搭配由你决定, 但必须与\"最近壁纸记录\"明显不同, 遵守第4条去重要求。"
}

// userPrompt 构造润色请求: 已定组合(中文 + 各维英文参考片段)与语境(最近记录/漂移/节日/自定义词)。
// dict=运行时词典(词条 Prompt/Menu 覆盖已烤入, 新增词条在内)。
func (a *API) userPrompt(userID string, req nextReq, combo map[string]string, dict []taxonomy.Dimension) string {
	var refs []string
	for _, d := range dict {
		v := taxonomy.ValueOfIn(dict, d.ID, combo[d.ID])
		if v == nil {
			continue
		}
		// 词条方向化(2026-11-30 试点): 有素材库给 LLM 挑选组合, 无库用方向词
		ref := v.Prompt
		if v.Menu != "" {
			ref = v.Menu
		}
		refs = append(refs, d.ID+"("+v.NameCN+"): "+ref)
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

	body := map[string]any{
		"组合":        comboDesc(combo, dict),
		"组合参考片段":    refs,
		"最近壁纸记录":    recent,
		"漂移事件(近一周)": sigs,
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

// comboDesc 组合转中文描述(如 "摄影写实+猫"); dict=nil 回退内置词典。
func comboDesc(combo map[string]string, dict []taxonomy.Dimension) string {
	if len(combo) == 0 {
		return "(无记录)"
	}
	if dict == nil {
		dict = taxonomy.Dimensions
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
