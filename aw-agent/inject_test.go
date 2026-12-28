package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInjectThreeTemplates 三模型模板占位符注入: 替换后为合法 JSON 且尺寸/种子/提示词就位。
// 模板真源=../cloud/workflows/tpl/(与服务端 data/workflows 同源)。
func TestInjectThreeTemplates(t *testing.T) {
	dir := filepath.Join("..", "cloud", "workflows", "tpl")
	task := &renderTask{
		JobID: "t1", Positive: `写实, "引号"测试, 逗号`, Negative: "lowres, blurry",
		Width: 2560, Height: 1600, Seed: 987654321,
	}
	for _, id := range []string{"wf-base", "wf-qwen", "wf-sensenova"} {
		raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
		if err != nil {
			t.Fatalf("%s 模板缺失: %v", id, err)
		}
		// 注入渲染尺寸(模拟 renderSize 结果)
		out, err := injectWorkflow(raw, task, 2240, 1400)
		if err != nil {
			t.Fatalf("%s 注入失败: %v", id, err)
		}
		var g map[string]any
		if err := json.Unmarshal(out, &g); err != nil {
			t.Fatalf("%s 注入后非合法 JSON: %v", id, err)
		}
		blob := string(out)
		for _, ph := range []string{"{{POSITIVE}}", "{{SEED}}", "{{WIDTH}}", "{{HEIGHT}}"} {
			if strings.Contains(blob, ph) {
				t.Fatalf("%s 残留占位符 %s", id, ph)
			}
		}
		if !strings.Contains(blob, "987654321") || !strings.Contains(blob, "2240") || !strings.Contains(blob, "1400") {
			t.Fatalf("%s 尺寸/种子未注入: %s", id, blob[:200])
		}
	}
}
