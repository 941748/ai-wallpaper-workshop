package survey

import (
	"testing"

	"wallpaper/internal/config"
	"wallpaper/internal/taxonomy"
)

// seedDict 运行时词典(种子), 与服务端 prompts.json 同构。
func seedDict() []taxonomy.Dimension {
	d, _, _ := seedParts()
	return d
}

func seedParts() ([]taxonomy.Dimension, []taxonomy.Pack, string) {
	seed := taxonomy.Seed()
	return seed.Dict(), seed.Packs, seed.SystemPrompt
}

func TestApplyMapsThreeStates(t *testing.T) {
	p := config.NewProfile()
	answers := map[string]Attitude{
		config.Key(taxonomy.DimStyle, "ink"):        Like,
		config.Key(taxonomy.DimSubject, "cyberpunk"): Dislike,
		config.Key(taxonomy.DimSubject, "aurora"):   Neutral,
	}
	Apply(p, answers, seedDict())
	if got := p.Get(taxonomy.DimStyle, "ink"); got != LikeWeight {
		t.Fatalf("like weight = %v, want %v", got, LikeWeight)
	}
	if got := p.Get(taxonomy.DimSubject, "cyberpunk"); got != DislikeWeight {
		t.Fatalf("dislike weight = %v, want %v", got, DislikeWeight)
	}
	if got := p.Get(taxonomy.DimSubject, "aurora"); got != NeutralWeight {
		t.Fatalf("neutral weight = %v, want %v", got, NeutralWeight)
	}
}

// TestApplyFillsUntouchedWithNeutral 未勾选的项一律显式写入中立权重, 保证问卷画像完全确定。
func TestApplyFillsUntouchedWithNeutral(t *testing.T) {
	p := config.NewProfile()
	Apply(p, nil, seedDict())
	for _, d := range seedDict() {
		for _, v := range d.Values {
			if got := p.Get(d.ID, v.ID); got != NeutralWeight {
				t.Fatalf("%s/%s = %v, want %v", d.ID, v.ID, got, NeutralWeight)
			}
		}
	}
}

// TestApplyRecordsDislikedKey 点踩记录 "dim/val" 键(服务端解析方向词喂 LLM 避开;
// 客户端不再持有方向词, 2026-12-03 架构)。
func TestApplyRecordsDislikedKey(t *testing.T) {
	p := config.NewProfile()
	key := config.Key(taxonomy.DimStyle, "realism")
	Apply(p, map[string]Attitude{key: Dislike}, seedDict())
	found := false
	for _, f := range p.Disliked {
		if f == key {
			found = true
		}
	}
	if !found {
		t.Fatalf("disliked key %q not recorded, got %v", key, p.Disliked)
	}
}

func TestApplyIgnoresUnknownKeys(t *testing.T) {
	p := config.NewProfile()
	Apply(p, map[string]Attitude{"nope/nope": Like}, seedDict())
	if _, ok := p.Weights["nope/nope"]; ok {
		t.Fatal("unknown answer key must not leak into weights")
	}
}

func TestApplyBumpsVersion(t *testing.T) {
	p := config.NewProfile()
	v0 := p.Version
	Apply(p, nil, seedDict())
	if p.Version != v0+1 {
		t.Fatalf("version should bump: %d → %d", v0, p.Version)
	}
}
