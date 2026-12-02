package main

import (
	"encoding/json"
	"os"
	"testing"

	"wallpaper/internal/taxonomy"
)

// 一次性导出工具: DUMP_PROMPTS=<path> go test ./cloud -run TestDumpPromptsConf -v
// 从编译内置值生成 prompts.json 初版(系统提示词 + 全部带素材库词条)。
func TestDumpPromptsConf(t *testing.T) {
	path := os.Getenv("DUMP_PROMPTS")
	if path == "" {
		t.Skip("set DUMP_PROMPTS to dump")
	}
	pc := promptsConf{
		SystemPrompt: builtinSystemPrompt(),
		Values:       map[string]promptValueOverride{},
	}
	for _, d := range taxonomy.Dimensions {
		for _, v := range d.Values {
			ov := promptValueOverride{Prompt: v.Prompt}
			if v.Menu != "" {
				m := v.Menu
				ov.Menu = &m
			}
			pc.Values[v.ID] = ov
		}
	}
	b, err := json.MarshalIndent(pc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("dumped %d menu entries -> %s", len(pc.Values), path)
}
