package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"wallpaper/cloud/store"
	"wallpaper/internal/taxonomy"
)

func newPromptsTestAPI(t *testing.T, dir string) *API {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "cloud.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &API{st: st, dataDir: dir, logf: func(string, ...any) {}}
}

// TestLoadPromptsMissingFile 文件缺失回退零值(全内置)。
func TestLoadPromptsMissingFile(t *testing.T) {
	a := &API{dataDir: t.TempDir(), logf: func(string, ...any) {}}
	pc := a.loadPrompts()
	if pc.SystemPrompt != "" || len(pc.Values) != 0 {
		t.Fatalf("缺失文件应零值, got %+v", pc)
	}
	if got := a.promptsConfStatus(); got != "内置" {
		t.Fatalf("status 应为内置: %q", got)
	}
}

// TestLoadPromptsOverride 解析覆盖值 + systemPrompt/userPrompt 热覆盖生效。
func TestLoadPromptsOverride(t *testing.T) {
	dir := t.TempDir()
	raw := `{
	  "system_prompt": "系统词-外置测试",
	  "values": {
	    "cat": {"prompt": "方向词-外置", "menu": "scene: test hall"},
	    "dog": {"prompt": "狗方向-外置", "menu": ""}
	  }
	}`
	if err := os.WriteFile(filepath.Join(dir, "prompts.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newPromptsTestAPI(t, dir)
	pc := a.loadPrompts()

	if got := a.systemPrompt(pc); got != "系统词-外置测试" {
		t.Fatalf("systemPrompt 应被覆盖: %q", got)
	}
	// 未覆盖词条回退内置
	if got := a.systemPrompt(promptsConf{}); !strings.Contains(got, "视觉艺术专家") {
		t.Fatalf("空配置应回退内置系统词: %q", got)
	}

	// userPrompt: cat menu 覆盖生效(ref 用 menu); dog 空串 menu=清空素材库(回退方向词)
	combo := map[string]string{"subject": "cat"}
	req := nextReq{}
	out := a.userPrompt("u1", req, combo, pc.dict())
	// menu 覆盖为 test hall(非空) → ref 用 menu 而非方向词
	if !strings.Contains(out, "scene: test hall") {
		t.Fatalf("cat menu 应被覆盖: %s", out)
	}
	if strings.Contains(out, "cozy windowsill") {
		t.Fatalf("内置 menu 不应出现: %s", out)
	}

	// dog: menu 空串=清空素材库 → 回退方向词
	out2 := a.userPrompt("u1", req, map[string]string{"subject": "dog"}, pc.dict())
	if !strings.Contains(out2, "狗方向-外置") {
		t.Fatalf("dog 方向词应生效: %s", out2)
	}
	if strings.Contains(out2, "breed:") {
		t.Fatalf("dog 素材库应被清空: %s", out2)
	}

	// 坏 JSON 回退零值
	bad := filepath.Join(dir, "prompts.json")
	if err := os.WriteFile(bad, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if pc2 := a.loadPrompts(); pc2.SystemPrompt != "" {
		t.Fatalf("坏 JSON 应回退零值: %+v", pc2)
	}
}

// TestPromptsConfStatus 状态摘要(词条数=运行时词典总数)。
func TestPromptsConfStatus(t *testing.T) {
	dir := t.TempDir()
	raw := `{"system_prompt": "x", "values": {"cat": {"prompt": "y"}}}`
	if err := os.WriteFile(filepath.Join(dir, "prompts.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &API{dataDir: dir, logf: func(string, ...any) {}}
	builtinN := 0
	for _, d := range taxonomy.Dimensions {
		builtinN += len(d.Values)
	}
	want := "系统词外置 · 词条" + strconv.Itoa(builtinN)
	if got := a.promptsConfStatus(); got != want {
		t.Fatalf("status 摘要不对: got %q, want %q", got, want)
	}
}

// TestDictSynthesis 运行时词典合成: 覆盖/删除/新增/排序确定性。
func TestDictSynthesis(t *testing.T) {
	menu := "scene: x"
	pc := promptsConf{
		Values: map[string]promptValueOverride{
			// 覆盖已有词条
			"cat": {Prompt: "CAT-PROMPT-OVERRIDE"},
			// 新增词条(带 dim+name)
			"zznewsubj": {Dim: "subject", Name: "新题材", Prompt: "new subject prompt", Menu: &menu},
			"aanewsubj": {Dim: "subject", Name: "甲题材", Prompt: "another new prompt"},
			// 无效新增: 无 dim → 忽略
			"badnew": {Prompt: "no dim, ignored"},
		},
		Removed: []string{"dog", "ghost"}, // ghost 本就不在, 无害
	}
	dict := pc.dict()

	var subject []taxonomy.Value
	catFound, dogFound := false, false
	total := 0
	for _, d := range dict {
		total += len(d.Values)
		if d.ID != "subject" {
			continue
		}
		subject = d.Values
		for _, v := range d.Values {
			if v.ID == "cat" {
				catFound = v.Prompt == "CAT-PROMPT-OVERRIDE"
			}
			if v.ID == "dog" {
				dogFound = true
			}
		}
	}
	if !catFound {
		t.Fatal("覆盖未生效: cat prompt 未被改写")
	}
	if dogFound {
		t.Fatal("删除未生效: dog 仍在词典中")
	}
	// 新增词条: 按 ID 排序(aanewsubj < zznewsubj), 追加在维内末尾
	var newIDs []string
	for _, v := range subject {
		if v.ID == "aanewsubj" || v.ID == "zznewsubj" {
			newIDs = append(newIDs, v.ID)
		}
	}
	if len(newIDs) != 2 || newIDs[0] != "aanewsubj" || newIDs[1] != "zznewsubj" {
		t.Fatalf("新增词条排序不对: %v", newIDs)
	}
	if subject[len(subject)-1].ID != "zznewsubj" {
		t.Fatal("新增词条应追加在维内末尾")
	}
	// 无效新增被忽略
	for _, d := range dict {
		for _, v := range d.Values {
			if v.ID == "badnew" {
				t.Fatal("无 dim 的新增应被忽略")
			}
		}
	}
	// 新增词条 name/menu 生效
	for _, v := range subject {
		if v.ID == "zznewsubj" {
			if v.NameCN != "新题材" || v.Menu != "scene: x" {
				t.Fatalf("新增词条 name/menu 不对: %+v", v)
			}
		}
	}
	// 总数 = 内置总数 - 1(dog) + 2(新增)
	builtinN := 0
	for _, d := range taxonomy.Dimensions {
		builtinN += len(d.Values)
	}
	if want := builtinN - 1 + 2; total != want {
		t.Fatalf("词典总数=%d, want %d", total, want)
	}
	// 确定性: 合成两次结果完全一致
	dict2 := pc.dict()
	if len(dict) != len(dict2) {
		t.Fatal("两次合成长度不一致")
	}
	for i := range dict {
		if len(dict[i].Values) != len(dict2[i].Values) {
			t.Fatalf("第%d维值数不一致", i)
		}
		for j := range dict[i].Values {
			if dict[i].Values[j].ID != dict2[i].Values[j].ID {
				t.Fatalf("第%d维第%d值顺序漂移", i, j)
			}
		}
	}
}

// TestDictEmpty 零值配置合成 = 内置原样。
func TestDictEmpty(t *testing.T) {
	dict := promptsConf{}.dict()
	if len(dict) != len(taxonomy.Dimensions) {
		t.Fatalf("维度数=%d, want %d", len(dict), len(taxonomy.Dimensions))
	}
	for i, d := range dict {
		if len(d.Values) != len(taxonomy.Dimensions[i].Values) {
			t.Fatalf("第%d维值数不等于内置", i)
		}
	}
}
