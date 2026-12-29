# AI 壁纸工坊

[中文](README.md) | [English](README.en.md)

> 每小时,桌面自己变好看。AI 为你一个人出图、自动换壁纸的 Windows 工具。

<p align="center">
  <img src="site/assets/demo-roadtrip.jpg" width="49%" />
  <img src="site/assets/demo-xianxia.jpg" width="49%" />
</p>
<p align="center"><sub>以上均为项目实际出图: 提示词由云端 LLM 结合用户画像与历史自动规划</sub></p>

**AI 壁纸工坊**不是一个壁纸图库,而是一台为你一个人工作的壁纸生成器:
Windows 计划任务每小时静默触发一次 → 云端 LLM 结合你的偏好画像与近期历史规划提示词 →
ComfyUI 出图(默认 Z-Image Turbo, 面板可切 Qwen-Image 2.1 / SenseNova U1.6) → 按屏幕物理分辨率适配 → 自动更换桌面壁纸。**你什么都不用做。**

零注册、零登录、无托盘、无常驻进程——关掉窗口,系统里就没有它的进程。

**当前版本: v1.2.18** · 官网 [wa11paper.com](https://wa11paper.com) · 客户端约 14 MB 单文件。

## 下载

| 渠道 | 地址 | 说明 |
| --- | --- | --- |
| 官网 | https://wa11paper.com | 点「下载 Windows 版客户端」即可 |
| Gitee Release(国内推荐) | https://gitee.com/QQ941748/ai-wallpaper-workshop/releases | 下载最新版本的 `AIWallpaper.exe` |
| GitHub Release(备用) | https://github.com/941748/ai-wallpaper-workshop/releases | 同上, 海外访问更快 |

- 系统要求: Windows 10 / 11(64 位) + WebView2 运行时(Win11 自带; 缺失时程序会提示并自动下载安装)。
- 下载后双击 `AIWallpaper.exe` 直接进入设置面板; 首装注册与默认风格包由程序后台静默完成, 开始自动换图。
- **已装用户无需手动升级**: 客户端每次换图时会静默检查更新, 自动下载校验并换装。
- **安卓版**: 官网点「下载安卓版」或 Gitee Release 的 `AIWallpaper-Android-*.apk`; 应用内同样静默检查更新。

## 特性

- **三个开源出图模型, 面板一键切换**: Z-Image Turbo(默认) / Qwen-Image 2.1 / SenseNova U1.6,
  管理面板「出图模型」热切换即时生效; 模板由云端自动下发到出图机(启动 + 每 6 小时同步), 换模型不碰出图机。
- **VIP 不限配额**: 管理面板用户详情一键开关——出图与 LLM 配额全放行(用量照常计数, 统计不断)。
- **多出图机就绪**: 心跳按机器名分台、任务认领记归属、看板逐台显示在线状态; 第二台装同版 aw-agent 即并入领任务, 云端零配置。
- **回退提示词精简**: 大模型超时/失败时改用「风格+题材」精简短语直发给出图机, 不再出现生硬裸标签; 换图等待超时已放宽至 60 秒。
- **大神的审美(官网栏目)**: 管理面板浏览全部生成壁纸、点缩略图看原图、勾选即上官网精选;
  官网滚动墙展示最新推荐, 点开即下(同 IP 十分钟 3 张限流, 引导下载客户端)。
- **偏好即点即生效**: 风格包一键多选 + 五维细选(点一下喜欢、再点一下讨厌) + 自定义关键词, 改动自动保存;
  满意度回访与你的操作信号会触发偏好漂移检测, 静默微调画像。
- **每小时自动更新**: 计划任务触发秒级进程, 出图换图后退出, 无后台驻留。
- **云端 LLM 规划 + 静默降级**: LLM 结合画像、近 10 轮记录与漂移事件规划下一张;
  不可达/超时时自动回退本地加权采样引擎, 用户无感。
- **节日与节气语境**: 二十四节气与主要节日临近时, 画面氛围含蓄呼应(如母亲节以康乃馨色柔光致意), 只渲染氛围、不做文字横幅; 可一键关闭。
- **本地备用池, 断网也能换**: 本机始终储备最多 3 张已生成壁纸, 池子消耗后**按缺额一次补足**(最多一轮 3 张); 断网或出图拥挤时照样秒换。
- **预生成池**: 出图机空闲时提前生成下一轮, 命中时换壁纸仅需十余秒(省去现场出图的约 30 秒)。
- **不打扰**: 安静时段、全屏应用、锁屏统统跳过; 满意度回访走记忆曲线(3→7→15→30→60→90 天封顶), 时点更少但永不消失。
- **隐私友好**: 匿名 token, 零注册; 画像与历史全部留在本机; 出站调用统一走你自托管的云服务。
- **历史收藏与删除同步云端**: 本地每张图都能标红心、删除(旧时间戳留档同样可标), 带云端副本的一并清理, 手机电脑看到同一份收藏。
- **多设备配对一目了然**: 设置页列出全部已配对设备——手机显示型号, PC 显示机器名。
- **换一张有分段进度**: 点「立即换一张」实时出图, 规划 → 云端生成(带秒数)→ 下载 → 设置四段趣味文案轮播。
- **预设风格包, 云端实时增删**: 包只给骨架(五维各挑标签), 细节自己在偏好页细选里微调; 词典由服务端下发, 更新即生效、无需升级客户端; 词条方向词与风格包可在管理看板「提示词」页直接增删改, 保存即生效。
- **轻**: 客户端为 ~14MB 单文件(Go 编译, 内嵌 WebView2 引导器; Win11 自带运行时)。

## 截图

设置面板: 当前壁纸(反馈/立即换一张) → 偏好(五维三态筹码 + 风格包一键勾选) → 历史(本地/云端收藏与召回) → 设置(换图频率/更新/设备同步)。

<p align="center">
  <img src="site/assets/demo-aurora.jpg" width="66%" />
</p>

## 工作原理

```
┌────────── 客户端(Windows 单文件 ~14MB / 安卓 APK)──────────┐
│ 设置面板·历史收藏      计划任务 tick · 断点续传 · 静默自更新    │
│ 本地提示词引擎(LLM 不可达时兜底)   画像 / 漂移信号           │
└────────────────────────┬──────────────────────────────────┘
                 HTTPS(匿名 token, 仅出站)
┌────────────────────────▼──────────────────────────────────┐
│  云服务(Go + SQLite 单二进制, 自托管)                        │
│  匿名注册/配额/限流      LLM 按方向词写提示词(词典面板热编辑)  │
│  出图任务队列(normal/idle)  预生成池·画像历史/收藏·自更新分发 │
└────────────────────────┬──────────────────────────────────┘
            领任务与回报(出图机 aw-agent 主动外拨, 仅出站)
┌────────────────────────▼──────────────────────────────────┐
│  出图机 aw-agent(单文件; 多机横向扩容就绪, 取代 frpc 隧道)    │
│  领任务→模板占位符注入→ComfyUI(三模型任一)→转码上传          │
│  ComfyUI 看门狗自动拉起 · 崩溃自愈 · 版本管理与自动更新      │
└────────────────────────┬──────────────────────────────────┘
                  PUT 直传(国内链路)
┌────────────────────────▼──────────────────────────────────┐
│  阿里云 OSS(私有桶, u/{user}/{W}x{H}/{job}.jpg)           │
│  客户端经签名 URL 302 直下; 云服务只签 URL, 不碰图片字节      │
└──────────────────────────────────────────────────────────┘
```

### 数据路径(接入链路)

```
 新版本客户端(v1.2.13+) ── 直连云端地址 ─────────────────┐
 老版本客户端 ── HTTPS(官方域名) ── 网关中转 ────────────┼──▶ 云服务(Go + SQLite, 唯一数据主库)
 出图机 aw-agent ── SSE 领任务/回报(直连, 仅出站) ───────┤        │
                                                          │        │ 签发 302 签名 URL(不碰图片字节)
 图片字节: 出图机 ── PUT 直传 ──▶ 阿里云 OSS ◀── 签名直下 ─┴────────┘
```

- **数据只有一处**: 无论从哪个入口进来, 都落在同一台云服务的 SQLite(用户/设备/偏好/任务)与 OSS(图片)。
- 客户端自 v1.2.13 起直连云端地址; 官网页面走域名入口, 安装包字节由 Gitee 承载
  (官网按钮 `/go/dl`、`/go/apk` 计数后 302 跳 Gitee, 客户端自更新按 manifest `url` 直下 Gitee), 各入口汇入同一后端。
- **正式域名 wa11paper.com 已完成 ICP 备案**(陕ICP备2026036249号-1, 官网页脚可查), 域名入口切换就绪后
  新老入口合并为一。
- 图片字节永远不经过云服务: 云服务只签发跳转 URL, 上传下载都由出图机与客户端直连 OSS。

### 偏好是怎么"学"到的

1. **细选三态**: 五维词条以服务端词典为准(看板「提示词」页可增删, 双端零发版生效),
   点选"喜欢 / 中立 / 讨厌", 映射为画像权重(0.9 / 0.3 / 0.05); 风格包可一键多选。
2. **漂移检测**: 只采纳真实用户行为(重置偏好、重新应用某张壁纸、调权重、回访选择),
   同向证据积累后微调画像; 不依赖"壁纸存活时长"之类的推测信号, 避免打扰与误判。

## 快速开始

出图链路唯一形态: **客户端 → 云端 → 出图机(aw-agent)**, 无其他模式。

1. 一台服务器(可与出图机同机): 编译运行云服务(见「云服务部署」), 配置 LLM 密钥与 OSS 密钥。
2. 一台出图机: ComfyUI + 消费级 NVIDIA 显卡(约 30 秒/张, 视模型与尺寸),
   再运行 `aw-agent.exe`(见「ComfyUI 准备清单」)——领任务、出图、上传全由它完成, 无需任何入站端口。
   本地部署同理: 出图机侧仍以 aw-agent 作为中间层接入云端。
3. 客户端已预置云服务地址, 双击运行即用。

## 构建

要求: Go 1.22+(windows/amd64)。依赖仅 `lxn/walk`、`golang.org/x/sys`、`golang.org/x/image`、
`golang.org/x/text`、`skip2/go-qrcode`、`modernc.org/sqlite`(纯 Go, 无 CGO)。

```powershell
# 一键构建: 跑测试 → dist\AIWallpaper.exe(GUI 无窗口) + dist\aiwallpaper-cloud.exe
powershell -ExecutionPolicy Bypass -File build.ps1

# 云服务部署到 Linux 服务器时, 构建 Linux 版二进制
$env:AW_BUILD_OS = "linux"; powershell -ExecutionPolicy Bypass -File build.ps1

# 出图机统一代理(领任务渲染 + OSS 上传 + 看门狗 + 自动更新)
go build -trimpath -ldflags "-s -w" -o distw-agent.exe ./aw-agent
```

日常开发:

```powershell
go test ./...     # 全部单元/集成测试(含跨模块端到端: 真实 tick ↔ 真实云服务 ↔ 模拟出图机代理/LLM)
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\AIWallpaper.exe .
```

> 命名说明: 构建产物与对外分发名统一为 `AIWallpaper.exe`
> (即用户在官网 / Release 下载、以及安装后位于 `%LOCALAPPDATA%\AIWallpaper\bin\` 的文件名)。
> 旧版本安装名 `wallpaper.exe` 会在下次计划任务运行时自动迁移。

## 项目结构

```
wallpaper/
├── main.go                       # 无参=GUI(设置面板);--tick=静默单次;--apply-update=换装助手
├── build.ps1                     # 一键构建(测试 → 客户端 → 云服务)
├── assets/workflow_template.json # Z-Image 模板(与 cloud/workflows/tpl/wf-base.json 同源)
├── cloud/workflows/tpl/        # 三模型占位符模板真源(embed 兜底, 启动 seed; aw-agent 自动同步)
├── aw-agent/                    # 出图机统一代理(领任务渲染+OSS上传+看门狗+自动更新)
├── internal/
│   ├── config/                   # 配置与画像读写(%LOCALAPPDATA%\AIWallpaper)
│   ├── taxonomy/                 # 维度类型/常量 + 内嵌种子词典(prompts_default.json, 服务端兜底)
│   ├── prompt/                   # 本地提示词引擎(加权采样/探索/去重/负面词)
│   ├── backend/                  # ImageBackend 接口(cloud 实现 / runninghub 预留)
│   ├── desktop/                  # 分辨率探测/缩放裁切/换壁纸/安静检测/低优先级
│   ├── scheduler/                # 计划任务 XML 生成与 schtasks 注册/删除/立即运行
│   ├── store/                    # 数据目录/文件锁/日志轮转/壁纸留档清理
│   ├── signals/                  # 漂移事件采集(重配置/重选壁纸/调权重/回访选择)
│   ├── cloud/                    # 云服务客户端(注册/取提示词/上报/补传队列)
│   ├── update/                   # 静默自更新(版本查询/下载校验/助手换装)
│   ├── tick/                     # --tick 全流程编排(含满意度回访与自更新)
│   └── ui/                       # Wails Bridge 绑定 + 回访/卸载小窗
├── cloud/                        # 独立云服务(单独编译部署)
│   ├── main.go                   # 装配 + 管理看板 /admin?token=
│   ├── api.go                    # /api/v1 全部接口
│   ├── handlers_agent.go         # 出图机代理协议(claim/rendered/版本上报/模板下发)
│   ├── queue.go                  # 协调器(主动预生成钩子 + 代理卡死回收)
│   ├── prompts.go                # LLM 规划 + 容错解析 + 本地引擎兜底
│   ├── workflows.go              # 出图工作流注册表(白名单)
│   ├── llm/client.go             # OpenAI 兼容 LLM 客户端(默认小米 MiMo)
│   └── store/                    # SQLite: users/prompt_records/signals/jobs/pregen/archive/...
├── site/                         # 官网静态页(推广与客户端下载)
└── docs/screenshots/             # README 截图
```

## 客户端使用

| 运行方式 | 行为 |
| --- | --- |
| 双击运行(无参数) | 直接打开设置面板(首装注册后台静默完成)。**关闭窗口 = 进程立即退出** |
| `AIWallpaper.exe --tick` | 计划任务每小时触发: 无窗口静默出图换壁纸后退出 |
| `AIWallpaper.exe --apply-update ...` | 内部换装助手(静默自更新用, 普通用户无需关心) |

设置面板页签: 当前壁纸(反馈/立即换一张) | 偏好(风格包多选/五维细选/自定义关键词) | 历史(本地/云端收藏、删除、只看收藏) | 设置(间隔/任务修复/更新/设备同步) |
历史(缩略图/重新应用/打开本地图库) | 同步(匿名 user_id/扫码配对新设备) | 更新与回访(版本/更新检查/回访周期)。

以上手工操作(重置偏好、历史页重新应用、调权重)均本地记为漂移事件并上报云端,
作为 LLM 生成下一轮提示词的依据。

数据目录 `%LOCALAPPDATA%\AIWallpaper\`:

```
config.json          主配置(云端地址/相位/安静时段/满意度周期)
profile.json         偏好画像(5 维权重 + 负面片段)
prompt_history.json  最近 200 条出图组合(近 30 条去重)
cloud_queue.json     离线补传队列(最多重试 7 天)
signals.json         待上报的漂移事件
favs.json            本地收藏标记(旧时间戳留档文件的心形)
wallpapers\         壁纸留档(全部保留, 不设上限, 磁盘空间自行管理)
bin\AIWallpaper.exe  首装静默初始化时复制的正式副本
logs\runtime.log     运行日志(1MB × 3 份轮转)
```

卸载: 设置页 → 服务与调度 → 删除计划任务, 然后删除上述目录即可。

## ComfyUI 准备清单

出图由出图机上的 `aw-agent` 领取云端任务后本地渲染, ComfyUI 侧只需:

1. 本机可访问即可: aw-agent 探测 `127.0.0.1` 的 8188/18188 端口,
   **无需对云服务或局域网开放任何入站端口**(frpc 隧道已退役)。
2. 按启用的模型安装对应文件——管理面板切到哪个模型, 出图机就要备齐哪个:

   - **Z-Image Turbo(默认)**:
     - `models/diffusion_models/z_image_turbo_int8_convrot.safetensors`(UNet)
     - `models/text_encoders/qwen_3_4b_fp4_mixed.safetensors`(CLIP, lumina2)
     - `models/vae/ae.safetensors`(VAE)
   - **Qwen-Image 2.1**:
     - `qwen_image_2.1_int8_convrot.safetensors`(UNET) · `qwen3vl_8b_int8_convrot.safetensors`(CLIP)
     - `qwen_image_2.1_vae_bf16.safetensors`(VAE) · ComfyUI 自定义节点 `TextEncodeQwenImage21`
   - **SenseNova U1.6**:
     - `sensenova_u1.6_8b_mot_int8_convrot.safetensors`(checkpoint)
     - `sensenova_u1.6_8b_mot_8step_lora_bf16.safetensors`(8 步 Turbo LoRA)
     - ComfyUI 自定义节点 `SenseNovaConditioning`

3. **工作流模板全自动同步**: 模板真源在云端 `data/workflows/`(三份占位符模板随服务端内嵌 seed),
   aw-agent 启动时与每 6 小时自动拉取落盘为 `{workflow_id}.json`——**换模型、改模板无需手工拷文件**。
   全部模板含 `{{POSITIVE}}/{{NEGATIVE}}/{{WIDTH}}/{{HEIGHT}}/{{SEED}}` 占位符:
   尺寸按设备物理分辨率注入、种子每轮随机(出图机只按 max_side 限宽渲染再放大回物理)。
4. 云端注册表 `data/workflows.json`(管理面板「出图模型」切换的数据源), 格式:

   ```json
   {"default": "wf-base", "list": [
     {"id":"wf-base","name":"Z-Image Turbo 通用","checkpoint":"z_image_turbo_int8_convrot.safetensors","steps":8,"cfg":1},
     {"id":"wf-qwen","name":"Qwen-Image 2.1","checkpoint":"qwen_image_2.1_int8_convrot.safetensors","steps":25,"cfg":1},
     {"id":"wf-sensenova","name":"SenseNova U1.6","checkpoint":"sensenova_u1.6_8b_mot_int8_convrot.safetensors","steps":8,"cfg":1}
   ]}
   ```

   内置三模型自动补入白名单(旧数组格式兼容); 面板切换保存即全链路生效, 无需重启。
5. aw-agent 自带看门狗: 连续心跳失败按 `aw-agent.json` 的 `comfyui_cmd` 自动拉起 ComfyUI
   (启动脚本带端口检测与竞态守卫, 不会重复拉起进程、不弹黑窗); 并定期经 `agent/latest` 检查、自动更新自身。

## 云服务部署

### 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `AW_ADDR` | `:8707` | 监听地址 |
| `AW_DATA` | `./clouddata` | 数据目录(db/成品图/预生成/更新包) |
| `AW_LLM_BASE` | `https://token-plan-cn.xiaomimimo.com/v1` | OpenAI 兼容 LLM 地址(默认小米 MiMo, 可换任意兼容服务) |
| `AW_LLM_KEY` | 空 | LLM 密钥(**仅存服务端**; 留空则提示词回退本地引擎, 仍可出图) |
| `AW_LLM_MODEL` | `mimo-v2.6-flash` | 模型名 |
| `AW_ADMIN_TOKEN` | 空 | 管理看板口令; 为空时看板关闭(404) |
| `AW_SITE` | `/opt/aiwallpaper/site` | 官网静态页目录(内置官网托管) |
| `AW_OSS_AK_ID` / `AW_OSS_AK_SECRET` | 空 | 阿里云 OSS 密钥(**仅存服务端**; 云模式必需——图片存 OSS、签名 URL 直下) |
| `AW_OSS_BUCKET` / `AW_OSS_ENDPOINT` | 空 | OSS 桶名与接入点(如 `oss-cn-hangzhou.aliyuncs.com`) |
| `AW_AGENT_TOKEN` | 空 | 出图机代理 aw-agent 鉴权口令(与 aw-agent.json 同值; 为空时代理接口 503) |
| `AW_QUOTA_GEN_HOUR` / `AW_QUOTA_GEN_DAY` | `10` / `40` | 每用户出图配额(超出返回 429; 安卓另有独立日配额) |
| `AW_QUOTA_ANDROID_DAY` | `40` | 安卓端独立出图日配额(与 PC 分开计数) |
| `AW_QUOTA_LLM_HOUR` / `AW_QUOTA_LLM_DAY` | `10` / `40` | 每用户 LLM 调用配额(双端独立作用域) |

> 配额等数值可用 systemd `EnvironmentFile`(如 `quota.env` drop-in)覆盖——改文件重启即生效, 无需重新编译;
> 密钥类变量也建议放 EnvironmentFile, 避免明文进 unit 文件。

### systemd 部署

```ini
# /etc/systemd/system/aiwallpaper-cloud.service
[Unit]
Description=AI Wallpaper Cloud
After=network.target

[Service]
User=aiwallpaper
WorkingDirectory=/opt/aiwallpaper
Environment=AW_ADDR=127.0.0.1:8707
Environment=AW_DATA=/var/lib/aiwallpaper
Environment=AW_LLM_KEY=<你的 LLM 密钥>
Environment=AW_ADMIN_TOKEN=change-me
# 另需 AW_OSS_*(图片存储) 与 AW_AGENT_TOKEN(代理鉴权), 见上表;
# 密钥建议放 EnvironmentFile drop-in 而非写进本文件
ExecStart=/opt/aiwallpaper/aiwallpaper-cloud
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now aiwallpaper-cloud
```

### nginx 反向代理(可选, 生产环境建议 HTTPS)

```nginx
server {
    listen 443 ssl;
    server_name wallpaper.example.com;
    # ssl_certificate ...; ssl_certificate_key ...;

    client_max_body_size 32m;

    location / {
        proxy_pass http://127.0.0.1:8707;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 120s;
    }
}
```

> 提示: 客户端为 HTTP 轮询; **出图机经 SSE 长连接收任务门铃**——反代需对该路径关闭缓冲:
> `location /api/v1/agent/stream { proxy_pass ...; proxy_buffering off; }`。
> 配对中转页与更新包下载走同一域名(`/d/{code}`、`/releases/`); 官网由云服务内置托管(`AW_SITE`)。

### 管理看板

浏览器访问 `https://<你的域名>/admin?token=<AW_ADMIN_TOKEN>`:
查看全部用户(今日 LLM/出图用量、**VIP 徽标与详情开关**、禁用状态)、最近出图记录、漂移事件、任务队列状态、出图机代理逐台在线状态与版本、官网访问统计(PV/UV/下载, **日/周/月趋势**)；提示词条目与风格包增删改查(方向词/系统提示词/回退短语热编辑, 保存即生效零编译)、**「出图模型」下拉热切换**(Z-Image / Qwen-Image 2.1 / SenseNova U1.6)、**「大神审美」栏目**(全量壁纸分页浏览、点缩略图灯箱看原图、勾选即上官网精选)。

## 客户端版本发布(静默自更新)

1. 递增代码中的版本号(`internal/version/version.go` 的 `Version`, 客户端与云服务共用), 构建新客户端,
   产物重命名为 `AIWallpaper-<version>.exe`。
2. 计算 sha256 与大小, 连同发布说明写入服务端 `releases/manifest.json`:

   ```json
   {
     "version": "1.2.18",
     "file": "AIWallpaper-1.2.18.exe",
     "sha256": "<64 位 hex>",
     "size": 14081024,
     "notes": "换图超时60秒 · 回退提示词精简 · 规划失败跳过",
     "url": "https://gitee.com/QQ941748/ai-wallpaper-workshop/releases/download/v1.2.18/AIWallpaper.exe"
   }
   ```

   - `file`: 相对服务端 `releases/` 目录的文件名(默认下载源)。
   - `url`(可选): **下载源覆盖**。填写后所有客户端(含旧版)立即改从该地址下载,
     无需升级客户端代码——用于切换国内 CDN(如 Gitee 直链)、临时回退备用源或灰度测试。
     留空则用 `<scheme>://<host>/releases/<file>` 的默认地址。
3. 把 exe 放进服务端 `releases/` 目录。**无需其他动作**: 每个 tick 尾部客户端会查询
   `/api/v1/client/latest`, 有新版本即静默下载 → sha256 + 大小校验 → 助手进程
   (`--apply-update`)在 tick 退出后原子换装, 下次 tick 生效。
   任一步失败保留旧版、记日志、下轮重试; 自更新位于换壁纸之后, 绝不中断主线。
4. 同一模式还有两份清单: `releases/manifest-android.json`(安卓 APK, 元数据经 `/api/v1/android/latest` 下发,
   `url` 指 Gitee 资产直链; `/go/apk` 仅作官网按钮的计数中转 302)、
   `releases/manifest-agent.json`(出图机代理 aw-agent, 元数据经 `/api/v1/agent/latest` 下发,
   `url` 指 Gitee 直链, 代理据此自动更新自己)。

## 数据与隐私

- 匿名 `user_id` + 每设备独立 token, 零注册零登录; 不采集任何个人身份信息。
- 云端存储: 按 user_id 的每轮提示词/属性/seed/成败、漂移事件与用量计数(用于偏好演化与配额)。
- 生成图存于阿里云 OSS(私有桶、按用户隔离的 `u/{user}/{W}x{H}/` 分辨率目录), 客户端经一次性签名 URL 直下; 本机留档不设上限(磁盘空间由你自己管理), 云端归档支撑历史浏览与收藏, 用户删除即连带清理云端副本。
- 跨设备同步: 旧设备设置页展示 6 位配对码(5 分钟有效, 一次性), 新设备输入即领回
  `user_id + token + 画像`。
- 更新包仅从 manifest 指定的 HTTPS 地址下载并做 sha256 + 大小校验, 不执行任何其他来源文件。

## FAQ

- **不联网能用吗?** 客户端需能访问云服务; 离线时备用池仍可换图, 联网后自动补传。
- **出图速度与成本?** 消费级显卡(RTX 4060 级)约 30 秒/张, 视模型与尺寸而定;
  每小时一张的频率下, 一台消费级显卡可服务数十位用户。
- **支持哪些 LLM?** 任意 OpenAI 兼容接口(默认小米 MiMo); 不配置密钥时自动使用本地引擎, 功能不残缺。
- **为什么没有托盘/后台进程?** 这是设计红线: 任何时刻要么窗口开着, 要么系统里没有它。
- **支持 macOS / Linux 客户端吗?** 目前仅 Windows(调度承载于计划任务)。
- **内容安全?** 工作流与提示词自带负面词约束; 部署方可在云端按需增加审核环节。

## 开发与验收

- `go test ./...` 全绿(含跨模块端到端: 真实 tick ↔ 真实云服务 ↔ 模拟出图机代理/LLM)
- 双击 `dist\AIWallpaper.exe` 直接打开设置面板, 首装注册计划任务与快捷方式后台完成
- 关窗后 `tasklist | findstr /I AIWallpaper` 无残留; `schtasks /Run /TN AIWallpaper` 静默换图、无窗口
- 断网运行: 保留旧壁纸、事件入补传队列, 恢复后自动补报
- 满意度回访到期弹窗: 满意 → 周期递增; 换个风格 → 立即换图并重置; 稍后 → 顺延 3 天

## License

[AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html) — 你可以自由使用、修改、自托管;
若将修改后的版本作为网络服务提供给他人, 需以相同协议开源你的修改。
