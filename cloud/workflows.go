package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Lora 工作流中的 LoRA。
type Lora struct {
	Name          string  `json:"name"`
	StrengthModel float64 `json:"strength_model"`
	StrengthClip  float64 `json:"strength_clip"`
}

// Workflow 一套出图工作流。
// 出图工作流已固定为 Z-Image Turbo(z_image_wallpaper), 模型与采样参数冻结在模板内;
// 注册表仅保留工作流白名单, 其余字段仅作备注。
// P5: 渲染限宽已移交出图机配置(aw-agent 的 max_side, 8GB 显存=2048, 更大显存放开直出物理),
// 服务端 min_side/max_side 不再参与决策(配置文件里的同名键会被忽略)。
type Workflow struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Checkpoint  string  `json:"checkpoint"` // 备注: 模板内已固定 UNET/CLIP/VAE, 不再注入
	Loras       []Lora  `json:"loras,omitempty"`
	Steps       int     `json:"steps"` // 备注: 模板内已固定, 不再注入
	CFG         float64 `json:"cfg"`
	SamplerName string  `json:"sampler_name"`
	Scheduler   string  `json:"scheduler"`
}

// Registry 工作流注册表(白名单: LLM 只能在其中选择)。
// defaultID = 管理面板选定的当前出图模型(空=wf-base), 所有 Resolve("") 跟随它。
type Registry struct {
	path       string
	defaultID  string
	workflows  map[string]Workflow
}

// tplFS 内嵌模板真源兜底(启动时 seed 到 data/workflows/, 已存在不覆盖——
// 运行时文件为准, 管理员可直接改文件热生效)。
//
//go:embed workflows/tpl/*.json
var tplFS embed.FS

// SeedTemplates 把内嵌模板写入 dir(仅补缺失, 不覆盖已有)。
func SeedTemplates(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := tplFS.ReadDir("workflows/tpl")
	if err != nil {
		return err
	}
	for _, e := range entries {
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue // 已有: 运行时文件优先
		}
		b, err := tplFS.ReadFile("workflows/tpl/" + e.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// DefaultRegistry 内置默认注册表(仅基础工作流;
// 增加尺寸档位后在 data/workflows.json 中追加即可, 客户端无感)。
func DefaultRegistry() *Registry {
	r := &Registry{workflows: map[string]Workflow{}}
	r.add(Workflow{
		ID: "wf-base", Name: "Z-Image Turbo 通用",
		Checkpoint: "z_image_turbo_int8_convrot.safetensors",
		Steps:      8, CFG: 1.0,
		SamplerName: "res_multistep", Scheduler: "simple",
	})
	r.add(Workflow{
		ID: "wf-qwen", Name: "Qwen-Image 2.1",
		Checkpoint: "qwen_image_2.1_int8_convrot.safetensors(另需 qwen3vl_8b CLIP + qwen_image VAE)",
		Steps:      25, CFG: 1.0,
		SamplerName: "euler", Scheduler: "simple",
	})
	r.add(Workflow{
		ID: "wf-sensenova", Name: "SenseNova U1.6",
		Checkpoint: "sensenova_u1.6_8b_mot_int8_convrot.safetensors(另需 8step Turbo LoRA + SenseNovaConditioning 节点)",
		Steps:      8, CFG: 1.0,
		SamplerName: "euler", Scheduler: "simple",
	})
	return r
}

func (r *Registry) add(w Workflow) {
	if w.Steps <= 0 {
		w.Steps = 8
	}
	if w.CFG <= 0 {
		w.CFG = 1
	}
	if w.SamplerName == "" {
		w.SamplerName = "res_multistep"
	}
	if w.Scheduler == "" {
		w.Scheduler = "simple"
	}
	r.workflows[w.ID] = w
}

// LoadRegistry 读取注册表文件; 不存在时用默认并写回示例。
// LoadRegistry 读取注册表文件; 不存在时用默认并写回示例。
// 文件双格式: 新 {default, list}(面板选定模型) 与旧纯数组(自动兼容, 下次保存升新格式)。
func LoadRegistry(path string) *Registry {
	r := DefaultRegistry()
	r.path = path
	r.defaultID = "wf-base"
	raw, err := os.ReadFile(path)
	if err != nil {
		_ = r.save() // 生成 {default, list} 示例便于管理员编辑
		return r
	}
	var obj struct {
		Default string     `json:"default"`
		List    []Workflow `json:"list"`
	}
	var list []Workflow
	if jErr := json.Unmarshal(raw, &obj); jErr == nil && (obj.Default != "" || len(obj.List) > 0) {
		list = obj.List
		r.defaultID = obj.Default
	} else if jErr := json.Unmarshal(raw, &list); jErr != nil {
		return r // 文件损坏: 用内置默认
	}
	r = &Registry{path: path, defaultID: r.defaultID, workflows: map[string]Workflow{}}
	for _, w := range list {
		if w.ID != "" && w.Checkpoint != "" {
			r.add(w)
		}
	}
	// 内置模型缺项补齐: 文件是白名单/可自定义, 但新增内置模型(如 wf-qwen)对存量
	// workflows.json 自动生效, 不因旧文件缺项而消失(负责人 2026-12-28)。
	for _, w := range DefaultRegistry().workflows {
		if _, ok := r.workflows[w.ID]; !ok {
			r.add(w)
		}
	}
	if len(r.workflows) == 0 {
		rr := DefaultRegistry()
		rr.path = path
		return rr
	}
	if _, ok := r.workflows[r.defaultID]; !ok {
		r.defaultID = "wf-base"
	}
	return r
}

// save 落盘 {default, list} 新格式。
func (r *Registry) save() error {
	if r.path == "" {
		return nil
	}
	out := struct {
		Default string     `json:"default"`
		List    []Workflow `json:"list"`
	}{Default: r.defaultID, List: r.List()}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, append(b, '\n'), 0o644)
}

// SetDefault 管理面板切换当前出图模型(白名单校验, 即时落盘生效)。
func (r *Registry) SetDefault(id string) bool {
	if _, ok := r.workflows[id]; !ok {
		return false
	}
	r.defaultID = id
	_ = r.save()
	return true
}

// DefaultID 当前出图模型 ID。
func (r *Registry) DefaultID() string {
	if r.defaultID != "" {
		return r.defaultID
	}
	return "wf-base"
}

// Get 按 ID 取工作流。
func (r *Registry) Get(id string) (Workflow, bool) {
	w, ok := r.workflows[id]
	return w, ok
}

// Default 默认工作流: defaultID 以文件为准现读(双进程内存态不同步——面板 SetDefault
// 落盘在面板进程, 服务进程的 Registry 是启动时加载的, 不重读则切换永不生效;
// 负责人 2026-12-28 报切换无效的根因), 再回退内存与 wf-base。
func (r *Registry) Default() Workflow {
	id := r.readFileDefault()
	if id == "" {
		id = r.defaultID
	}
	if w, ok := r.workflows[id]; ok {
		return w
	}
	if w, ok := r.workflows["wf-base"]; ok {
		return w
	}
	for _, w := range r.workflows {
		return w
	}
	return Workflow{ID: "wf-base", Checkpoint: "z_image_turbo_int8_convrot.safetensors", Steps: 8, CFG: 1}
}

// readFileDefault 从注册表现读 default 字段(文件不存在/旧数组格式返回 "")。
func (r *Registry) readFileDefault() string {
	if r.path == "" {
		return ""
	}
	b, err := os.ReadFile(r.path)
	if err != nil {
		return ""
	}
	var obj struct {
		Default string `json:"default"`
	}
	if json.Unmarshal(b, &obj) != nil {
		return ""
	}
	return obj.Default
}

// Resolve 白名单校验: 非法 ID 回退默认。
func (r *Registry) Resolve(id string) Workflow {
	if w, ok := r.workflows[id]; ok {
		return w
	}
	return r.Default()
}

// IDs 全部工作流 ID(提示词里告知 LLM)。
func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.workflows))
	for id := range r.workflows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// List 全部工作流(管理/示例文件用)。
func (r *Registry) List() []Workflow {
	out := make([]Workflow, 0, len(r.workflows))
	for _, w := range r.workflows {
		out = append(out, w)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}
