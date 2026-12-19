package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"wallpaper/cloud/store"
	"wallpaper/internal/taxonomy"
)

// cloneSeedForTest 深拷贝种子(Seed() 返回共享只读结构, 测试改写前必须拷贝)。
func cloneSeedForTest() promptsConf {
	seed := taxonomy.Seed()
	out := promptsConf{SystemPrompt: seed.SystemPrompt,
		Packs: append([]taxonomy.Pack(nil), seed.Packs...)}
	for _, d := range seed.Dimensions {
		out.Dimensions = append(out.Dimensions, taxonomy.FileDim{
			ID: d.ID, Name: d.Name,
			Values: append([]taxonomy.FileVal(nil), d.Values...),
		})
	}
	return out
}

func newPromptsTestAPI(t *testing.T, dir string) *API {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "cloud.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &API{st: st, dataDir: dir, logf: func(string, ...any) {}}
}

// TestLoadPromptsMissingFile 文件缺失 → 回退内嵌种子(全量真源)。
func TestLoadPromptsMissingFile(t *testing.T) {
	a := &API{dataDir: t.TempDir(), logf: func(string, ...any) {}}
	pc := a.loadPrompts()
	seed := taxonomy.Seed()
	if len(pc.Dimensions) != len(seed.Dimensions) || len(pc.Packs) != len(seed.Packs) {
		t.Fatalf("缺失文件应回退种子: dims=%d packs=%d", len(pc.Dimensions), len(pc.Packs))
	}
	if got := a.systemPrompt(pc); !strings.Contains(got, "视觉艺术专家") {
		t.Fatalf("种子系统词缺失: %q", got[:40])
	}
	if got := a.promptsConfStatus(); !strings.HasPrefix(got, "系统词默认 · 词条") {
		t.Fatalf("status 应为系统词默认: %q", got)
	}
}

// TestMigrateOldPrompts 旧覆盖式格式(values/removed/menu)启动自动迁移为全量真源:
// 覆盖生效、素材库并入方向词、removed 删除、新增词条 Free=true、系统词保留、写回新格式。
func TestMigrateOldPrompts(t *testing.T) {
	dir := t.TempDir()
	raw := `{
	  "system_prompt": "系统词-外置测试",
	  "values": {
	    "cat": {"prompt": "CAT-DIR-V2", "menu": "scene: test hall"},
	    "dog": {"prompt": "dog dir"},
	    "zznewsubj": {"dim": "subject", "name": "新题材", "prompt": "new subject prompt", "menu": "scene: x"}
	  },
	  "removed": ["dog"]
	}`
	if err := os.WriteFile(filepath.Join(dir, "prompts.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newPromptsTestAPI(t, dir)
	pc := a.loadPrompts()

	// 系统词: 文件自定义优先
	if got := a.systemPrompt(pc); got != "系统词-外置测试" {
		t.Fatalf("系统词应为文件值: %q", got)
	}

	// 过期内置系统词(含旧第9条素材库规则) → 迁移时清空回种子终稿
	dir2 := t.TempDir()
	stale := `{"system_prompt": "旧内置改写版……题材词条若提供素材库(服装库/场景库)……", "values": {}}`
	if err := os.WriteFile(filepath.Join(dir2, "prompts.json"), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	a2 := newPromptsTestAPI(t, dir2)
	pcStale := a2.loadPrompts()
	if got := a2.systemPrompt(pcStale); !strings.Contains(got, "方向词") || strings.Contains(got, "素材库(服装库") {
		t.Fatalf("过期系统词应清洗回种子: %q", got[:60])
	}
	// 写回后为新格式(有 dimensions、无 values)
	onDisk, err := os.ReadFile(filepath.Join(dir, "prompts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(onDisk, &probe); err != nil {
		t.Fatalf("落盘 JSON 非法: %v", err)
	}
	if _, ok := probe["dimensions"]; !ok {
		t.Fatalf("迁移未写回 dimensions: %s", onDisk[:200])
	}
	if _, old := probe["values"]; old {
		t.Fatalf("顶层 values(旧格式)应已消失: %s", onDisk[:200])
	}

	var cat, dog, zz *taxonomy.FileVal
	for _, d := range pc.Dimensions {
		for i := range d.Values {
			v := &d.Values[i]
			switch v.ID {
			case "cat":
				cat = v
			case "dog":
				dog = v
			case "zznewsubj":
				zz = v
			}
		}
	}
	if cat == nil || cat.Prompt != "CAT-DIR-V2\nscene: test hall" {
		t.Fatalf("cat 覆盖+素材并入不符: %+v", cat)
	}
	if dog != nil {
		t.Fatal("removed 的 dog 不应在词典中")
	}
	if zz == nil || zz.Name != "新题材" || !zz.Free || zz.Prompt != "new subject prompt\nscene: x" {
		t.Fatalf("新增词条迁移不符: %+v", zz)
	}
	// 幂等: 再次加载不再触发迁移(文件已是新格式), 结果一致
	pc2 := a.loadPrompts()
	if len(pc2.Dimensions) != len(pc.Dimensions) {
		t.Fatalf("二次加载不一致: %d vs %d", len(pc2.Dimensions), len(pc.Dimensions))
	}
}

// TestLoadPromptsNewFormat 新格式直接加载, 不做迁移改写。
func TestLoadPromptsNewFormat(t *testing.T) {
	dir := t.TempDir()
	// 用种子为底改一个词(深拷贝, 不污染共享种子)
	seed := cloneSeedForTest()
	seed.SystemPrompt = "我的系统词"
	seed.Dimensions[0].Values[0].Prompt = "MY-PROMPT"
	raw := mustJSON(t, seed)
	if err := os.WriteFile(filepath.Join(dir, "prompts.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := &API{dataDir: dir, logf: func(string, ...any) {}}
	pc := a.loadPrompts()
	if pc.SystemPrompt != "我的系统词" {
		t.Fatalf("系统词: %q", pc.SystemPrompt)
	}
	if pc.Dimensions[0].Values[0].Prompt != "MY-PROMPT" {
		t.Fatalf("方向词未生效: %q", pc.Dimensions[0].Values[0].Prompt)
	}
}

// TestSystemPromptFallback 空系统词回退种子终稿(含第9条方向词规则)。
func TestSystemPromptFallback(t *testing.T) {
	got := systemPromptText(promptsConf{})
	if !strings.Contains(got, "方向词") || !strings.Contains(got, "点踩") {
		t.Fatal("种子系统词应含第9条方向词+点踩规则")
	}
	if strings.Contains(got, "soft flawless skin") {
		t.Fatal("终稿已删除 soft flawless skin")
	}
	if got := systemPromptText(promptsConf{SystemPrompt: "X"}); got != "X" {
		t.Fatalf("自定义应优先: %q", got)
	}
}

// TestPromptsConfStatus 状态摘要。
func TestPromptsConfStatus(t *testing.T) {
	dir := t.TempDir()
	seed := taxonomy.Seed()
	seed.SystemPrompt = "x"
	raw := mustJSON(t, seed)
	if err := os.WriteFile(filepath.Join(dir, "prompts.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := &API{dataDir: dir, logf: func(string, ...any) {}}
	want := "系统词自定义 · 词条" + itoa(countVals(taxonomy.Seed())) + " · 包" + itoa(len(taxonomy.Seed().Packs))
	if got := a.promptsConfStatus(); got != want {
		t.Fatalf("status: got %q want %q", got, want)
	}
}

// TestUserPromptRefAndDisliked 方向词全文注入 + 点踩清单(弃用标签忽略/存量文本原样)。
func TestUserPromptRefAndDisliked(t *testing.T) {
	a := newPromptsTestAPI(t, t.TempDir())
	pc := a.loadPrompts() // 种子
	dict := pc.Dict()
	req := nextReq{
		Disliked: []string{
			"subject/cat",          // 活标签 → 中文名(方向句)
			"subject/ghostval",     // 已弃用标签 → 忽略
			"legacy fragment text", // 存量文本 → 原样
		},
	}
	out := a.userPrompt("u1", req, map[string]string{"subject": "cat"}, dict)
	if !strings.Contains(out, "点踩(画面须避开的概念)") {
		t.Fatalf("点踩清单缺失: %s", out)
	}
	if !strings.Contains(out, "猫(") {
		t.Fatalf("活标签未解析: %s", out)
	}
	if strings.Contains(out, "ghostval") {
		t.Fatalf("弃用标签不应下发: %s", out)
	}
	if !strings.Contains(out, "legacy fragment text") {
		t.Fatalf("存量文本应原样: %s", out)
	}
	// 方向词字段: 结构断言(词条提示词内容随管理面板编辑常变, 不做内容级断言)
	if !strings.Contains(out, `"方向词":["subject(`) || strings.Contains(out, `"方向词":[]`) {
		t.Fatalf("方向词字段缺失或为空: %s", out)
	}
	if strings.Contains(out, "组合参考片段") {
		t.Fatal("旧字段名应已废弃")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
