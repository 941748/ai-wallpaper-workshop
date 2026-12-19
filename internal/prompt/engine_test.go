package prompt

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"wallpaper/internal/config"
	"wallpaper/internal/taxonomy"
)

var (
	seedDims  []taxonomy.Dimension
	seedPacks []taxonomy.Pack
)

func init() {
	seed := taxonomy.Seed()
	seedDims = seed.Dict()
	seedPacks = seed.Packs
}

func packBySeedName(name string) *taxonomy.Pack {
	for i := range seedPacks {
		if seedPacks[i].Name == name {
			return &seedPacks[i]
		}
	}
	return nil
}

func newProfile() *config.Profile {
	p := config.NewProfile()
	p.Set(taxonomy.DimStyle, "ink", 0.9)
	p.Set(taxonomy.DimPalette, "cool", 0.85)
	p.Disliked = []string{"cartoon", "watermark"}
	return p
}

func comboKeyOf(m map[string]string) string { return comboKey(m, seedDims) }

func TestComposeDeterministicWithSeed(t *testing.T) {
	p := newProfile()
	s1 := Compose(p, rand.New(rand.NewSource(42)), Options{Dict: seedDims, Packs: seedPacks})
	s2 := Compose(p, rand.New(rand.NewSource(42)), Options{Dict: seedDims, Packs: seedPacks})
	if comboKeyOf(s1.Combo) != comboKeyOf(s2.Combo) || s1.Seed != s2.Seed {
		t.Fatal("compose should be deterministic for same rng seed")
	}
	if s1.Positive == "" || s1.Negative == "" {
		t.Fatal("positive/negative should not be empty")
	}
}

// TestComposeNegativeBaseOnly 点踩不再拼负面片段(Z-Image 忽略负向; 采样硬排除 +
// 点踩清单喂 LLM 避开, 2026-12-03 架构): 负面恒为通用负面词。
func TestComposeNegativeBaseOnly(t *testing.T) {
	p := newProfile()
	s := Compose(p, rand.New(rand.NewSource(1)), Options{Dict: seedDims, Packs: seedPacks})
	if s.Negative != taxonomy.BaseNegative {
		t.Fatalf("negative should be BaseNegative only, got: %s", s.Negative)
	}
	if !contains(s.Positive, taxonomy.QualitySuffix) {
		t.Fatal("positive missing quality suffix")
	}
}

func TestComposeNoRepeatWithinWindow(t *testing.T) {
	p := newProfile()
	rng := rand.New(rand.NewSource(7))
	var hist []HistoryEntry
	for i := 0; i < 80; i++ {
		s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks, History: hist})
		// 最近 30 条内不允许重复
		start := 0
		if len(hist) > RecentWindow {
			start = len(hist) - RecentWindow
		}
		key := comboKeyOf(s.Combo)
		for _, h := range hist[start:] {
			if comboKey(h.Combo, seedDims) == key {
				t.Fatalf("iteration %d produced duplicate within window: %s", i, key)
			}
		}
		hist = append(hist, HistoryEntry{At: time.Now(), Combo: s.Combo, Seed: s.Seed})
	}
}

func TestComposeShakeExcludesLastStyle(t *testing.T) {
	p := newProfile()
	hist := []HistoryEntry{{
		At:    time.Now(),
		Combo: map[string]string{taxonomy.DimStyle: "ink"},
	}}
	for i := 0; i < 30; i++ {
		s := Compose(p, rand.New(rand.NewSource(int64(i))), Options{Dict: seedDims, Packs: seedPacks, ForceShake: true, History: hist})
		if s.Combo[taxonomy.DimStyle] == "ink" {
			t.Fatalf("shake turn must exclude last style value (ink), got %v", s.Combo)
		}
		if !s.ShakeTurn {
			t.Fatal("ShakeTurn flag should be set")
		}
	}
}

func TestComposeExploresSometimes(t *testing.T) {
	p := newProfile()
	rng := rand.New(rand.NewSource(99))
	top, other := 0, 0
	for i := 0; i < 400; i++ {
		s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
		if s.Combo[taxonomy.DimMood] == "serene" { // 全维同权时 serene 为并列最高, 统计含它
			top++
		} else {
			other++
		}
	}
	if other == 0 {
		t.Fatal("exploration should pick non-top values at least sometimes")
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

// TestComposeDislikedNotInNegative 点踩两种形态(键/存量文本)都不再进负面词——
// 负面通道已退役(见 TestComposeNegativeBaseOnly), 点踩语义由采样排除+LLM 清单承担。
func TestComposeDislikedNotInNegative(t *testing.T) {
	p := config.NewProfile()
	p.Disliked = []string{"style/ink", "style/ghostval", "legacy fragment"}
	s := Compose(p, rand.New(rand.NewSource(5)), Options{Dict: seedDims, Packs: seedPacks})
	if s.Negative != taxonomy.BaseNegative {
		t.Fatalf("disliked must not leak into negative: %s", s.Negative)
	}
}

// TestAssembleFallbackTwoDims 回退提示词(负责人 2026-12-19 定稿): 只拼风格+题材两维,
// 优先用回退精简词 fallback, 留空取方向词首行; palette/mood/composition 不进回退。
func TestAssembleFallbackTwoDims(t *testing.T) {
	dict := []taxonomy.Dimension{
		{ID: taxonomy.DimStyle, NameCN: "风格", Values: []taxonomy.Value{
			{ID: "realism", NameCN: "摄影写实", Prompt: "photorealistic, detailed shot", Fallback: "照片级真实感"},
		}},
		{ID: taxonomy.DimSubject, NameCN: "题材", Values: []taxonomy.Value{
			{ID: "cat", NameCN: "猫", Prompt: "写实家猫，皮毛蓬松\n品种：波斯猫"},
		}},
		{ID: taxonomy.DimMood, NameCN: "情绪", Values: []taxonomy.Value{
			{ID: "serene", NameCN: "宁静", Prompt: "serene mood prompt"},
		}},
	}
	got := assemble(map[string]string{
		taxonomy.DimStyle: "realism", taxonomy.DimSubject: "cat", taxonomy.DimMood: "serene",
	}, dict)
	want := "照片级真实感, 写实家猫，皮毛蓬松, " + taxonomy.QualitySuffix
	if got != want {
		t.Fatalf("回退拼装不符:\n got: %s\nwant: %s", got, want)
	}
	if strings.Contains(got, "serene") || strings.Contains(got, "品种") {
		t.Fatalf("mood/素材段不应进回退: %s", got)
	}
	// 种子数据冒烟: 风格+题材精简词存在且拼装非空
	sd := taxonomy.Seed()
	seedOut := assemble(map[string]string{taxonomy.DimStyle: "realism", taxonomy.DimSubject: "nextdoorgirl"}, sd.Dict())
	if !strings.Contains(seedOut, "照片级真实感") || !strings.Contains(seedOut, taxonomy.QualitySuffix) {
		t.Fatalf("种子回退拼装异常: %s", seedOut)
	}
}

// ---------- 自定义关键词 ----------

func TestComposeCustomKeywords(t *testing.T) {
	p := newProfile()
	p.CustomKeywords = []string{"猫咪"}
	rng := rand.New(rand.NewSource(42))
	hit := 0
	const n = 300
	for i := 0; i < n; i++ {
		spec := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
		if contains(spec.Positive, "猫咪") {
			hit++
		}
	}
	if hit == 0 {
		t.Fatal("自定义关键词从未融入提示词")
	}
	if hit > n/2 {
		t.Fatalf("自定义关键词出现过于频繁(%d/%d)", hit, n)
	}

	// Options 显式传参优先级(云端 localCompose 路径)
	ok := false
	for i := 0; i < n && !ok; i++ {
		if contains(Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks, CustomKeywords: []string{"高达"}}).Positive, "高达") {
			ok = true
		}
	}
	if !ok {
		t.Fatal("Options 自定义关键词未生效")
	}
}

// ---------- 一图一包采样 ----------

// packProfile 构造仅选中指定风格包、无任何手动点选的画像。
func packProfile(name string) *config.Profile {
	p := config.NewProfile()
	p.Packs = []string{name}
	return p
}

func assertIn(t *testing.T, dim, val string, allowed []string, ctx string) {
	t.Helper()
	for _, a := range allowed {
		if a == val {
			return
		}
	}
	t.Fatalf("%s: %s=%s 越出允许集 %v", ctx, dim, val, allowed)
}

// TestComposePackCoherence 任一采样组合的五维必须整体出自同一个包, 绝不跨包拆混。
func TestComposePackCoherence(t *testing.T) {
	for _, pk := range seedPacks {
		name := pk.Name
		p := packProfile(name)
		pack := packBySeedName(name)
		rng := rand.New(rand.NewSource(1))
		for i := 0; i < 200; i++ {
			s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
			for _, d := range seedDims {
				assertIn(t, d.ID, s.Combo[d.ID], pack.Values(d.ID), name+"#"+string(rune('0'+i%10)))
			}
		}
	}
}

// TestComposePackSecondaryLock 色调/情绪: 手动喜欢 1 项 = 锁定覆盖包基线;
// 未锁定的风格/题材守包基线(包内容由管理面板动态维护, 断言从种子推导)。
func TestComposePackSecondaryLock(t *testing.T) {
	pack := packBySeedName("国风仙侠")
	if pack == nil {
		t.Fatal("种子缺 国风仙侠")
	}
	p := packProfile("国风仙侠")
	p.Set(taxonomy.DimPalette, "warm", HighPref)
	p.Set(taxonomy.DimMood, "vibrant", HighPref)
	rng := rand.New(rand.NewSource(2))
	for i := 0; i < 100; i++ {
		s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
		if s.Combo[taxonomy.DimPalette] != "warm" {
			t.Fatalf("色调应锁定为手动喜欢的 warm, got %s", s.Combo[taxonomy.DimPalette])
		}
		if s.Combo[taxonomy.DimMood] != "vibrant" {
			t.Fatalf("情绪应锁定为手动喜欢的 vibrant, got %s", s.Combo[taxonomy.DimMood])
		}
		assertIn(t, taxonomy.DimStyle, s.Combo[taxonomy.DimStyle], pack.Style, "lock")
		assertIn(t, taxonomy.DimSubject, s.Combo[taxonomy.DimSubject], pack.Subject, "lock")
	}
}

// TestComposePackManualStyleUnion 风格/题材: 手动喜欢并入包轮换池, 其余维不外溢。
// 包基线从种子推导(包内容由管理面板动态维护)。
func TestComposePackManualStyleUnion(t *testing.T) {
	pack := packBySeedName("潮酷未来")
	if pack == nil {
		t.Fatal("种子缺 潮酷未来")
	}
	p := packProfile("潮酷未来")
	p.Set(taxonomy.DimStyle, "ink", HighPref)
	rng := rand.New(rand.NewSource(3))
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
		assertIn(t, taxonomy.DimStyle, s.Combo[taxonomy.DimStyle], append(append([]string{}, pack.Style...), "ink"), "union")
		assertIn(t, taxonomy.DimSubject, s.Combo[taxonomy.DimSubject], pack.Subject, "union")
		assertIn(t, taxonomy.DimPalette, s.Combo[taxonomy.DimPalette], pack.Palette, "union")
		seen[s.Combo[taxonomy.DimStyle]] = true
	}
	if !seen["ink"] {
		t.Fatal("手动并入的风格值未参与轮换")
	}
}

// TestComposePackDislikeExcluded 包内值被点踩即从基线消失(单值包: 点踩唯一题材后
// 回退逐维兜底, 仍绝不采出点踩值)。
func TestComposePackDislikeExcluded(t *testing.T) {
	p := packProfile("治愈日常")
	p.Set(taxonomy.DimSubject, "stilllife", LowCut-0.1)
	rng := rand.New(rand.NewSource(4))
	for i := 0; i < 100; i++ {
		s := Compose(p, rng, Options{Dict: seedDims, Packs: seedPacks})
		if s.Combo[taxonomy.DimSubject] == "stilllife" {
			t.Fatal("点踩值 stilllife 不应被采出")
		}
		if taxonomy.ValueOfIn(seedDims, taxonomy.DimSubject, s.Combo[taxonomy.DimSubject]) == nil {
			t.Fatalf("题材值非法: %s", s.Combo[taxonomy.DimSubject])
		}
	}
}

// TestComposeShakeExcludesLastStyleInPack "换个风格"排除最近主风格; 单值包排除
// 唯一样式后经逐维兜底换出包外风格(换风格语义优先于包内约束)。
func TestComposeShakeExcludesLastStyleInPack(t *testing.T) {
	p := packProfile("自然风光") // 单值风格 realism
	hist := []HistoryEntry{{At: time.Now(), Combo: map[string]string{taxonomy.DimStyle: "realism"}}}
	for i := 0; i < 30; i++ {
		s := Compose(p, rand.New(rand.NewSource(int64(i))), Options{Dict: seedDims, Packs: seedPacks, ForceShake: true, History: hist})
		if s.Combo[taxonomy.DimStyle] == "realism" {
			t.Fatalf("换个风格应排除最近主风格 realism, got %s", s.Combo[taxonomy.DimStyle])
		}
		if taxonomy.ValueOfIn(seedDims, taxonomy.DimStyle, s.Combo[taxonomy.DimStyle]) == nil {
			t.Fatalf("风格值非法: %s", s.Combo[taxonomy.DimStyle])
		}
	}
}

// TestInferPacks 整包喜欢 → 推出该包; 零散喜欢不误推; 显式空不推断。
func TestInferPacks(t *testing.T) {
	p := config.NewProfile()
	target := packBySeedName("治愈日常")
	for _, dim := range [...]string{taxonomy.DimStyle, taxonomy.DimSubject, taxonomy.DimPalette,
		taxonomy.DimMood, taxonomy.DimComposition} {
		for _, v := range target.Values(dim) {
			p.Set(dim, v, HighPref)
		}
	}
	names := InferPacks(p, seedPacks)
	found := false
	for _, n := range names {
		if n == "治愈日常" {
			found = true
		}
	}
	if !found {
		t.Fatalf("整包喜欢应推出该包, got %v", names)
	}

	scattered := config.NewProfile()
	scattered.Set(taxonomy.DimStyle, "pixel", HighPref)
	scattered.Set(taxonomy.DimMood, "melancholy", HighPref)
	if names := InferPacks(scattered, seedPacks); len(names) != 0 {
		t.Fatalf("零散喜欢不应推断出包, got %v", names)
	}

	empty := config.NewProfile()
	empty.Packs = []string{}
	if got := activePacks(empty, seedPacks); len(got) != 0 {
		t.Fatalf("显式清空不应推断, got %v", got)
	}
}

// TestNewEntryExemptsPackFilter 方案B(2026-12-01): 运行时词典新增词条豁免包过滤,
// 包用户立即可抽到; 内置非包词条仍被一图一包挡住。
func TestNewEntryExemptsPackFilter(t *testing.T) {
	// 词典 = 种子 + 新增 subject 词条(管理面板新增默认 Free=豁免包过滤)
	dict := make([]taxonomy.Dimension, len(seedDims))
	copy(dict, seedDims)
	for i := range dict {
		dict[i].Values = append([]taxonomy.Value(nil), seedDims[i].Values...)
	}
	for i := range dict {
		if dict[i].ID == taxonomy.DimSubject {
			dict[i].Values = append(dict[i].Values,
				taxonomy.Value{ID: "zztestnew", NameCN: "测试新词条", Prompt: "brand new subject", Free: true})
		}
	}
	p := packProfile("国风仙侠")
	rng := rand.New(rand.NewSource(7))
	sawNew := false
	for i := 0; i < 400; i++ {
		s := Compose(p, rng, Options{Dict: dict, Packs: seedPacks})
		sub := s.Combo[taxonomy.DimSubject]
		if sub == "zztestnew" {
			sawNew = true
			continue
		}
		// 非新增词条必须仍来自所选包(一图一包对内置词条不变)
		pack := packBySeedName("国风仙侠")
		assertIn(t, "subject", sub, pack.Values(taxonomy.DimSubject), "pack-coherence")
	}
	if !sawNew {
		t.Fatal("新增词条未进入包用户轮换池(方案B豁免失效)")
	}
	// assemble 应包含新词条的 prompt
	pos := assemble(map[string]string{taxonomy.DimSubject: "zztestnew"}, dict)
	if !contains(pos, "brand new subject") {
		t.Fatalf("assemble 未取到新词条 prompt: %s", pos)
	}
}
