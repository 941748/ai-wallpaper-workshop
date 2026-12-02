// Package taxonomy 定义 5 维偏好属性词典。
// 每个维度的每个值附英文提示词片段(用于 SDXL / Z-Image)与可选负面片段;
// 画像权重、提示词拼装均以本词典为准。
package taxonomy

// Value 一个属性值。
type Value struct {
	ID       string // 英文键(画像与组合引用)
	NameCN   string // 中文名(界面展示)
	Prompt   string // 方向词: 精简方向(给 LLM 润色的参考片段; LLM 失败回退 localCompose 时直拼)
	Negative string // 负面片段(该值"不喜欢"时合入负面提示词, 可为空)
	Menu     string // 素材库(可选): 服装/场景/道具分库枚举, 供 LLM 每轮挑选组合(2026-11-30 词条方向化试点)
}

// Dimension 一个偏好维度。
type Dimension struct {
	ID     string // style | subject | palette | mood | composition
	NameCN string
	Values []Value
}

// DimStyle / DimSubject / ... 维度 ID 常量。
const (
	DimStyle       = "style"
	DimSubject     = "subject"
	DimPalette     = "palette"
	DimMood        = "mood"
	DimComposition = "composition"
)

// BaseNegative 通用负面提示词。
const BaseNegative = "lowres, blurry, jpeg artifacts, watermark, text, signature, " +
	"deformed, disfigured, out of frame, worst quality, low quality, " +
	"plastic skin, oversaturated, deformed hands, extra fingers, fused fingers, mutated hands, " +
	"deformed arms, deformed legs, malformed limbs, extra limbs, bad anatomy"

// QualitySuffix 正向提示词质量后缀。
const QualitySuffix = "high detail, sharp focus, professional composition, 4k wallpaper"

// Dimensions 5 维词典(顺序即提示词拼装顺序)。
var Dimensions = []Dimension{
	{
		ID: DimStyle, NameCN: "风格",
		Values: []Value{
			{ID: "realism", NameCN: "摄影写实", Prompt: "photorealistic, highly detailed photograph, natural lighting",
				Negative: "illustration, cartoon, painting"},
			{ID: "ink", NameCN: "水墨国风", Prompt: "traditional chinese ink wash painting, shuimo style, elegant brush strokes, xuan paper texture"},
			{ID: "watercolor", NameCN: "水彩", Prompt: "delicate watercolor painting, soft washes, pigment bleeding, textured paper"},
			{ID: "minimal", NameCN: "极简", Prompt: "minimalist design, clean composition, generous negative space, flat tones"},
			{ID: "oil", NameCN: "厚涂油画", Prompt: "impasto oil painting, thick textured brushstrokes, expressive palette knife work"},
			{ID: "anime", NameCN: "二次元", Prompt: "anime style, japanese animation art, vibrant cel shading, clean linework",
				Negative: "photorealistic, realistic photograph"},
			{ID: "anime3d", NameCN: "3D动漫", Prompt: "3d anime render, stylized 3d character, cinematic cg lighting"},
			{ID: "donghua3d", NameCN: "国漫3D半写实精致五官", Prompt: "chinese donghua 3d animation style, semi-realistic rendering, refined delicate facial features, gorgeous detailed face, cinematic cg quality",
				Negative: "3d cg donghua character, stylized 3d render"},
			{ID: "chibi", NameCN: "Q版", Prompt: "chibi q-version style, cute big-head small-body character, kawaii proportions",
				Negative: "chibi, oversized big head, small childlike proportions"},
			{ID: "film", NameCN: "复古胶片", Prompt: "retro film photography, 90s kodak film grain, nostalgic analog aesthetic"},
			{ID: "jpstyle", NameCN: "日系写真", Prompt: "japanese-style photography, airy overexposed tones, soft focus"},
			{ID: "pixel", NameCN: "像素风", Prompt: "pixel art, retro game graphics, 16-bit style"},
			{ID: "impressionist", NameCN: "印象派", Prompt: "impressionist painting, soft luminous light, visible brushstrokes, monet style"},
			{ID: "lowpoly", NameCN: "低多边形", Prompt: "low-poly 3d render, faceted geometric style"},
			{ID: "clay", NameCN: "黏土定格", Prompt: "claymation stop-motion style, hand-crafted clay figures, playful"},
			{ID: "papercut", NameCN: "剪纸皮影", Prompt: "chinese paper-cut art, layered shadow puppet style"},
			{ID: "flat", NameCN: "扁平插画", Prompt: "flat illustration, children's picture book style, clean shapes"},
			{ID: "neochinese", NameCN: "新中式", Prompt: "modern chinese aesthetic, elegant contemporary oriental design"},
			{ID: "neonart", NameCN: "霓虹光绘", Prompt: "neon light painting, glowing light trails, luminous long-exposure photography"},
		},
	},
	{
		ID: DimSubject, NameCN: "题材",
		Values: []Value{
			{ID: "citynight", NameCN: "城市夜景", Prompt: "city skyline at night, glowing windows, urban nightscape"},
			{ID: "space", NameCN: "星空宇宙", Prompt: "deep space, starfield, nebula clouds, distant galaxy, cosmic vista"},
			{ID: "abstract", NameCN: "抽象几何", Prompt: "abstract geometric forms, flowing shapes, modern art"},
			{ID: "plants", NameCN: "植物花卉", Prompt: "lush botanical close-up, blooming flowers, delicate foliage detail"},
			{ID: "male", NameCN: "男性人像", Prompt: "portrait of a stylish man, masculine fashion photography"},
			{ID: "careerwoman", NameCN: "职业女性", Prompt: "portrait of a professional career woman, business attire, confident elegant presence"},
			{ID: "fashionwoman", NameCN: "时尚女性", Prompt: "portrait of a gorgeous stylish woman with celebrity screen presence, glamorous magazine-cover editorial photography, flawless makeup, delicate refined facial features, captivating elegant beauty"},
			{ID: "child", NameCN: "可爱小孩", Prompt: "portrait of a cute child, innocent joyful scene"},
			{ID: "moto", NameCN: "摩托机车", Prompt: "motorcycle, powerful motorbike, dynamic automotive photography"},
			{ID: "racecar", NameCN: "赛车", Prompt: "racing car, motorsport scene, track day action"},
			{ID: "supercar", NameCN: "超跑", Prompt: "luxury supercar, sleek exotic sports car"},
			{ID: "jet", NameCN: "战斗机", Prompt: "fighter jet, military aircraft in flight, aviation photography"},
			{ID: "mecha", NameCN: "机甲", Prompt: "mecha robot, giant sci-fi robot, detailed mechanical armor"},
			{ID: "cyberpunk", NameCN: "赛博朋克", Prompt: "cyberpunk style, neon-lit futuristic cityscape, sci-fi atmosphere"},
			{ID: "steampunk", NameCN: "蒸汽朋克", Prompt: "steampunk style, brass gears, steam machinery, victorian sci-fi"},
			{ID: "food", NameCN: "美食", Prompt: "delicious gourmet food, appetizing culinary photography"},
			{ID: "stilllife", NameCN: "静物花果", Prompt: "cozy still life, fresh flowers and fruit arrangement, ceramic vase, soft natural window light"},
			{ID: "dessert", NameCN: "甜点茶歇", Prompt: "dessert still life, cake and fresh berries, afternoon tea, warm cozy light"},
			{ID: "machine", NameCN: "精巧机械", Prompt: "intricate mechanical device, precision machinery, gears and cogs"},
			{ID: "building", NameCN: "建筑", Prompt: "architectural photography, impressive building, geometric facade"},
			{ID: "aurora", NameCN: "极光", Prompt: "aurora borealis, northern lights dancing over landscape"},
			{ID: "cloudsea", NameCN: "云海", Prompt: "sea of clouds above mountain peaks, dreamy aerial view"},
			{ID: "ocean", NameCN: "海洋", Prompt: "ocean seascape, tropical sandy beach, palm-lined coastline, gentle turquoise waves"},
			{ID: "paradise", NameCN: "度假圣地", Prompt: "world-class vacation paradise, water as clear and luminous as agate or gemstone, crystal turquoise lagoon or alpine lake, pristine idyllic scenery"},
			{ID: "sport", NameCN: "运动", Prompt: "sports action scene, dynamic athlete in motion"},
			{ID: "xianxia", NameCN: "仙侠意境", Prompt: "xianxia immortal fantasy, elegant cultivator in flowing hanfu, ethereal qi and glowing runes, cinematic lighting, epic scale, 8k resolution, photorealistic", Menu: "clothing: flowing white immortal hanfu, feathered daoist robe, black sect cultivation robe, silk gown with jade sash, translucent gauze outer robe; scene: misty sacred peaks, celestial palace in clouds, bamboo forest hermitage, waterfall grotto, lantern-lit cliffside temple, ancient sect courtyard; pose: standing gracefully on a flying sword, sitting in meditation, playing a bamboo flute, holding a glowing paper talisman, reading an ancient cultivation scroll, walking through falling petals; props: flying sword, jade wine gourd, bamboo flute, glowing paper talisman, ancient cultivation scroll, spiritual beast companion; atmosphere: ethereal qi swirling, glowing runes forming protective circles, soft dappled sunlight, dramatic chiaroscuro lighting, serene and mystical atmosphere, golden hour glow"},
			{ID: "spaceship", NameCN: "太空飞船", Prompt: "spaceship, sci-fi starship, futuristic spacecraft"},
			{ID: "train", NameCN: "火车飞机", Prompt: "train or airplane, transportation photography, travel scene"},
			{ID: "oldstreet", NameCN: "老街巷", Prompt: "ancient alley, old street with lanterns, nostalgic townscape"},
			{ID: "seasons", NameCN: "四季", Prompt: "seasonal scenery, cherry blossom spring or autumn foliage or winter snow"},
			{ID: "fluid", NameCN: "流体艺术", Prompt: "fluid art, liquid abstract paint, swirling colors"},
			{ID: "music", NameCN: "乐器音乐", Prompt: "musical instrument close-up, live music stage, concert atmosphere"},
			{ID: "street", NameCN: "街景", Prompt: "lively city street scene, modern urban street photography, candid daily life"},
			{ID: "cafe", NameCN: "咖啡厅", Prompt: "cozy cafe interior, coffee shop ambience, warm inviting light"},
			{ID: "undersea", NameCN: "海底世界", Prompt: "deep underwater world, coral reef, exotic fish, blue ambient light"},
			{ID: "lake", NameCN: "湖泊", Prompt: "serene lake landscape, turquoise mineral pools, water as clear and luminous as agate or gemstone, mirror-like water reflections, tranquil shoreline"},
			{ID: "grassland", NameCN: "草原", Prompt: "vast grassland prairie, rolling green hills, herds grazing under big open sky"},
			{ID: "desert", NameCN: "沙漠戈壁", Prompt: "desert gobi landscape, golden sand dunes, arid canyon and rock formations"},
			{ID: "mistforest", NameCN: "晨雾森林", Prompt: "misty forest at dawn, fog drifting through tall trees, ethereal morning light"},
			{ID: "sunsetcloud", NameCN: "晚霞火烧云", Prompt: "burning sunset clouds, dramatic fiery sky at dusk, crimson and gold cloud formations"},
			{ID: "snowmountain", NameCN: "雪山", Prompt: "snow-capped mountain peak, alpine winter scenery, majestic glacier view"},
			{ID: "stream", NameCN: "溪谷瀑布", Prompt: "lush jungle stream, mossy rainforest, cascading waterfall, misty green wilderness"},
			{ID: "guzhuang", NameCN: "唐装美人", Prompt: "portrait of a chinese woman in tang dynasty hanfu, imperial court elegance, luxurious graceful mood", Menu: "clothing: ornate embroidered silk robes, off-shoulder hanfu drape, sheer fabric with bare shoulders, pleated silk skirt with gold trim, flowing pei-bo shawl; scene: palace hall, courtyard garden, lantern-lit corridor, painted screen chamber; props: jade hair ornaments, golden hairpin, folded silk fan, tea ceremony set"},
			{ID: "sunshineboy", NameCN: "阳光少年", Prompt: "portrait of a sunny cheerful teenage boy, warm golden sunlight, bright wholesome smile, casual summer style"},
			{ID: "nextdoorgirl", NameCN: "纯欲清纯", Prompt: "portrait of a gorgeous young adult woman with pure desire aesthetic, fresh pure charm, innocent yet alluring presence, youthful college-age beauty, delicate flawless skin, soft natural makeup, captivating gentle gaze"},
			{ID: "homelife", NameCN: "居家少女", Prompt: "young adult woman relaxing at home, cozy domestic daily life, warm intimate atmosphere", Menu: "clothing: silk pajama set, cotton loungewear, silky camisole, oversized t-shirt; scene: study room, dining room, living room sofa, balcony; props: vintage book, black coffee, bouquet of fresh flowers, dried flowers, vinyl record"},
			{ID: "campus", NameCN: "校园清纯", Prompt: "young adult woman on a sunny college campus, fresh youthful vibe"},
			{ID: "cat", NameCN: "猫", Prompt: "cute domestic cat, soft fur, bright curious eyes, adorable expression, photorealistic, high detail, soft lighting", Menu: "breed: fluffy persian cat, sleek siamese cat, round-faced british shorthair, playful ragdoll cat, elegant maine coon, orange tabby garfield cat with lazy expression, russian blue cat with silver-tipped fur; pose: curled up sleeping, stretching lazily, pouncing playfully, sitting upright alert, grooming fur; scene: cozy windowsill, sunlit garden, cluttered desk, soft blanket, wooden bookshelf; props: yarn ball, feather toy, cardboard box, ceramic food bowl, soft plush mouse; atmosphere: warm afternoon sunlight, soft morning glow, cozy indoor lighting, dreamy bokeh background, playful dynamic energy"},
			{ID: "dog", NameCN: "狗", Prompt: "lovable pet dog, warm friendly expression, fluffy fur, photorealistic, high detail, soft lighting", Menu: "breed: golden retriever, corgi with short legs, fluffy pomeranian, loyal labrador retriever, elegant poodle, intelligent border collie with black and white coat; pose: wagging tail happily, sitting obediently, running energetically, lying down resting, looking up expectantly; scene: green grassy park, cozy living room, sandy beach, forest trail, front porch; props: red ball, rope toy, dog bone, water bowl, leash; atmosphere: bright sunny day, golden hour glow, playful outdoor energy, calm indoor atmosphere, joyful dynamic motion"},
			{ID: "forest", NameCN: "晨雾森林", Prompt: "misty forest, morning sunbeams through trees"},
			{ID: "sunset", NameCN: "晚霞火烧云", Prompt: "dramatic sunset sky, fiery glowing clouds"},
			{ID: "highway", NameCN: "公路旅行", Prompt: "open highway to the horizon, road trip scenery"},
			{ID: "moon", NameCN: "月夜星辉", Prompt: "full moon night sky, starry moonlit scene"},
			{ID: "camping", NameCN: "露营篝火", Prompt: "camping tent and campfire under the stars"},
			{ID: "study", NameCN: "文艺书房", Prompt: "cozy book-lined study, soft reading light"},
		},
	},
	{
		ID: DimPalette, NameCN: "色调",
		Values: []Value{
			{ID: "cool", NameCN: "冷蓝青", Prompt: "cool blue-teal color palette, cyan and deep blue tones"},
			{ID: "warm", NameCN: "暖阳橙", Prompt: "warm orange and golden amber palette, sunset glow tones"},
			{ID: "dark", NameCN: "暗黑氛围", Prompt: "dark moody palette, deep shadows, low-key lighting"},
			{ID: "morandi", NameCN: "低饱和莫兰迪", Prompt: "muted morandi color palette, desaturated soft tones, dusty pastel"},
			{ID: "neon", NameCN: "高饱和霓虹", Prompt: "vibrant neon saturated palette, electric magenta and cyan glow"},
			{ID: "pastel", NameCN: "柔和粉彩", Prompt: "soft pastel palette, gentle pink and cream tones, airy"},
			{ID: "monochrome", NameCN: "黑白单色", Prompt: "monochrome black and white palette, rich tonal contrast"},
			{ID: "softwhite", NameCN: "低饱和柔白", Prompt: "high-key soft white palette, airy low-saturation tones"},
		},
	},
	{
		ID: DimMood, NameCN: "情绪",
		Values: []Value{
			{ID: "serene", NameCN: "宁静", Prompt: "serene and tranquil atmosphere, calm and peaceful mood"},
			{ID: "majestic", NameCN: "壮阔", Prompt: "majestic and grand atmosphere, epic scale, awe-inspiring vista"},
			{ID: "cozy", NameCN: "温馨", Prompt: "cozy warm atmosphere, intimate and welcoming mood"},
			{ID: "mysterious", NameCN: "神秘", Prompt: "mysterious atmosphere, enigmatic and ethereal mood"},
			{ID: "vibrant", NameCN: "活力", Prompt: "vibrant energetic atmosphere, lively and dynamic mood"},
			{ID: "dreamy", NameCN: "梦幻", Prompt: "dreamy ethereal atmosphere, soft glow, surreal floating light, gentle fantasy mood"},
			{ID: "healing", NameCN: "治愈", Prompt: "gentle comforting atmosphere, soft warm light, heartfelt calm joy, soothing mood"},
			{ID: "melancholy", NameCN: "忧郁", Prompt: "melancholic wistful mood, quiet blue sorrow, bittersweet rain atmosphere"},
			{ID: "solitude", NameCN: "孤寂", Prompt: "solitary contemplative mood, lone stillness, quiet introspection"},
			{ID: "passionate", NameCN: "热烈", Prompt: "passionate intense mood, fiery dramatic energy, bold emotion"},
			{ID: "story", NameCN: "故事感", Prompt: "cinematic storytelling mood, narrative atmosphere, emotional depth, film still with a story"},
		},
	},
	{
		ID: DimComposition, NameCN: "构图",
		Values: []Value{
			{ID: "wide", NameCN: "广角全景", Prompt: "ultra-wide panoramic view, expansive horizon, deep depth of field"},
			{ID: "macro", NameCN: "微距特写", Prompt: "macro close-up shot, extreme fine detail"},
			{ID: "centered", NameCN: "居中式极简", Prompt: "centered minimalist composition, symmetrical balance"},
			{ID: "thirds", NameCN: "三分法", Prompt: "rule of thirds composition, balanced subject placement"},
			{ID: "silhouette", NameCN: "剪影", Prompt: "dramatic silhouette against glowing sky, backlit subject"},
			{ID: "cinematic", NameCN: "电影级打光", Prompt: "cinematic film lighting, dramatic key light, soft rim light, professional hollywood color grading"},
			{ID: "closeup", NameCN: "人物特写", Prompt: "portrait close-up, face detail, shallow depth of field"},
			{ID: "aerial", NameCN: "俯瞰航拍", Prompt: "aerial top-down view, bird's-eye perspective"},
			{ID: "depth", NameCN: "纵深层次", Prompt: "layered depth composition, foreground midground background layers, immersive perspective"},
			{ID: "framing", NameCN: "前景框架", Prompt: "natural frame composition, foreground framing element"},
			{ID: "lowangle", NameCN: "仰视", Prompt: "low-angle worm's-eye view, towering upward perspective"},
			{ID: "topdown", NameCN: "俯拍斜角", Prompt: "top-down angled shot, diagonal composition"},
		},
	},
}

// DefaultPackName 全新用户默认风格包(避免空白起步, 可再自行调整或清空)。
// 双端首装共用: PC FirstRunSetup 显式落盘; 服务端注册时写入画像快照(安卓无本地画像靠它下发)。
const DefaultPackName = "治愈日常"

// Pack 预设风格包: 单值骨架(风格/题材/色调/情绪各 1, 构图 1~3, 2026-11-27 定稿)——
// 包只给最小基线, 细节维度由用户在 5 维问卷自己微调扩充;
// 出图按包整体采样(一图一包), 绝不跨包拆混关键词。
type Pack struct {
	Name        string   // 界面按钮文案
	Style       []string // 风格值 ID(单值)
	Subject     []string // 题材值 ID(单值)
	Palette     []string // 色调值 ID(单值)
	Mood        []string // 情绪值 ID(单值)
	Composition []string // 构图值 ID(1~3, 由题材反推镜头/场景)
}

// Values 返回该包在指定维度的值 ID 列表; 未知维度返回 nil。
func (p Pack) Values(dimID string) []string {
	switch dimID {
	case DimStyle:
		return p.Style
	case DimSubject:
		return p.Subject
	case DimPalette:
		return p.Palette
	case DimMood:
		return p.Mood
	case DimComposition:
		return p.Composition
	}
	return nil
}

// PresetPacks 九包单值骨架(2026-11-27 负责人定稿: 风格1·题材1·色调1·情绪1·构图1~3;
// 包是骨架, 其余维度由用户在 5 维问卷微调扩充。2026-11-10 的多值结构作废)。
var PresetPacks = []Pack{
	{Name: "潮酷未来",
		Style:       []string{"neonart"},
		Subject:     []string{"cyberpunk"},
		Palette:     []string{"neon"},
		Mood:        []string{"vibrant"},
		Composition: []string{"thirds"}},
	{Name: "国风仙侠",
		Style:       []string{"ink"},
		Subject:     []string{"xianxia"},
		Palette:     []string{"morandi"},
		Mood:        []string{"serene"},
		Composition: []string{"wide", "closeup"}},
	{Name: "国漫3D",
		Style:       []string{"donghua3d"},
		Subject:     []string{"nextdoorgirl"},
		Palette:     []string{"cool"},
		Mood:        []string{"story"},
		Composition: []string{"closeup", "thirds", "cinematic"}},
	{Name: "写实美女",
		Style:       []string{"realism"},
		Subject:     []string{"nextdoorgirl"},
		Palette:     []string{"dark"},
		Mood:        []string{"story"},
		Composition: []string{"closeup", "thirds", "topdown"}},
	{Name: "治愈日常",
		Style:       []string{"jpstyle"},
		Subject:     []string{"stilllife"},
		Palette:     []string{"softwhite"},
		Mood:        []string{"healing"},
		Composition: []string{"closeup", "thirds", "cinematic"}},
	{Name: "心如止水",
		Style:       []string{"realism"},
		Subject:     []string{"paradise"},
		Palette:     []string{"cool"},
		Mood:        []string{"serene"},
		Composition: []string{"centered", "wide"}},
	{Name: "自然风光",
		Style:       []string{"realism"},
		Subject:     []string{"snowmountain"},
		Palette:     []string{"warm"},
		Mood:        []string{"dreamy"},
		Composition: []string{"wide", "aerial", "cinematic"}},
	{Name: "阳光运动",
		Style:       []string{"film"},
		Subject:     []string{"sport"},
		Palette:     []string{"warm"},
		Mood:        []string{"vibrant"},
		Composition: []string{"thirds"}},
	{Name: "插画小品",
		Style:       []string{"flat"},
		Subject:     []string{"plants"},
		Palette:     []string{"pastel"},
		Mood:        []string{"healing"},
		Composition: []string{"centered"}},
}

// PackByName 按名称取风格包; 不存在返回 nil(兼容旧档里的失效包名)。
func PackByName(name string) *Pack {
	for i := range PresetPacks {
		if PresetPacks[i].Name == name {
			return &PresetPacks[i]
		}
	}
	return nil
}

// MigrateWeights 画像权重键归位迁移(2026-11-27 方案一维度归位):
// 赛博朋克/蒸汽朋克 风格→题材, 电影级打光 色调→构图。
// 旧键存在时搬到新键(新键不可能先存在——挪维前该值不在目标维), 删旧键; 幂等可重入。
// Disliked 存的是提示词片段、Packs 存包名, 均不涉及键位, 无需迁移。
// 调用方: PC config.LoadProfile / 服务端 store.LoadProfileSnapshot。
func MigrateWeights(w map[string]float64) {
	if w == nil {
		return
	}
	moves := [][2]string{
		{"style/cyberpunk", "subject/cyberpunk"},
		{"style/steampunk", "subject/steampunk"},
		{"palette/cinematic", "composition/cinematic"},
	}
	for _, m := range moves {
		if v, ok := w[m[0]]; ok {
			if _, exists := w[m[1]]; !exists {
				w[m[1]] = v
			}
			delete(w, m[0])
		}
	}
}

// Get 按 ID 取维度; 不存在返回 nil。
func Get(dimID string) *Dimension {
	for i := range Dimensions {
		if Dimensions[i].ID == dimID {
			return &Dimensions[i]
		}
	}
	return nil
}

// ValueOf 按维度与值 ID 取值; 不存在返回 nil。
// ValueOf 在内置词典中查维度值。
func ValueOf(dimID, valID string) *Value {
	return ValueOfIn(Dimensions, dimID, valID)
}

// ValueOfIn 在给定词典中查维度值(dict=服务端运行时合成词典; nil 回退内置)。
func ValueOfIn(dict []Dimension, dimID, valID string) *Value {
	if dict == nil {
		dict = Dimensions
	}
	for i := range dict {
		if dict[i].ID != dimID {
			continue
		}
		for j := range dict[i].Values {
			if dict[i].Values[j].ID == valID {
				return &dict[i].Values[j]
			}
		}
		return nil
	}
	return nil
}

// NameCN 返回 "维度-值" 的中文描述(界面展示用)。
func NameCN(dimID, valID string) string {
	return NameCNIn(Dimensions, dimID, valID)
}

// NameCNIn 在给定词典中查 "维度-值" 中文描述(dict=nil 回退内置; 查不到回退原键)。
func NameCNIn(dict []Dimension, dimID, valID string) string {
	if dict == nil {
		dict = Dimensions
	}
	for i := range dict {
		if dict[i].ID != dimID {
			continue
		}
		for _, v := range dict[i].Values {
			if v.ID == valID {
				return dict[i].NameCN + "-" + v.NameCN
			}
		}
		return valID
	}
	return valID
}
