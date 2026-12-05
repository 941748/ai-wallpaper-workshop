package taxonomy

import "testing"

// TestSeedSanity 种子(prompts_default.json)完整性: 5 维、词条字段齐全、跨维 ID 唯一、九包引用存在。
func TestSeedSanity(t *testing.T) {
	seed := Seed()
	if len(seed.Dimensions) != 5 {
		t.Fatalf("want 5 dimensions, got %d", len(seed.Dimensions))
	}
	if seed.SystemPrompt == "" || len(seed.Packs) != 9 {
		t.Fatalf("seed incomplete: sys=%d packs=%d", len(seed.SystemPrompt), len(seed.Packs))
	}
	seen := map[string]bool{}
	all := map[string]bool{}
	for _, d := range seed.Dimensions {
		if d.ID == "" || d.Name == "" {
			t.Fatalf("dimension missing id/name: %+v", d)
		}
		if len(d.Values) < 4 || len(d.Values) > 60 {
			t.Fatalf("dimension %s should have 4-60 values, got %d", d.ID, len(d.Values))
		}
		for _, v := range d.Values {
			if v.ID == "" || v.Name == "" || v.Prompt == "" {
				t.Fatalf("value incomplete in %s: %+v", d.ID, v)
			}
			key := d.ID + "/" + v.ID
			if seen[key] {
				t.Fatalf("duplicate value key %s", key)
			}
			seen[key] = true
			all[v.ID] = true
		}
	}
	// 九包单值骨架 + 引用词条必须存在
	for _, p := range seed.Packs {
		if p.Name == "" {
			t.Fatal("pack name empty")
		}
		for dimID, vals := range map[string][]string{
			DimStyle: p.Style, DimSubject: p.Subject, DimPalette: p.Palette,
			DimMood: p.Mood, DimComposition: p.Composition} {
			lo, hi := 1, 1
			if dimID == DimComposition {
				lo, hi = 1, 3
			}
			if len(vals) < lo || len(vals) > hi {
				t.Fatalf("pack %s dim %s count %d out of [%d,%d]", p.Name, dimID, len(vals), lo, hi)
			}
			for _, v := range vals {
				if !all[v] {
					t.Fatalf("pack %s references missing value %s", p.Name, v)
				}
			}
		}
	}
}

func TestLookupHelpers(t *testing.T) {
	dict := Seed().Dict()
	if v := ValueOfIn(dict, DimStyle, "ink"); v == nil || v.NameCN != "水墨国风" {
		t.Fatalf("ValueOfIn broken: %+v", v)
	}
	if ValueOfIn(dict, DimStyle, "nope") != nil {
		t.Fatal("ValueOfIn should return nil for unknown")
	}
	if ValueOfIn(nil, DimStyle, "ink") != nil {
		t.Fatal("nil dict should yield nil")
	}
	if got := NameCNIn(dict, DimPalette, "cool"); got != "色调-冷蓝青" {
		t.Fatalf("NameCNIn broken: %s", got)
	}
	if BaseNegative == "" || QualitySuffix == "" {
		t.Fatal("negative/suffix should not be empty")
	}
}

func TestMigrateWeights(t *testing.T) {
	// 目标键已存在 → 保留目标值, 删源键(幂等)
	w := map[string]float64{"style/cyberpunk": 0.9, "subject/cyberpunk": 0.3}
	MigrateWeights(w)
	if _, ok := w["style/cyberpunk"]; ok {
		t.Fatalf("source key must be deleted: %v", w)
	}
	if w["subject/cyberpunk"] != 0.3 {
		t.Fatalf("existing target key must win: %v", w)
	}
	// 目标键不存在 → 搬运
	w2 := map[string]float64{"palette/cinematic": 0.7}
	MigrateWeights(w2)
	if _, ok := w2["palette/cinematic"]; ok {
		t.Fatalf("source key must be deleted: %v", w2)
	}
	if w2["composition/cinematic"] != 0.7 {
		t.Fatalf("move failed: %v", w2)
	}
}
