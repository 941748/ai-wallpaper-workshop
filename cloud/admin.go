package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wallpaper/cloud/store"
	"wallpaper/internal/survey"
	"wallpaper/internal/taxonomy"
)

//go:embed echarts.min.js
var echartsJS []byte

// ---------- 管理看板(2026-11-06 P0 改版: 分页签 + ECharts 自托管) ----------

var adminTmpl = template.Must(template.New("admin").Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.App}} 管理看板</title>
<style>
:root{--bg:#0f172a;--card:#1e293b;--line:#334155;--fg:#e2e8f0;--muted:#94a3b8;--acc:#7dd3fc}
*{box-sizing:border-box}
body{font-family:system-ui;margin:0;background:var(--bg);color:var(--fg)}
header{display:flex;align-items:center;gap:18px;padding:12px 22px;border-bottom:1px solid var(--line);position:sticky;top:0;background:var(--bg);z-index:10;flex-wrap:wrap}
h1{font-size:15px;margin:0;font-weight:600}
nav{display:flex;gap:4px}
nav button{background:none;border:none;color:var(--muted);padding:8px 15px;font-size:14px;cursor:pointer;border-radius:8px}
nav button.on{background:var(--card);color:var(--acc);font-weight:600}
main{padding:18px 22px;max-width:1460px;margin:0 auto}
section{display:none}section.on{display:block}
h2{font-size:13px;color:var(--muted);margin:22px 0 10px;font-weight:600}
.note{font-size:12px;color:#64748b;margin:-4px 0 8px}
.kpis{display:flex;flex-wrap:wrap;gap:10px}
.kpi{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:12px 16px;min-width:118px}
.kpi .v{font-size:20px;font-weight:700;margin-top:3px}
.kpi .l{font-size:12px;color:var(--muted)}
.kpi .d{font-size:11px;color:#64748b;margin-top:2px}
.kpi .d.up{color:#4ade80}.kpi .d.down{color:#f87171}
.charts{display:grid;grid-template-columns:repeat(auto-fit,minmax(430px,1fr));gap:12px}
.chart{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:12px 14px}
.chart h3{margin:0 0 4px;font-size:13px;color:var(--muted);font-weight:600}
.chart .box{height:270px}
.scroll{max-height:560px;overflow:auto;border:1px solid var(--line);border-radius:12px}
table{border-collapse:collapse;width:100%;font-size:12.5px}
td,th{border-bottom:1px solid var(--line);padding:7px 10px;text-align:left;vertical-align:top}
th{background:#243447;color:var(--muted);font-weight:600;position:sticky;top:0;z-index:1}
tr:last-child td{border-bottom:none}
tbody tr:hover{background:#1a2740}
code{color:var(--acc)}
.mut{color:#64748b}.top{color:#4ade80}.bad{color:#f87171}
.vipb{display:inline-block;font-size:11px;font-weight:700;color:#8a6d1a;background:#fdf3d0;border:1px solid #e8d48b;border-radius:4px;padding:0 6px;letter-spacing:1px;vertical-align:1px}
.lights{display:flex;gap:10px;flex-wrap:wrap;margin-bottom:14px}
.light{background:var(--card);border:1px solid var(--line);border-radius:999px;padding:6px 15px;font-size:12.5px;display:flex;align-items:center;gap:8px}
.light::before{content:'';width:9px;height:9px;border-radius:50%;flex:none}
.light.ok::before{background:#4ade80}
.light.warn::before{background:#fbbf24}
.light.bad::before{background:#f87171}
a.lnk{color:var(--acc);cursor:pointer;text-decoration:none}
a.lnk:hover{text-decoration:underline}
.drawer{position:fixed;top:0;right:-580px;width:560px;max-width:96vw;height:100vh;background:var(--card);border-left:1px solid var(--line);z-index:50;overflow:auto;transition:right .18s ease;padding:18px 22px}
.drawer.show{right:0}
.drawer .x{position:absolute;top:12px;right:16px;background:none;border:none;color:var(--muted);font-size:20px;cursor:pointer}
.drawer h3{margin:0 40px 2px 0;font-size:15px;word-break:break-all}
.drawer .sub{font-size:12px;color:var(--muted)}
.dsec{margin-top:16px}
.dsec h4{margin:0 0 7px;font-size:12px;color:var(--muted);font-weight:600;letter-spacing:.4px}
.dsec table{background:var(--bg);border-radius:8px;overflow:hidden}
.thumbs{display:grid;grid-template-columns:repeat(4,1fr);gap:7px}
.thumbs img{width:100%;height:78px;object-fit:cover;border-radius:6px;background:#0f172a;border:1px solid var(--line)}
.thumbs .ph{height:78px;display:flex;align-items:center;justify-content:center;font-size:11px;color:#64748b;border:1px dashed var(--line);border-radius:6px}
.chips{display:flex;flex-wrap:wrap;gap:6px}
.chip{background:var(--bg);border:1px solid var(--line);border-radius:999px;padding:3px 11px;font-size:12px}
.chip.dim{color:#64748b}
/* 偏好微调三态筹码(与安卓/PC一致): 中立/喜欢✓/不喜欢✕ + 包覆盖描边 */
.srow{display:flex;flex-wrap:wrap;gap:6px;margin-top:6px}
/* 区块标题: accent 彩色(照 PC card-title), 与白/灰筹码文字一眼分层(负责人2026-12-02: 防混层) */
.slabel{font-size:13px;font-weight:600;color:var(--acc);margin-top:12px}
.schip{background:var(--bg);border:1px solid var(--line);border-radius:999px;padding:4px 12px;font-size:12px;cursor:pointer;color:var(--muted)}
.schip.cov{border-color:var(--acc)}
.schip.like{background:var(--acc);border-color:var(--acc);color:#0f172a;font-weight:600}
.schip.dis{background:#ef4444;border-color:#ef4444;color:#fff;font-weight:600}
/* 五维页签: 照 PC dim-tabs 下划线式(透明底文字+选中 accent 下划线), 与药丸筹码彻底分形 */
.dtabs{display:flex;flex-wrap:wrap;gap:14px;margin-top:12px;border-bottom:1px solid var(--line)}
.ptab{background:none;border:none;padding:5px 2px 7px;font-size:13px;cursor:pointer;color:var(--muted);border-bottom:2px solid transparent;margin-bottom:-1px}
.ptab.on{color:var(--fg);font-weight:600;border-bottom-color:var(--acc)}
.loading{color:var(--muted);font-size:13px;padding:30px 0;text-align:center}
/* ---- 提示词编辑器 ---- */
.row{display:flex;align-items:center}
.tbtn{background:var(--card);border:1px solid var(--line);color:var(--text);border-radius:8px;padding:6px 14px;font-size:13px;cursor:pointer}
.tbtn:hover{border-color:#475569}
.tbtn.pri{background:#2563eb;border-color:#2563eb;color:#fff}
.tbtn.pri:hover{background:#1d4ed8}
.tbtn.danger{color:#f87171;border-color:#7f1d1d}
.tbtn.sm{padding:2px 9px;font-size:12px}
.pta{width:100%;box-sizing:border-box;background:var(--bg);border:1px solid var(--line);color:var(--text);border-radius:8px;padding:10px;font-family:Consolas,Menlo,monospace;font-size:12.5px;line-height:1.55;resize:vertical}
.pti{background:var(--bg);border:1px solid var(--line);color:var(--text);border-radius:8px;padding:6px 10px;font-size:13px}
select.pti,select{background:var(--bg);border:1px solid var(--line);color:var(--text);border-radius:8px;padding:6px 8px;font-size:13px}
.dtab{width:100%;border-collapse:collapse;font-size:13px}
.dtab th{background:var(--bg);color:var(--muted);font-weight:600;text-align:left;padding:8px 10px;position:sticky;top:0}
.dtab td{padding:7px 10px;border-top:1px solid var(--line);vertical-align:top}
.dtab tr:hover td{background:rgba(148,163,184,.05)}
.badge{display:inline-block;padding:1px 8px;border-radius:999px;font-size:11px;font-weight:600}
.badge.b-new{background:#052e16;color:#4ade80}
.badge.b-chg{background:#422006;color:#fbbf24}
.badge.b-same{background:#1e293b;color:#94a3b8}
.badge.b-del{background:#450a0a;color:#f87171}
.ref-ok{color:#4ade80;font-size:12px}
.ref-warn{color:#f87171;font-size:12px;font-weight:600}
.mut11{color:#64748b;font-size:11px}
.pedit{background:rgba(37,99,235,.06)}
.pedit textarea{min-height:56px}
.modal{position:fixed;inset:0;background:rgba(2,6,23,.72);display:flex;align-items:center;justify-content:center;z-index:90}
.mbox{background:var(--card);border:1px solid var(--line);border-radius:14px;width:min(860px,92vw);max-height:86vh;display:flex;flex-direction:column;box-shadow:0 20px 60px rgba(0,0,0,.5)}
.mtitle{padding:14px 18px;font-weight:700;font-size:15px;border-bottom:1px solid var(--line)}
.mbody{padding:14px 18px;overflow:auto;font-size:13px;line-height:1.6}
.mact{padding:12px 18px;border-top:1px solid var(--line);display:flex;justify-content:flex-end;gap:10px}
.diff-old{background:#450a0a;color:#fca5a5;padding:1px 6px;border-radius:4px;white-space:pre-wrap;font-family:Consolas,monospace;font-size:12px}
.diff-new{background:#052e16;color:#86efac;padding:1px 6px;border-radius:4px;white-space:pre-wrap;font-family:Consolas,monospace;font-size:12px}
.diff-ctx{color:var(--muted);font-family:Consolas,monospace;font-size:12px;white-space:pre-wrap}
.sump{background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:8px 10px;margin-top:8px}
/* 官网访问趋势粒度切换(日/周/月) */
.stg{display:inline-flex;gap:6px;margin-left:10px;vertical-align:2px}
.stg button{background:none;border:1px solid var(--line);color:var(--muted);font-size:12px;padding:1px 11px;cursor:pointer;border-radius:6px}
.stg button.on{border-color:var(--acc);color:var(--acc);font-weight:700}
/* 大神审美: 缩略图网格 + 灯箱看原图 */
.pkgrid{display:grid;grid-template-columns:repeat(auto-fill,minmax(170px,1fr));gap:12px}
.pkcard{position:relative;border:1px solid var(--line);border-radius:8px;overflow:hidden;background:var(--card);cursor:pointer}
.pkcard img{display:block;width:100%;aspect-ratio:3/2;object-fit:cover;background:#0b0f1a}
.pkcard .pkinfo{display:flex;justify-content:space-between;align-items:center;padding:6px 8px;font-size:11px;color:var(--muted)}
.pkcard .pkinfo input{accent-color:var(--acc);width:15px;height:15px;cursor:pointer}
.pkcard.on{border-color:var(--acc);box-shadow:0 0 0 1px var(--acc)}
.pkbox{position:fixed;inset:0;z-index:60;background:rgba(4,7,13,.94);display:flex;flex-direction:column;align-items:center;justify-content:center;padding:26px}
.pkbox[hidden]{display:none}
.pkbox img{max-width:min(92vw,1400px);max-height:66vh;object-fit:contain;border:1px solid var(--line);background:#000}
.pkx{position:absolute;top:14px;right:20px;font-size:30px;background:none;border:none;color:#cfd8e6;cursor:pointer}
.pkarr{position:absolute;top:50%;transform:translateY(-50%);font-size:44px;background:rgba(255,255,255,.06);border:1px solid var(--line);color:#e8edf6;width:52px;height:76px;cursor:pointer;border-radius:8px}
.pkarr:hover{background:rgba(255,255,255,.14)}
#pkL{left:18px}#pkR{right:18px}
.pkmeta{margin-top:12px;display:flex;flex-direction:column;align-items:center;gap:8px;color:var(--muted);font-size:13px;max-width:min(92vw,1400px);width:100%}
.pkrow{display:flex;gap:22px;align-items:center;flex-wrap:wrap;justify-content:center}
.pkmeta label{cursor:pointer;color:var(--fg)}
.pkprompt{width:100%;max-height:22vh;overflow-y:auto;white-space:pre-wrap;word-break:break-word;line-height:1.65;text-align:center;color:#dbe4f0;padding:8px 12px;border:1px solid rgba(255,255,255,.14);border-radius:8px;background:rgba(255,255,255,.04)}
.pkprompt[hidden]{display:none}
</style></head><body>
<header>
<h1>{{.App}} 云服务 · v{{.Version}} · 管理看板</h1>
<nav>
<button class="on" data-t="ov">概览</button>
<button data-t="us">用户</button>
<button data-t="op">运营</button>
<button data-t="gn">内容</button>
<button data-t="pk">大神审美</button>
<button data-t="pr">提示词</button>
<button data-t="sy">运维</button>
</nav>
</header>
<main>

<section id="ov" class="on">
<div class="lights" id="lights">
{{range .Lights}}<span class="light {{.State}}">{{.Name}} · {{.Text}}</span>{{end}}
</div>
<div class="kpis">
<div class="kpi"><div class="l">总用户</div><div class="v">{{.KUsers}}</div></div>
<div class="kpi"><div class="l">7 日新增</div><div class="v">{{.KNew7}}</div></div>
<div class="kpi"><div class="l">今日出图</div><div class="v" id="kTodayGen">{{.KTodayGen}}</div><div class="d {{.KTodayGenCls}}" id="kTodayGenD">{{.KTodayGenD}}</div></div>
<div class="kpi"><div class="l">今日成功</div><div class="v" id="kTodayOK">{{.KTodayOK}}</div><div class="d {{.KTodayOKCls}}" id="kTodayOKD">{{.KTodayOKD}}</div></div>
<div class="kpi"><div class="l">出图成功率</div><div class="v" id="kRate">{{.KRate}}</div></div>
<div class="kpi"><div class="l">今日图片下载</div><div class="v" id="kTodayImgDL">{{.KTodayImgDL}}</div><div class="d {{.KTodayImgDLCls}}" id="kTodayImgDLD">{{.KTodayImgDLD}}</div></div>
</div>
<h2>每日出图(近 30 天)</h2>
<div class="charts">
<div class="chart"><div class="box" id="cGen"></div></div>
</div>
<h2>异常区 · 最近失败任务({{len .FailRows}})</h2>
{{if .FailRows}}
<div class="scroll"><table>
<tr><th>失败时间</th><th>job_id</th><th>kind</th><th>error</th></tr>
{{range .FailRows}}<tr><td>{{.At}}</td><td><code>{{.JobID}}</code></td><td>{{.Kind}}</td><td class="bad">{{.Error}}</td></tr>{{end}}
</table></div>
{{else}}
<p class="note" style="color:#4ade80">✓ 近期无失败任务</p>
{{end}}
</section>

<section id="us">
<h2>用户({{len .UserRows}}) · 点「详情」看单用户 360°</h2>
<p class="note">设备 / 配额 / 画像偏好 / 出图缩略图 / 任务流水 / 访问 IP 全在详情抽屉; 按最近出图倒序。</p>
<div class="scroll"><table>
<tr><th>user_id</th><th>设备</th><th>注册</th><th>最近出图</th><th>出图数</th><th>操作</th></tr>
{{range .UserRows}}<tr>
<td><code>{{.UserID}}</code>{{if .VIP}} <span class="vipb">VIP</span>{{end}}{{if .Disabled}} <span class="bad">禁用</span>{{end}}</td>
<td>{{.DevN}}</td>
<td>{{.CreatedAt}}</td><td>{{if .LastAt}}{{.LastAt}}{{else}}<span class="mut">—</span>{{end}}</td>
<td>{{.PromptCount}}</td>
<td><a class="lnk" onclick="openUser('{{.UserID}}')">详情</a> &nbsp; <a href="javascript:void 0" class="bad" style="cursor:pointer" data-uid="{{.UserID}}" onclick="delUser(this.dataset.uid, this)">删除</a></td>
</tr>{{end}}
</table></div>
</section>

<section id="op">
<h2>运营 · 流量与增长</h2>
<div class="kpis">
<div class="kpi"><div class="l">官网 PV(累计)</div><div class="v">{{.KPV}}</div></div>
<div class="kpi"><div class="l">官网 UV(累计)</div><div class="v">{{.KUV}}</div></div>
<div class="kpi"><div class="l">客户端下载(累计)</div><div class="v">{{.KDL}}</div></div>
<div class="kpi"><div class="l">APK 下载(累计)</div><div class="v">{{.KApkDL}}</div></div>
<div class="kpi"><div class="l">壁纸下载(累计)</div><div class="v">{{.KImgDL}}</div></div>
</div>
<div class="charts" style="margin-top:12px">
<div class="chart"><h3>用户增长(累计)</h3><div class="box" id="cGrow"></div></div>
<div class="chart"><h3>官网访问 <span id="stG" class="stg"><button class="on" data-g="day">日</button><button data-g="week">周</button><button data-g="month">月</button></span></h3><div class="box" id="cSite"></div></div>
<div class="chart"><h3>客户端版本分布 · PC(按设备数)</h3><div class="box" id="cVerPC"></div></div>
<div class="chart"><h3>客户端版本分布 · 安卓(按设备数)</h3><div class="box" id="cVerAndroid"></div></div>
</div>
<h2>最近访问事件({{len .SiteEvents}}, 含 IP)</h2>
<div class="scroll"><table>
<tr><th>时间</th><th>类型</th><th>IP</th><th>标识(哈希/user)</th></tr>
{{range .SiteEvents}}<tr><td>{{.TS}}</td><td>{{.Kind}}</td><td>{{.IP}}</td><td><code>{{.IPh}}</code></td></tr>{{end}}
</table></div>
</section>

<section id="gn">
<h2>出图统计</h2>
<div class="charts">
<div class="chart"><h3>每日出图按来源(近 30 天: 池缓冲 / 直出)</h3><div class="box" id="cSrc"></div></div>
<div class="chart"><h3>分辨率 Top10(近 30 天成功)</h3><div class="box" id="cRes"></div></div>
</div>
<h2>最近出图记录({{len .Prompts}})</h2>
<div class="scroll"><table>
<tr><th>时间</th><th>user</th><th>来源</th><th>工作流</th><th>尺寸</th><th>成功</th></tr>
{{range .Prompts}}<tr><td>{{.At}}</td><td><code>{{.User}}</code></td><td>{{.Source}}</td><td>{{.WorkflowID}}</td><td>{{.W}}x{{.H}}</td><td>{{.Success}}</td></tr>{{end}}
</table></div>
<h2>最近漂移/评价事件({{len .Signals}})</h2>
<div class="scroll"><table>
<tr><th>时间</th><th>user</th><th>类型</th><th>详情</th></tr>
{{range .Signals}}<tr><td>{{.At}}</td><td><code>{{.User}}</code></td><td>{{.Type}}</td><td>{{.Detail}}</td></tr>{{end}}
</table></div>
<h2>偏好分析(声明 vs 实际)</h2>
<p class="note">声明=画像快照(用户显式选择, 全部用户聚合); 实际=近 30 天成功出图的组合频次(一图一包采样结果); 点踩=避让清单跨用户计数。</p>
<div class="charts">
<div class="chart"><h3>风格包用户分布(声明)</h3><div class="box" id="cPacks"></div></div>
<div class="chart"><h3>点踩词条 Top10(跨用户)</h3><div class="box" id="cDis"></div></div>
<div class="chart"><h3>实际出图 · 题材 Top10(近 30 天)</h3><div class="box" id="cUseSj"></div></div>
<div class="chart"><h3>实际出图 · 风格 Top10(近 30 天)</h3><div class="box" id="cUseSt"></div></div>
</div>
<h2>声明喜欢 · 分维度 Top10(跨用户计数)</h2>
<div class="charts">
<div class="chart"><h3>风格</h3><div class="box" id="cLkStyle"></div></div>
<div class="chart"><h3>题材</h3><div class="box" id="cLkSj"></div></div>
<div class="chart"><h3>色调</h3><div class="box" id="cLkPal"></div></div>
<div class="chart"><h3>情绪</h3><div class="box" id="cLkMood"></div></div>
<div class="chart"><h3>构图</h3><div class="box" id="cLkComp"></div></div>
</div>
</section>

<section id="pk">
<h2>大神审美 <span class="mut" style="font-size:12px">浏览全部生成壁纸, 点缩略图看原图; 勾选=进官网「大神的审美」栏目(即时生效)</span></h2>
<div class="row" style="margin:6px 0 14px;gap:8px;flex-wrap:wrap;align-items:center">
<select id="pkOnly"><option value="0">全部壁纸</option><option value="1">仅已推荐</option></select>
<input id="pkQ" class="pti" placeholder="搜索提示词 / 组合" style="width:220px">
<button class="tbtn" id="pkSearch">搜索</button>
<span class="mut" style="font-size:12px" id="pkMsg"></span>
</div>
<div class="pkgrid" id="pkGrid"></div>
<div class="row" style="justify-content:center;gap:10px;margin-top:14px;flex-wrap:wrap">
<button class="tbtn" id="pkFirst">首页</button>
<button class="tbtn" id="pkPrev">上一页</button>
<span class="mut" id="pkPage" style="align-self:center">–</span>
<button class="tbtn" id="pkNext">下一页</button>
<button class="tbtn" id="pkLast">尾页</button>
<input id="pkJump" class="pti" type="number" min="1" style="width:78px" placeholder="页码">
<button class="tbtn" id="pkGo">跳转</button>
</div>
<div class="pkbox" id="pkBox" hidden>
<button class="pkx" id="pkClose" title="关闭(Esc)">&times;</button>
<button class="pkarr" id="pkL" title="上一张(&#8249;)">&#8249;</button>
<img id="pkImg" alt="原图预览">
<button class="pkarr" id="pkR" title="下一张(&#8250;)">&#8250;</button>
<div class="pkmeta"><div class="pkrow"><span id="pkMeta"></span><label><input type="checkbox" id="pkPick">推荐到官网</label></div><div class="pkprompt" id="pkPrompt" hidden></div></div>
</div>
</section>

<section id="pr">
<div class="kpis">
<div class="kpi"><div class="l">配置状态</div><div class="v" style="font-size:15px" id="prStatus">加载中…</div></div>
<div class="kpi"><div class="l">系统提示词来源</div><div class="v" style="font-size:15px" id="prSysSrc">—</div></div>
<div class="kpi"><div class="l">备份份数</div><div class="v" id="prBakN">0</div></div>
<div class="kpi"><div class="l">操作</div><div class="v" style="font-size:15px"><button class="tbtn" id="prReload">刷新</button></div></div>
</div>

<h2>系统提示词 <span class="mut" style="font-size:12px">保存前弹 diff 对照确认; 恢复默认=清除自定义回种子终稿</span></h2>
<textarea id="prSys" class="pta" rows="12" spellcheck="false"></textarea>
<div class="row" style="margin:8px 0 18px">
<button class="tbtn pri" id="prSysSave">保存系统提示词</button>
<button class="tbtn" id="prSysReset">恢复默认</button>
<span class="mut" id="prMsg" style="font-size:12px;margin-left:8px"></span>
</div>

<h2>词条 <span class="mut" style="font-size:12px" id="prCount"></span><span class="mut" style="font-size:12px;margin-left:8px" id="prMsg2"></span></h2>
<div class="row" style="margin:6px 0;gap:8px;flex-wrap:wrap;align-items:center">
<select id="prDimF"><option value="">全部维度</option></select>
<select id="prStatF"><option value="">全部状态</option><option value="changed">仅已改</option><option value="added">仅新增</option><option value="same">仅同默认</option></select>
<input id="prSearch" class="pti" placeholder="搜索 ID / 中文名 / prompt" style="width:200px">
<button class="tbtn pri" id="prAdd">+ 新增词条</button>
</div>
<div id="prEditor"></div>
<div class="scroll" style="max-height:430px">
<table class="dtab" id="prTable">
<thead><tr><th style="width:70px">状态</th><th style="width:110px">中文名</th><th style="width:110px">ID</th><th style="width:60px">维度</th><th>方向词</th><th style="width:130px">引用</th><th style="width:110px">操作</th></tr></thead>
<tbody id="prTb"></tbody>
</table>
</div>

<h2>风格包 <span class="mut" style="font-size:12px">五维组合增删改查; 单值骨架=风格/题材/色调/情绪各1, 构图1~3; 保存随整份配置生效</span>
<button class="tbtn pri" id="prPackAdd" style="margin-left:10px">+ 新建风格包</button></h2>
<div class="scroll" style="max-height:320px">
<table class="dtab" id="prPackTable">
<thead><tr><th style="width:140px">包名</th><th>五维取值</th><th style="width:130px">操作</th></tr></thead>
<tbody id="prPackTb"></tbody>
</table>
</div>

<h2>备份 <span class="mut" style="font-size:12px">每次保存前自动备份, 保留最近 10 份</span></h2>
<div class="scroll" style="max-height:200px">
<table class="dtab" id="prBakTable">
<thead><tr><th>文件</th><th style="width:150px">时间</th><th style="width:80px">操作</th></tr></thead>
<tbody id="prBakTb"></tbody>
</table>
</div>
</section>

<section id="sy">
<div class="kpis">
<div class="kpi"><div class="l">schema 版本</div><div class="v">{{.KSchema}}</div></div>
<div class="kpi"><div class="l">数据库大小</div><div class="v" style="font-size:16px">{{.KDB}}</div></div>
<div class="kpi"><div class="l">预生成池(就绪/总)</div><div class="v">{{.KPregen}}</div></div>
<div class="kpi"><div class="l">配额(出图 时/天)</div><div class="v" style="font-size:15px">{{.KQuotaG}}</div></div>
<div class="kpi"><div class="l">配额(LLM 时/天)</div><div class="v" style="font-size:15px">{{.KQuotaL}}</div></div>
<div class="kpi"><div class="l">出图机代理</div><div class="v" style="font-size:15px" id="kAgent">{{.KAgent}}</div></div>
<div class="kpi"><div class="l">任务调度</div><div class="v" style="font-size:15px" id="kSched">{{.KSched}}</div></div>
<div class="kpi"><div class="l">大模型连接</div><div class="v" style="font-size:15px" id="kLLMConn">{{.KLLMConn}}</div></div>
<div class="kpi"><div class="l">套餐余额(Credits)</div><div class="v" style="font-size:15px" id="kLLMBal">{{.KLLMBal}}</div></div>
<div class="kpi"><div class="l">OSS 存储</div><div class="v" style="font-size:15px" id="kKOss">{{.KOss}}</div></div>
<div class="kpi"><div class="l">OSS 连通</div><div class="v" style="font-size:15px" id="kKOssLink">{{.KOssLink}}</div></div>
<div class="kpi"><div class="l">提示词配置(prompts.json)</div><div class="v" style="font-size:15px" id="kPromptsConf">{{.KPROMPTS}}</div></div>
<div class="kpi"><div class="l">出图模型(切换即生效)</div><div class="v" style="font-size:14px"><select id="wfSel" onchange="wfSwitch(this.value)" style="background:var(--bg);color:var(--fg);border:1px solid var(--line);padding:4px 8px;border-radius:6px"><option>加载中…</option></select></div></div>
</div>
<h2>用量(近 7 天)</h2>
<div class="charts"><div class="chart"><h3>LLM / 出图 调用次数</h3><div class="box" id="cUsage"></div></div></div>
<h2>设备({{len .Devices}}, 注册/配对上报)</h2>
<div class="scroll"><table>
<tr><th>device</th><th>类型</th><th>型号/系统</th><th>应用版本</th><th>屏幕</th><th>user</th><th>时间</th></tr>
{{range .Devices}}<tr><td>{{.Device}}</td><td>{{if .Type}}{{.Type}}{{else}}<span class="mut">—</span>{{end}}</td>
<td>{{.Model}}{{if .OS}} {{.OS}} {{.OSVersion}}{{end}}</td><td>{{if .AppVer}}{{.AppVer}}{{else}}<span class="mut">—</span>{{end}}</td>
<td>{{if .ScreenW}}{{.ScreenW}}x{{.ScreenH}}{{else}}<span class="mut">—</span>{{end}}</td>
<td><code>{{.UserID}}</code></td><td>{{.CreatedAt}}</td></tr>{{end}}
</table></div>
<h2>任务队列({{len .Jobs}})</h2>
<div class="scroll"><table>
<tr><th>job_id</th><th>kind</th><th>priority</th><th>status</th><th>error</th></tr>
{{range .Jobs}}<tr><td><code>{{.JobID}}</code></td><td>{{.Kind}}</td><td>{{.Priority}}</td><td>{{.Status}}</td><td>{{.Error}}</td></tr>{{end}}
</table></div>
</section>

</main>

<div class="drawer" id="drawer">
<button class="x" onclick="closeUser()" title="关闭">&times;</button>
<div id="drawer-body"><div class="loading">加载中…</div></div>
</div>

<!-- 提示词编辑器通用确认对话框(系统词 diff / 词条摘要 / 删除风险 / 回滚); 置于 section 外防 display:none 连带隐藏 -->
<div class="modal" id="prModal" style="display:none">
<div class="mbox">
<div class="mtitle" id="prModalTitle"></div>
<div class="mbody" id="prModalBody"></div>
<div class="mact">
<button class="tbtn" id="prModalNo">取消</button>
<button class="tbtn pri" id="prModalOk">确认</button>
</div>
</div>
</div>

<script src="/admin/echarts.min.js"></script>
<script>
const D = {{.DataJS}};
const ACC = ['#7dd3fc','#4ade80','#fbbf24','#f472b6','#a78bfa','#fb923c','#22d3ee','#e879f9','#34d399','#f87171'];
const AX = {axisLine:{lineStyle:{color:'#334155'}},axisLabel:{color:'#94a3b8',fontSize:11},splitLine:{lineStyle:{color:'#1e293b'}}};
const TT = {backgroundColor:'#0f172a',borderColor:'#334155',textStyle:{color:'#e2e8f0',fontSize:12}};
const LG = {textStyle:{color:'#94a3b8',fontSize:11}};
const CH = {};
function draw(id, opt) {
  const elm = document.getElementById(id);
  if (!elm) return;
  if (!CH[id]) CH[id] = echarts.init(elm);
  // notMerge 整体替换: 粒度切换(日/周/月)等重画场景 series/x轴彻底换, 防合并残留旧曲线
  CH[id].setOption(opt, {notMerge: true});
}
function lineChart(id, days, series) {
  draw(id, {
    color: ACC,
    tooltip: Object.assign({trigger:'axis'}, TT),
    legend: Object.assign({top:0, data:series.map(s=>s.name)}, LG),
    grid: {left:8, right:14, top:36, bottom:6, containLabel:true},
    xAxis: Object.assign({type:'category', data:days, boundaryGap:false}, AX),
    yAxis: Object.assign({type:'value'}, AX),
    series: series.map(s=>({name:s.name, type:'line', data:s.data, smooth:true, symbol:'none',
      lineStyle:{width:2}, areaStyle: s.area ? {opacity:0.14} : undefined}))
  });
}
function hbar(id, pairs, color) {
  const labels = pairs.map(p=>p[0]).slice().reverse();
  const vals = pairs.map(p=>p[1]).slice().reverse();
  draw(id, {
    tooltip: Object.assign({trigger:'axis', axisPointer:{type:'shadow'}}, TT),
    grid: {left:8, right:36, top:8, bottom:6, containLabel:true},
    xAxis: Object.assign({type:'value'}, AX),
    yAxis: Object.assign({type:'category', data:labels}, AX),
    series: [{type:'bar', data:vals, barMaxWidth:15,
      itemStyle:{color:color || ACC[0], borderRadius:[0,6,6,0]}}]
  });
}
function drawOv() {
  const g = D.gen_daily || [];
  lineChart('cGen', g.map(r=>r[0]), [
    {name:'出图', data:g.map(r=>r[1]), area:true},
    {name:'成功', data:g.map(r=>r[2])}
  ]);
}
function drawOp() {
  const gr = D.growth || [];
  let acc = 0;
  const cum = gr.map(r=>(acc += r[1]));
  lineChart('cGrow', gr.map(r=>r[0]), [{name:'累计用户', data:cum, area:true}]);
  drawSiteTrend(STG); // 官网访问: 日/周/月粒度(保留上次选择)
  hbar('cVerPC', D.verpc || [], ACC[4]);
  hbar('cVerAndroid', D.verandroid || [], ACC[4]);
}

// ---- 官网访问趋势: 日/周/月粒度切换(4线: PV/UV/壁纸下载/客户端下载) ----
let STG = 'day';
async function drawSiteTrend(g) {
  STG = g;
  document.querySelectorAll('#stG button').forEach(b => b.classList.toggle('on', b.dataset.g === g));
  let items = null;
  try {
    const r = await fetch('/api/v1/admin/sitetrend' + location.search + '&g=' + g);
    const j = await r.json();
    if (j && j.success) items = j.data.items;
  } catch (e) { return; }
  if (!items) return;
  lineChart('cSite', items.map(r=>r[0]), [
    {name:'PV', data:items.map(r=>r[1])},
    {name:'UV', data:items.map(r=>r[2]), area:true},
    {name:'壁纸下载', data:items.map(r=>r[3])},
    {name:'客户端下载', data:items.map(r=>r[4])}
  ]);
}
document.querySelectorAll('#stG button').forEach(b => { b.onclick = () => drawSiteTrend(b.dataset.g); });

// toggleVip 详情抽屉 VIP 开关(不限配额; 用量照常计数)。
async function toggleVip() {
  if (!UD || !UD.user) return;
  const u = UD.user;
  const on = !u.vip;
  if (!confirm((on ? '开启' : '关闭') + ' VIP: ' + u.id + ' ?\n(VIP = 不限出图/LLM 配额)')) return;
  try {
    const r = await fetch('/api/v1/admin/users/' + encodeURIComponent(u.id) + '/vip' + location.search, {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({on: on}),
    });
    const j = await r.json();
    if (!j.success) throw new Error(j.error || 'fail');
    openUser(u.id); // 刷新抽屉(徽标/按钮态)
    document.querySelectorAll('#us tr').forEach(tr => {
      if (tr.textContent.indexOf(u.id) >= 0) {
        let td = tr.querySelector('td');
        if (on && !td.querySelector('.vipb')) td.insertAdjacentHTML('beforeend', ' <span class="vipb">VIP</span>');
        if (!on) { const b = td.querySelector('.vipb'); if (b) b.remove(); }
      }
    });
  } catch (e) { alert('操作失败: ' + e.message); }
}

// delUser 删除身份: 第一次确认 → 有数据时服务端回 need_force → 第二次强文案确认 → force 重发
async function delUser(uid, el) {
  if (!confirm('删除身份 ' + uid + ' ?')) return;
  let r = await postDelUser(uid, false);
  if (r && r.need_force) {
    if (!confirm('该身份有出图/画像数据 —— 删除将级联清空其全部云端数据(出图记录/画像/图片/设备/配额)!\n\n确定删除吗?')) return;
    r = await postDelUser(uid, true);
  }
  if (r && r.ok) {
    if (el && el.closest) { const tr = el.closest('tr'); if (tr) tr.remove(); }
  } else {
    alert('删除失败: ' + (r && r.error ? r.error : '网络错误'));
  }
}
async function postDelUser(uid, force) {
  try {
    const resp = await fetch('/api/v1/admin/users/delete' + location.search, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ user_id: uid, force: force }),
    });
    const j = await resp.json();
    // 信封 {success,data|error}: 成功回传 data(含 ok/need_force), 失败回传 error 文案
    if (j && j.success) return j.data || {};
    return { error: (j && j.error) || ('HTTP ' + resp.status) };
  } catch (e) { return null; }
}

// ---- 用户详情抽屉(单用户 360°: 设备/配额/画像/出图/任务/IP) ----
function esc(s){ return String(s==null?'':s).replace(/[&<>"]/g, c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c])); }
function closeUser(){ document.getElementById('drawer').classList.remove('show'); }
let UD = null; // 当前抽屉详情(含 edit 编辑原料)
async function openUser(uid) {
  PE = null;
  const dr = document.getElementById('drawer');
  const body = document.getElementById('drawer-body');
  body.innerHTML = '<div class="loading">加载中…</div>';
  dr.classList.add('show');
  let d;
  try {
    const r = await fetch('/api/v1/admin/users/' + encodeURIComponent(uid) + '/detail' + location.search);
    const j = await r.json();
    if (!j.success) throw new Error(j.error || 'load fail');
    d = j.data;
  } catch (e) { body.innerHTML = '<div class="loading bad">加载失败: ' + esc(e.message) + '</div>'; return; }
  UD = d;
  const u = d.user;
  let h = '<h3>' + esc(u.id) + (u.vip ? ' <span class="vipb">VIP</span>' : '') + (u.disabled ? ' <span class="bad">禁用</span>' : '') + '</h3>';
  h += '<div class="sub">注册 ' + esc(u.created) + ' · 最后活跃 ' + esc(u.active || '—') +
       ' · 客户端 ' + esc(u.ver || '未上报') + ' · 出图 ' + u.prompts + ' 张 · 最后出图 ' + esc(u.last_prompt || '—') +
       ' · <button class="tbtn" style="padding:2px 12px;font-size:12px" onclick="toggleVip()">' + (u.vip ? '关闭 VIP' : '开启 VIP') + '</button> <span class="mut" style="font-size:12px">VIP 不限配额</span></div>';
  // 风格包 + 五维词条纯显示(负责人 2026-12-02: 去掉画像与偏好编辑区, 抽屉只读)
  const ed = d.edit || {};
  const pDims = ed.dims || [];
  const pProf = ed.profile || {};
  const pVK = Object.keys(pProf).sort();
  const pVN = {};
  pDims.forEach(dd => (dd.values || []).forEach(v => { pVN[dd.id + '/' + v.id] = v.name; }));
  let pPack = '<span class="chip">风格包: ' + esc(u.packs) + '</span>';
  let pDimChips = '';
  pDims.forEach(dd => {
    const parts = [];
    pVK.forEach(k => {
      if (k.indexOf(dd.id + '/') !== 0) return;
      const w = pProf[k];
      const nm = esc(pVN[k] || k.slice(dd.id.length + 1));
      if (w >= 0.6) parts.push(nm + ' ✓');
      else if (w <= 0.25) parts.push(nm + ' <span style="color:#f87171">✕</span>');
    });
    pDimChips += '<span class="chip dim">' + esc(dd.name) + ': ' + (parts.length ? parts.join(' · ') : '—') + '</span>';
  });
  h += '<div class="dsec"><h4>风格包与偏好词条 <a class="lnk" style="float:right;cursor:pointer" onclick="pfToggle()">微调偏好</a></h4><div class="chips">' + pPack + '</div>' +
       '<div class="chips" style="margin-top:6px">' + pDimChips + '</div><div id="pfBox"></div></div>';
  h += '<div class="dsec"><h4>配额(今日 已用/上限)</h4><div class="chips">' +
       '<span class="chip">出图(PC) ' + d.quota.g_h + '/' + d.quota.gen_hour + ' 时 · ' + d.quota.g_d + '/' + d.quota.gen_day + ' 天</span>' +
       '<span class="chip">LLM(PC) ' + d.quota.l_h + '/' + d.quota.llm_hour + ' 时 · ' + d.quota.l_d + '/' + d.quota.llm_day + ' 天</span>' +
       ((d.quota.ag_d > 0 || d.quota.ag_h > 0) ? '<span class="chip dim">出图(安卓) ' + d.quota.ag_h + ' 时 · ' + d.quota.ag_d + ' 天</span>' : '') +
       '</div></div>';
  h += '<div class="dsec"><h4>设备(' + (d.devices||[]).length + ')</h4>';
  if (d.devices && d.devices.length) {
    h += '<table><tr><th>设备</th><th>型号/系统</th><th>版本</th><th>屏幕</th><th>最后活跃</th></tr>';
    for (const v of d.devices) {
      h += '<tr><td><code>' + esc(v.device) + '</code>' + (v.type ? ' <span class="mut">' + esc(v.type) + '</span>' : '') + '</td>' +
           '<td>' + esc(v.model || '—') + (v.os ? ' ' + esc(v.os) + ' ' + esc(v.osv) : '') + '</td>' +
           '<td>' + (v.ver ? esc(v.ver) : '<span class="mut">—</span>') + '</td>' +
           '<td>' + (v.screen ? esc(v.screen) : '<span class="mut">—</span>') + '</td>' +
           '<td>' + esc(v.last || '—') + '</td></tr>';
    }
    h += '</table>';
  } else { h += '<div class="mut">无登记设备</div>'; }
  h += '</div>';
  h += '<div class="dsec"><h4>出图预览(近 ' + ((d.images||[]).length) + ')</h4><div class="thumbs">';
  if (d.images && d.images.length) {
    for (const im of d.images) {
      if (im.thumb) h += '<img src="' + esc(im.thumb) + '" loading="lazy" title="' + esc(im.at + ' ' + im.w + 'x' + im.h + (im.fav ? ' ♥' : '')) + '">';
      else h += '<div class="ph">本地图</div>';
    }
  } else { h += '<div class="mut">暂无出图</div>'; }
  h += '</div></div>';
  h += '<div class="dsec"><h4>任务流水(近 ' + ((d.jobs||[]).length) + ')</h4>';
  if (d.jobs && d.jobs.length) {
    h += '<table><tr><th>时间</th><th>job</th><th>类型</th><th>状态</th><th>错误</th></tr>';
    for (const jb of d.jobs) {
      const bad = jb.status === 'failed';
      h += '<tr><td>' + esc(jb.at) + '</td><td><code>' + esc(jb.job) + '</code></td><td>' + esc(jb.kind) + '</td>' +
           '<td' + (bad ? ' class="bad"' : '') + '>' + esc(jb.status) + '</td><td' + (bad ? ' class="bad"' : '') + '>' + esc(jb.error) + '</td></tr>';
    }
    h += '</table>';
  } else { h += '<div class="mut">暂无任务</div>'; }
  h += '</div>';
  h += '<div class="dsec"><h4>访问 IP(最近)</h4>';
  if (d.events && d.events.length) {
    h += '<table><tr><th>时间</th><th>类型</th><th>IP</th></tr>';
    for (const ev of d.events) h += '<tr><td>' + esc(ev.ts) + '</td><td>' + esc(ev.kind) + '</td><td>' + esc(ev.ip) + '</td></tr>';
    h += '</table>';
  } else { h += '<div class="mut">无可归因事件</div>'; }
  h += '</div>';
  body.innerHTML = h;
}

// ---- 偏好微调(2026-12-02 负责人拍板: 三端统一) ----
// 形态与安卓/PC一致: 包筹码 + 维度页签 + 三态筹码循环(无→✓喜欢→✕不喜欢→无);
// 管理员在后台微调该用户五维偏好, 保存抬 pv → 该用户安卓/PC 下次同步生效, 只影响此用户。
// +/− 是提示词主题侧概念(词条增删=全局词典, 在「提示词」页签), 用户侧不做。
let PE = null; // {answers, packs, dims, packList, di, origAnswers, origDisliked}
function pfToggle() {
  const box = document.getElementById('pfBox');
  if (!box) return;
  if (PE) { PE = null; box.innerHTML = ''; return; }
  if (!UD || !UD.edit) { box.innerHTML = '<div class="mut">无画像数据</div>'; return; }
  const ed = UD.edit;
  const dims = ed.dims || [];
  const origDisliked = (ed.disliked || []).slice();
  const disSet = new Set(origDisliked);
  // 三态初始化(与安卓 PrefsScreen 同判): 点踩键→2; 权重≥0.6→1; 其余→0(中立)
  const answers = {};
  for (const d of dims) {
    for (const v of d.values) {
      const k = d.id + '/' + v.id;
      const w = (ed.profile || {})[k];
      answers[k] = disSet.has(k) ? 2 : (typeof w === 'number' && w >= 0.6) ? 1 : 0;
    }
  }
  PE = {
    answers, dims, origDisliked,
    origAnswers: Object.assign({}, answers),
    packs: new Set(Array.isArray(ed.packs) ? ed.packs : []),
    packList: ed.pack_list || [],
    di: 0,
  };
  pfRender();
}
function pfCovered(key) {
  for (const name of PE.packs) {
    const p = PE.packList.find(x => x.name === name);
    if (p && p.covers && p.covers.indexOf(key) >= 0) return true;
  }
  return false;
}
function pfTogglePack(name) {
  if (PE.packs.has(name)) PE.packs.delete(name); else PE.packs.add(name);
  pfRender();
}
function pfTab(i) { PE.di = i; pfRender(); }
function pfCycle(key) {
  // ||0: answers 为空的边缘态兜底(同 PC mountSurvey)
  PE.answers[key] = ((PE.answers[key] || 0) + 1) % 3; // 0→1→2→0
  pfRender();
}
// 包是否变化: 初始 null(推断)/[](清空) 都是空列表 —— 未碰则不传该字段(保持原三态)
function pfPacksChanged() {
  const had = Array.isArray(UD.edit.packs) ? UD.edit.packs : [];
  if (had.length === 0 && PE.packs.size === 0) return false;
  return !(had.length === PE.packs.size && had.every(n => PE.packs.has(n)));
}
function pfPacksDesc() {
  return PE.packs.size ? [...PE.packs].join(' + ') : '清空(逐维采样)';
}
function pfRender() {
  const box = document.getElementById('pfBox');
  if (!box || !PE) return;
  let h = '<div class="pta" style="margin-top:8px">';
  // 风格包筹码行(同 PC renderPacks)
  h += '<div class="slabel">风格包<span style="font-weight:400;color:var(--muted)"> (出图基线, 与 PC/安卓一致)</span></div><div class="srow">';
  for (const p of PE.packList) {
    h += '<button class="schip' + (PE.packs.has(p.name) ? ' like' : '') + '" onclick="pfTogglePack(\'' + esc(p.name) + '\')">' + esc(p.name) + '</button>';
  }
  h += '</div>';
  // 维度页签(照 PC dim-tabs 下划线式, 与药丸筹码分形)
  h += '<div class="dtabs">';
  PE.dims.forEach((d, i) => {
    h += '<button class="ptab' + (i === PE.di ? ' on' : '') + '" onclick="pfTab(' + i + ')">' + esc(d.name) + '</button>';
  });
  h += '</div>';
  // 三态筹码(当前维度全词条)
  const dim = PE.dims[PE.di];
  if (dim) {
    h += '<div class="srow">';
    for (const v of dim.values) {
      const key = dim.id + '/' + v.id;
      const a = PE.answers[key] || 0;
      const cls = a === 1 ? ' like' : a === 2 ? ' dis' : (pfCovered(key) ? ' cov' : '');
      const mark = a === 1 ? ' ✓' : a === 2 ? ' ✕' : '';
      h += '<button class="schip' + cls + '" onclick="pfCycle(\'' + esc(key) + '\')">' + esc(v.name) + mark + '</button>';
    }
    h += '</div>';
  }
  h += '<div class="mut11" style="margin-top:6px">点一下=喜欢✓ · 再点=不喜欢✕ · 再点=取消; 描边=在选中包内。保存才生效。</div>';
  h += '<div style="margin-top:8px"><button class="tbtn pri" onclick="pfSave()">保存</button> ' +
    '<button class="tbtn" onclick="pfToggle()">收起</button></div>';
  h += '</div>';
  box.innerHTML = h;
}
// 保存: 全量重建(✓0.9/✕0.05/未选0.3, 对齐 survey.Apply) + 存量点踩保留 → 摘要确认 → POST
async function pfSave() {
  const ed = UD.edit;
  let toLike = 0, toDis = 0, toNone = 0;
  for (const k in PE.answers) {
    const a = PE.answers[k] || 0, o = PE.origAnswers[k] || 0;
    if (a === o) continue;
    if (a === 1) toLike++;
    else if (a === 2) toDis++;
    else toNone++;
  }
  const packsChanged = pfPacksChanged();
  // 失效清理: 原画像中词典已没有的键(全量重建后自然消失)
  let dead = 0;
  const orig = ed.profile || {};
  for (const k in orig) if (!(k in PE.answers)) dead++;
  if (!toLike && !toDis && !toNone && !packsChanged && !dead) {
    prAsk('无改动', '<div>偏好没有变化。</div>', '知道了', true);
    return;
  }
  const sum = '<div>提交对该用户的偏好微调?</div><div class="sump">' +
    '词条: 喜欢+' + toLike + ' · 点踩+' + toDis + ' · 取消' + toNone +
    (dead ? ' · <span class="bad">失效清理 ' + dead + '</span>' : '') +
    '<br>风格包: ' + (packsChanged ? esc(pfPacksDesc()) : '不变') + '</div>' +
    '<div class="mut11">保存后 profile_version+1, 该用户安卓/PC 下次同步生效; 仅影响此用户。</div>';
  if (!(await prAsk('确认保存偏好?', sum, '确认保存'))) return;
  // 全量重建 profile(词典内全量, 与 PC survey.Apply 同语义)
  const profile = {};
  for (const d of PE.dims) {
    for (const v of d.values) {
      const k = d.id + '/' + v.id;
      const a = PE.answers[k] || 0;
      profile[k] = a === 1 ? 0.9 : a === 2 ? 0.05 : 0.3;
    }
  }
  // 点踩 = ✕键 + 存量条目保留(已知维度的键由筹码状态重建; 文本/未知维度遗留原样带过, 后端修剪死键)
  const dimIds = new Set(PE.dims.map(d => d.id));
  const disliked = [];
  for (const k in PE.answers) if (PE.answers[k] === 2) disliked.push(k);
  for (const e of ed.disliked || []) {
    const i = e.indexOf('/');
    if (!(i > 0 && dimIds.has(e.slice(0, i)))) disliked.push(e);
  }
  const body = { profile, disliked };
  if (packsChanged) body.packs = [...PE.packs];
  let j = null;
  try {
    const r = await fetch('/api/v1/admin/users/' + encodeURIComponent(UD.user.id) + '/profile' + location.search, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    j = await r.json();
  } catch (e) { /* j stays null */ }
  if (!j || !j.success) {
    prAsk('保存失败', '<div class="bad">' + esc((j && j.error) || '网络错误') + '</div>', '知道了', true);
    return;
  }
  const d = j.data || {};
  let msg = '已保存 · profile_version → ' + d.profile_version;
  if (d.pruned_weights || d.pruned_disliked) {
    msg += '<br>清理失效词条: 权重 ' + (d.pruned_weights || 0) + ' · 点踩 ' + (d.pruned_disliked || 0);
  }
  PE = null;
  await prAsk('保存成功', '<div>' + msg + '</div>', '好', true);
  openUser(UD.user.id);
}

function drawPf() {
  hbar('cPacks', D.packs || [], ACC[0]);
  hbar('cDis', D.dislikes || [], '#f87171');
  hbar('cUseSj', (D.use && D.use.subject) || [], ACC[2]);
  hbar('cUseSt', (D.use && D.use.style) || [], ACC[2]);
  const lk = D.likes || {};
  hbar('cLkStyle', lk.style || [], ACC[1]);
  hbar('cLkSj', lk.subject || [], ACC[1]);
  hbar('cLkPal', lk.palette || [], ACC[1]);
  hbar('cLkMood', lk.mood || [], ACC[1]);
  hbar('cLkComp', lk.composition || [], ACC[1]);
}
function drawGn() {
  const src = D.src || {days:[], series:{}};
  const names = Object.keys(src.series || {});
  draw('cSrc', {
    color: ACC,
    tooltip: Object.assign({trigger:'axis', axisPointer:{type:'shadow'}}, TT),
    legend: Object.assign({top:0, data:names}, LG),
    grid: {left:8, right:14, top:36, bottom:6, containLabel:true},
    xAxis: Object.assign({type:'category', data:src.days}, AX),
    yAxis: Object.assign({type:'value'}, AX),
    series: names.map(n=>({name:n, type:'bar', stack:'t', data:src.series[n], barMaxWidth:18}))
  });
  hbar('cRes', D.res || [], ACC[3]);
  drawPf();
}
function drawSy() {
  const u = D.usage || {days:[], llm:[], gen:[]};
  draw('cUsage', {
    color: ACC,
    tooltip: Object.assign({trigger:'axis', axisPointer:{type:'shadow'}}, TT),
    legend: Object.assign({top:0, data:['LLM','出图']}, LG),
    grid: {left:8, right:14, top:36, bottom:6, containLabel:true},
    xAxis: Object.assign({type:'category', data:u.days}, AX),
    yAxis: Object.assign({type:'value'}, AX),
    series: [
      {name:'LLM', type:'bar', data:u.llm, barMaxWidth:16},
      {name:'出图', type:'bar', data:u.gen, barMaxWidth:16}
    ]
  });
  wfLoad();
}
// ---- 出图模型选择(面板热切换: Z-Image / Qwen-Image 2.1 / SenseNova U1.6) ----
async function wfLoad() {
  try {
    const r = await fetch('/api/v1/admin/workflow' + location.search);
    const j = await r.json();
    if (!j.success) return;
    const sel = document.getElementById('wfSel');
    sel.innerHTML = (j.data.list || []).map(w =>
      '<option value="' + esc(w.id) + '"' + (w.id === j.data.default ? ' selected' : '') + '>' +
      esc(w.name || w.id) + '</option>').join('');
  } catch (e) { /* 静默: 下次进页重试 */ }
}
async function wfSwitch(id) {
  if (!confirm('切换出图模型为「' + id + '」?\n新任务立即生效, 在途任务不变。')) { wfLoad(); return; }
  try {
    const r = await fetch('/api/v1/admin/workflow' + location.search, {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({default: id}),
    });
    const j = await r.json();
    if (!j.success) throw new Error(j.error || 'fail');
  } catch (e) { alert('切换失败: ' + e.message); wfLoad(); }
}
// ---- 提示词编辑器: 状态与加载 ----
let PRV = null;   // 服务端视图(GET 响应)
let PRW = null;   // raw 工作副本(保存时整份回传)
let PRE = null;   // 正在编辑的词条 ID(null=未编辑, "__new__"=新增)
let PPK = null;   // 正在编辑的风格包索引(null=未编辑, -1=新建)
let PRDirty = false;

async function prLoad() {
  try {
    const r = await fetch('/api/v1/admin/prompts' + location.search);
    const j = await r.json();
    if (!j.success) { prMsg('加载失败: ' + (j.error || '')); return; }
    PRV = j.data;
    PRW = JSON.parse(JSON.stringify(PRV.raw || {}));
    PRE = null; PPK = null; PRDirty = false;
    prRender();
  } catch (e) { prMsg('加载失败: ' + e); }
}
function prMsg(t) { const e = document.getElementById('prMsg2'); if (e) e.textContent = t || ''; }

function prRender() {
  if (!PRV) return;
  document.getElementById('prStatus').textContent = PRV.status || '—';
  document.getElementById('prSysSrc').textContent = PRV.system_source === 'file' ? '自定义' : '默认';
  document.getElementById('prBakN').textContent = String((PRV.backups || []).length);
  const ta = document.getElementById('prSys');
  if (!PRDirty) ta.value = PRV.system_prompt || '';
  // 维度过滤选项
  const sel = document.getElementById('prDimF');
  const cur = sel.value;
  let oh = '<option value="">全部维度</option>';
  (PRV.dims || []).forEach(d => { oh += '<option value="' + esc(d.id) + '">' + esc(d.name) + '</option>'; });
  sel.innerHTML = oh;
  if (cur) sel.value = cur;
  prRenderEntries();
  prRenderPacks();
  prRenderBackups();
}

const TABDRAW = {ov:drawOv, us:function(){}, op:drawOp, gn:drawGn, sy:drawSy, pr:function(){ if(!PRV) prLoad(); },
  pk:function(){ if(!PKV.loaded) pkLoad(1); }};

// ---- 大神审美: 分页浏览全部生成壁纸 + 勾选推荐 + 灯箱看原图 ----
let PKV = {items:[], page:1, size:48, total:0, idx:-1, loaded:false};

async function pkLoad(page){
  const only = document.getElementById('pkOnly').value;
  const kw = document.getElementById('pkQ').value.trim();
  document.getElementById('pkMsg').textContent = '加载中…';
  let j;
  try {
    const r = await fetch('/api/v1/admin/picks' + location.search + '&page=' + page + '&size=' + PKV.size + '&only=' + only + '&q=' + encodeURIComponent(kw));
    j = await r.json();
  } catch (e) { document.getElementById('pkMsg').textContent = '加载失败'; return; }
  if (!j.success) { document.getElementById('pkMsg').textContent = j.error || '加载失败'; return; }
  PKV.items = j.data.items || [];
  PKV.total = j.data.total || 0;
  PKV.page = page; PKV.loaded = true;
  document.getElementById('pkMsg').textContent = '';
  pkRender();
}

function pkRender(){
  const g = document.getElementById('pkGrid');
  g.innerHTML = PKV.items.map(function(it, i){
    return '<div class="pkcard' + (it.picked ? ' on' : '') + '" data-i="' + i + '">' +
      '<img src="' + it.thumb + '" loading="lazy" alt="" onerror="this.style.opacity=.15">' +
      '<div class="pkinfo"><span>' + it.w + '&times;' + it.h + ' · ' + (it.created || '').slice(5, 16) + '</span>' +
      '<input type="checkbox" ' + (it.picked ? 'checked' : '') + ' data-pick="' + i + '" title="推荐到官网"></div></div>';
  }).join('') || '<span class="mut">没有匹配的壁纸</span>';
  const pages = Math.max(1, Math.ceil(PKV.total / PKV.size));
  document.getElementById('pkPage').textContent = '第 ' + PKV.page + '/' + pages + ' 页 · 共 ' + PKV.total + ' 张';
}

async function pkToggle(i, on){
  const it = PKV.items[i];
  let j;
  try {
    const r = await fetch('/api/v1/admin/picks/toggle' + location.search, {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({job_id: it.id, on: on})
    });
    j = await r.json();
  } catch (e) { document.getElementById('pkMsg').textContent = '操作失败'; return; }
  if (!j.success) { document.getElementById('pkMsg').textContent = j.error || '操作失败'; return; }
  it.picked = on;
  const card = document.querySelector('.pkcard[data-i="' + i + '"]');
  if (card) { card.classList.toggle('on', on); const cb = card.querySelector('input[data-pick]'); if (cb) cb.checked = on; }
  if (PKV.idx === i) document.getElementById('pkPick').checked = on;
  document.getElementById('pkMsg').textContent = on ? '已推荐 ✓ 官网即时可见' : '已取消推荐';
}

function pkOpen(i){
  const it = PKV.items[i];
  if (!it) return;
  PKV.idx = i;
  document.getElementById('pkImg').src = it.orig || it.thumb; // 灯箱看原图(选图细看)
  const wfn = it.wf_name || it.wf || '';
  document.getElementById('pkMeta').textContent = it.w + '×' + it.h + (wfn ? ' · ' + wfn : '') + ' · ' + it.created;
  const pp = document.getElementById('pkPrompt');
  pp.textContent = it.pos || ''; // 提示词完整显示(超长时区域内滚动, 不再截断)
  pp.hidden = !it.pos;
  document.getElementById('pkPick').checked = !!it.picked;
  document.getElementById('pkBox').hidden = false;
}
function pkShift(d){ if (PKV.idx >= 0) pkOpen(PKV.idx + d); }
function pkClose(){ document.getElementById('pkBox').hidden = true; PKV.idx = -1; }

document.getElementById('pkGrid').addEventListener('click', e => {
  const cb = e.target.closest('input[data-pick]');
  if (cb) { e.stopPropagation(); pkToggle(+cb.dataset.pick, cb.checked); return; }
  const card = e.target.closest('.pkcard');
  if (card) pkOpen(+card.dataset.i);
});
document.getElementById('pkClose').onclick = pkClose;
document.getElementById('pkBox').addEventListener('click', e => { if (e.target.id === 'pkBox') pkClose(); });
document.getElementById('pkL').onclick = () => pkShift(-1);
document.getElementById('pkR').onclick = () => pkShift(1);
document.getElementById('pkPick').onchange = e => { if (PKV.idx >= 0) pkToggle(PKV.idx, e.target.checked); };
function pkPages(){ return Math.max(1, Math.ceil(PKV.total / PKV.size)); }
function pkJump(){
  let p = parseInt(document.getElementById('pkJump').value, 10);
  if (isNaN(p)) return;
  p = Math.min(Math.max(1, p), pkPages()); // clamp 到有效页
  pkLoad(p);
}
document.getElementById('pkPrev').onclick = () => { if (PKV.page > 1) pkLoad(PKV.page - 1); };
document.getElementById('pkNext').onclick = () => { if (PKV.page * PKV.size < PKV.total) pkLoad(PKV.page + 1); };
document.getElementById('pkFirst').onclick = () => pkLoad(1);
document.getElementById('pkLast').onclick = () => pkLoad(pkPages());
document.getElementById('pkGo').onclick = pkJump;
document.getElementById('pkJump').addEventListener('keydown', e => { if (e.key === 'Enter') pkJump(); });
document.getElementById('pkSearch').onclick = () => pkLoad(1);
document.getElementById('pkQ').addEventListener('keydown', e => { if (e.key === 'Enter') pkLoad(1); });
document.getElementById('pkOnly').onchange = () => pkLoad(1);
document.addEventListener('keydown', e => {
  if (document.getElementById('pkBox').hidden) return;
  if (e.key === 'Escape') pkClose();
  else if (e.key === 'ArrowLeft') pkShift(-1);
  else if (e.key === 'ArrowRight') pkShift(1);
});

// ---- 提示词编辑器: 列表渲染 ----
function prBadge(st) {
  if (st === 'added') return '<span class="badge b-new">新增</span>';
  if (st === 'changed') return '<span class="badge b-chg">已改</span>';
  return '<span class="badge b-same">同默认</span>';
}
function prRefs(e) {
  let h = '';
  if (e.pack_refs && e.pack_refs.length) h += '<span class="ref-warn">包×' + e.pack_refs.length + '</span> ';
  if (e.user_refs) h += '<span class="ref-warn">用户×' + e.user_refs + '</span>';
  return h || '<span class="mut11">—</span>';
}
function prRenderEntries() {
  const tb = document.getElementById('prTb');
  if (!PRV) return;
  const fd = document.getElementById('prDimF').value;
  const fs = document.getElementById('prStatF').value;
  const q = document.getElementById('prSearch').value.trim().toLowerCase();
  const dimCN = {};
  (PRV.dims || []).forEach(d => { dimCN[d.id] = d.name; });
  let rows = '';
  if (PRE === '__new__') rows += prEditRow({ id: '', dim: '', name: '', prompt: '' });
  let shown = 0;
  (PRV.entries || []).forEach(e => {
    if (fd && e.dim !== fd) return;
    if (fs && e.status !== fs) return;
    if (q && (e.id + ' ' + (e.name || '') + ' ' + (e.prompt || '')).toLowerCase().indexOf(q) < 0) return;
    shown++;
    const editing = PRE === e.id;
    rows += '<tr' + (editing ? ' class="pedit"' : '') + '><td>' + prBadge(e.status) + '</td><td>' + esc(e.name || '') +
      '</td><td><code>' + esc(e.id) + '</code></td><td>' + esc(dimCN[e.dim] || e.dim) + '</td>' +
      '<td>' + esc(e.prompt.substring(0, 100)).replace(/\n/g, ' · ') + (e.prompt.length > 100 ? '…' : '') + '</td>' +
      '<td>' + prRefs(e) + '</td>' +
      '<td><button class="tbtn sm" data-act="edit" data-id="' + esc(e.id) + '">编辑</button> ' +
      '<button class="tbtn sm danger" data-act="del" data-id="' + esc(e.id) + '">删除</button></td></tr>';
    if (editing) rows += prEditRow(e);
  });
  tb.innerHTML = rows || '<tr><td colspan="7" class="mut11">无匹配词条</td></tr>';
  document.getElementById('prCount').textContent = '显示 ' + shown + ' / ' + (PRV.entries || []).length;
}
// ---- 风格包增删改查(随整份配置保存; 单值骨架服务端二次校验) ----
function prRenderPacks() {
  const tb = document.getElementById('prPackTb');
  if (!tb || !PRV) return;
  const packs = (PRW && PRW.packs) || [];
  const dimCN = {};
  (PRV.dims || []).forEach(d => { dimCN[d.id] = d.name; });
  let rows = '';
  if (PPK === -1) rows += prPackEditRow(null);
  packs.forEach((p, i) => {
    const editing = PPK === i;
    const sum = ['style', 'subject', 'palette', 'mood', 'composition'].map(dim => {
      const vs = p[dim] || [];
      const names = vs.map(v => {
        for (const d of (PRV.raw && PRV.raw.dimensions || [])) {
          if (d.id !== dim) continue;
          for (const vv of (d.values || [])) if (vv.id === v) return vv.name;
        }
        return v;
      });
      return (dimCN[dim] || dim) + ': ' + (names.length ? names.join('/') : '—');
    }).join(' · ');
    rows += '<tr' + (editing ? ' class="pedit"' : '') + '><td>' + esc(p.name) + '</td>' +
      '<td class="mut11" style="font-size:12px">' + esc(sum) + '</td>' +
      '<td><button class="tbtn sm" data-act="pedit" data-id="' + i + '">编辑</button> ' +
      '<button class="tbtn sm danger" data-act="pdel" data-id="' + i + '">删除</button></td></tr>';
    if (editing) rows += prPackEditRow(p);
  });
  tb.innerHTML = rows || '<tr><td colspan="3" class="mut11">暂无风格包</td></tr>';
}

function prPackEditRow(p) {
  const isNew = !p;
  const dims = (PRV.raw && PRV.raw.dimensions) || [];
  let h = '<tr class="pedit"><td colspan="3" style="padding:10px 12px">' +
    '<div class="row" style="gap:10px;margin-bottom:8px"><span class="mut11">包名</span>' +
    '<input class="pti" id="ppName" value="' + esc(isNew ? '' : p.name) + '" style="width:160px">' +
    '<span class="mut11">单值骨架: 风格/题材/色调/情绪各 1, 构图 1~3</span></div>';
  dims.forEach(d => {
    const cur = isNew ? [] : (p[d.id] || []);
    h += '<div style="margin-bottom:6px"><span class="mut11" style="display:inline-block;width:44px">' + esc(d.name) + '</span>';
    (d.values || []).forEach(v => {
      const on = cur.indexOf(v.id) >= 0;
      h += '<label style="margin-right:8px;font-size:12px"><input type="checkbox" data-dim="' + esc(d.id) +
        '" value="' + esc(v.id) + '"' + (on ? ' checked' : '') + '> ' + esc(v.name) + '</label>';
    });
    h += '</div>';
  });
  h += '<div class="row" style="gap:8px;margin-top:6px"><button class="tbtn pri" data-act="psave">保存此包</button>' +
    '<button class="tbtn" data-act="pcancel">取消</button></div></td></tr>';
  return h;
}

async function prPackSave() {
  const nameEl = document.getElementById('ppName');
  const name = nameEl ? nameEl.value.trim() : '';
  if (!name || name.length > 40) { prAsk('无法保存', '<div class="bad">包名需 1~40 字</div>', '知道了', true); return; }
  const sel = { style: [], subject: [], palette: [], mood: [], composition: [] };
  document.querySelectorAll('#prPackTb input[type=checkbox]:checked').forEach(cb => {
    if (sel[cb.dataset.dim]) sel[cb.dataset.dim].push(cb.value);
  });
  if (sel.style.length !== 1 || sel.subject.length !== 1 || sel.palette.length !== 1 || sel.mood.length !== 1) {
    prAsk('无法保存', '<div class="bad">风格/题材/色调/情绪 各须恰好选 1 个词条(单值骨架)</div>', '知道了', true); return;
  }
  if (sel.composition.length < 1 || sel.composition.length > 3) {
    prAsk('无法保存', '<div class="bad">构图须选 1~3 个词条</div>', '知道了', true); return;
  }
  const pack = { name: name, style: sel.style, subject: sel.subject, palette: sel.palette, mood: sel.mood, composition: sel.composition };
  const summary = '<div>' + (PPK === -1 ? '新建' : '修改') + '风格包「' + esc(name) + '」</div><div class="sump">' +
    '风格: ' + esc(sel.style.join('/')) + '<br>题材: ' + esc(sel.subject.join('/')) +
    '<br>色调: ' + esc(sel.palette.join('/')) + '<br>情绪: ' + esc(sel.mood.join('/')) +
    '<br>构图: ' + esc(sel.composition.join('/')) + '</div>';
  if (!(await prAsk('确认保存风格包?', summary, '确认保存'))) return;
  PRW.packs = PRW.packs || [];
  if (PPK === -1) PRW.packs.push(pack);
  else PRW.packs[PPK] = pack;
  PPK = null;
  await prSave();
}

async function prPackDel(i) {
  const packs = (PRW && PRW.packs) || [];
  const p = packs[i];
  if (!p) return;
  if (!(await prAsk('删除风格包?', '<div>删除「' + esc(p.name) + '」?</div><div class="mut11">已选该包的用户下次保存偏好时自动回退按权重推断; 可从备份回滚找回。</div>', '确认删除'))) return;
  PRW.packs.splice(i, 1);
  PPK = null;
  await prSave();
}

function prRenderBackups() {
  const tb = document.getElementById('prBakTb');
  if (!PRV) return;
  let rows = '';
  (PRV.backups || []).forEach(b => {
    rows += '<tr><td><code>' + esc(b.file) + '</code></td><td class="mut11">' + esc(b.at) + '</td>' +
      '<td><button class="tbtn sm danger" data-act="rb" data-file="' + esc(b.file) + '">回滚</button></td></tr>';
  });
  tb.innerHTML = rows || '<tr><td colspan="3" class="mut11">暂无备份(每次保存前自动生成)</td></tr>';
}

// ---- 提示词编辑器: 行内编辑与保存 ----
function prEditRow(e) {
  const isNew = PRE === '__new__';
  const idCell = isNew ? '<input class="pti" id="prEId" placeholder="id(小写字母开头)" style="width:130px">' :
    '<code>' + esc(e.id) + '</code><span class="mut11"> (ID不可改)</span>';
  const dimOpts = (PRV.dims || []).map(d => '<option value="' + esc(d.id) + '"' + (d.id === e.dim ? ' selected' : '') + '>' + esc(d.name) + '</option>').join('');
  const dimCell = isNew ? '<select class="pti" id="prEDim" style="width:100px">' + dimOpts + '</select>' :
    '<span class="mut11">' + esc(e.dim) + '</span>';
  const nameVal = esc(isNew ? '' : (e.name || ''));
  const promptVal = esc(isNew ? '' : (e.prompt || ''));
  const freeNote = (!isNew && e.status === 'added') ? '<span class="mut11">(新增词条默认豁免包过滤)</span>' : '';
  return '<tr class="pedit"><td colspan="7" style="padding:10px 12px">' +
    '<div class="row" style="gap:10px;flex-wrap:wrap;margin-bottom:8px">' +
    '<span class="mut11">ID</span>' + idCell +
    '<span class="mut11">维度</span>' + dimCell +
    '<span class="mut11">中文名</span><input class="pti" id="prEName" value="' + nameVal + '" style="width:130px">' + freeNote +
    '</div>' +
    '<div class="mut11" style="margin-bottom:3px">方向词 (给 MiMo 的参考全文; 自由多行, 素材已并入; 按方向词要求自由发挥)</div>' +
    '<textarea class="pta" id="prEPrompt" rows="4" spellcheck="false">' + promptVal + '</textarea>' +
    '<div class="mut11" style="margin:8px 0 3px">回退短语 (可选; LLM 超时直接发给出图机的精简词, 中英随词条; 留空 = 方向词首行)</div>' +
    '<input class="pti" id="prEFb" style="width:100%" spellcheck="false" value="' + esc(isNew ? '' : (e.fallback || '')) + '">' +
    '<div class="row" style="gap:8px;margin-top:9px">' +
    '<button class="tbtn pri" data-act="save">保存此词条</button>' +
    '<button class="tbtn" data-act="cancel">取消</button>' +
    '<span class="mut11">保存会先弹摘要确认; 生效免重启</span>' +
    '</div></td></tr>';
}

async function prSave() {
  const body = JSON.stringify(PRW);
  try {
    const r = await fetch('/api/v1/admin/prompts' + location.search, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: body
    });
    const j = await r.json();
    if (!j.success) { await prAsk('保存失败', '<div class="bad">' + esc(j.error || '未知错误') + '</div>', '知道了', true); return false; }
    PRV = j.data;
    PRW = JSON.parse(JSON.stringify(PRV.raw || {}));
    PRE = null; PRDirty = false;
    prRender();
    prMsg('已保存 ✓ ' + new Date().toTimeString().substring(0, 8));
    return true;
  } catch (e) {
    await prAsk('保存失败', '<div class="bad">' + esc(String(e)) + '</div>', '知道了', true);
    return false;
  }
}

// ---- 提示词编辑器: 确认弹窗与动作 ----
function prAsk(title, bodyHTML, okText, onlyOk) {
  return new Promise(resolve => {
    document.getElementById('prModalTitle').textContent = title;
    document.getElementById('prModalBody').innerHTML = bodyHTML;
    const ok = document.getElementById('prModalOk');
    const no = document.getElementById('prModalNo');
    ok.textContent = okText || '确认';
    no.style.display = onlyOk ? 'none' : '';
    document.getElementById('prModal').style.display = 'flex';
    function done(v) {
      document.getElementById('prModal').style.display = 'none';
      ok.onclick = null; no.onclick = null;
      resolve(v);
    }
    ok.onclick = () => done(true);
    no.onclick = () => done(false);
  });
}

function prFind(id) { return (PRV.entries || []).find(x => x.id === id); }

// 编辑: 摘要确认后写入工作副本(PRW.dimensions 数组)并保存
async function prDoEdit(id) {
  const isNew = id === '__new__';
  const e = isNew ? null : prFind(id);
  if (!isNew && !e) return;
  const newId = (document.getElementById('prEId') || {}).value;
  const newDim = (document.getElementById('prEDim') || {}).value;
  const name = ((document.getElementById('prEName') || {}).value || '').trim();
  const prompt = (document.getElementById('prEPrompt') || {}).value;
  const fb = ((document.getElementById('prEFb') || {}).value || '').trim();
  if (isNew) {
    const nid = (newId || '').trim();
    if (!/^[a-z][a-z0-9_-]{0,39}$/.test(nid)) { prAsk('无法保存', '<div class="bad">ID 须小写字母开头, 可含数字/_/-, ≤40字符</div>', '知道了', true); return; }
    if (!name || name.length > 40) { prAsk('无法保存', '<div class="bad">中文名需 1~40 字</div>', '知道了', true); return; }
    if (!prompt.trim()) { prAsk('无法保存', '<div class="bad">方向词不能为空</div>', '知道了', true); return; }
    if (fb.length > 512) { prAsk('无法保存', '<div class="bad">回退短语过长(≤512字符)</div>', '知道了', true); return; }
    if (prFind(nid)) { prAsk('无法保存', '<div class="bad">ID 已存在: ' + esc(nid) + '</div>', '知道了', true); return; }
    const sum = '<div>新增词条</div><div class="sump">ID: <code>' + esc(nid) + '</code><br>维度: ' + esc(newDim) +
      '<br>中文名: ' + esc(name) + '<br>方向词: ' + esc(prompt.substring(0, 150)) + (prompt.length > 150 ? '…' : '') + '</div>';
    if (!(await prAsk('确认新增词条?', sum, '确认新增'))) return;
    PRW.dimensions = PRW.dimensions || [];
    const d = (PRW.dimensions || []).find(x => x.id === newDim);
    if (!d) { prAsk('无法保存', '<div class="bad">维度不存在: ' + esc(newDim) + '</div>', '知道了', true); return; }
    d.values = d.values || [];
    d.values.push({ id: nid, name: name, prompt: prompt, fallback: fb, free: true });
  } else {
    if (!name || name.length > 40) { prAsk('无法保存', '<div class="bad">中文名需 1~40 字</div>', '知道了', true); return; }
    if (!prompt.trim()) { prAsk('无法保存', '<div class="bad">方向词不能为空</div>', '知道了', true); return; }
    const sum = '<div>修改词条「' + esc(e.name) + '」(<code>' + esc(e.id) + ')</code></div><div class="sump">' +
      (name !== (e.name || '') ? '中文名: ' + esc(e.name || '(空)') + ' → ' + esc(name) + '<br>' : '') +
      (prompt !== (e.prompt || '') ? '方向词: ' + esc((e.prompt || '(空)').substring(0, 120)) + ' → ' + esc(prompt.substring(0, 120)) + (prompt.length > 120 ? '…' : '') + '<br>' : '') +
      (fb !== (e.fallback || '') ? '回退短语: ' + esc(e.fallback || '(空)') + ' → ' + esc(fb || '(空)') : '') + '</div>';
    if (!(await prAsk('确认修改?', sum, '确认保存'))) return;
    const d = (PRW.dimensions || []).find(x => x.id === e.dim);
    const v = d && (d.values || []).find(x => x.id === e.id);
    if (!v) { prAsk('保存失败', '<div class="bad">工作副本中找不到词条</div>', '知道了', true); return; }
    v.name = name;
    v.prompt = prompt;
    v.fallback = fb;
  }
  await prSave();
}

// 删除: 从词典直接移除(恢复走备份回滚); 被风格包引用时阻止(先改包)
async function prDoDel(id) {
  const e = prFind(id);
  if (!e) return;
  let risk = '';
  if (e.pack_refs && e.pack_refs.length) risk += '<div class="bad">被风格包引用: ' + esc(e.pack_refs.join('、')) + ' — 请先在风格包中改选其他词条, 再删除本词条</div>';
  if (e.user_refs) risk += '<div class="bad">被 ' + e.user_refs + ' 个用户画像引用(权重或点踩; 孤儿键由「全库扫描」清理)</div>';
  if (!risk) risk = '<div class="mut11">无引用</div>';
  if (e.pack_refs && e.pack_refs.length) { await prAsk('无法删除', risk, '知道了', true); return; }
  const body = '<div>删除词条「' + esc(e.name) + '」(<code>' + esc(e.id) + '</code>)?</div>' +
    '<div class="sump">' + risk + '</div>' +
    '<div class="mut11" style="margin-top:6px">从词典直接移除; 需要时可从备份回滚找回。</div>';
  if (!(await prAsk('确认删除', body, '确认删除'))) return;
  PRW.dimensions = PRW.dimensions || [];
  for (const d of PRW.dimensions) {
    if (d.id === e.dim) d.values = (d.values || []).filter(v => v.id !== id);
  }
  await prSave();
}


async function prDoRollback(file) {
  if (!(await prAsk('回滚配置', '<div>回滚到备份 <code>' + esc(file) + '</code>?</div><div class="bad">当前内容会先自动备份, 不会丢失。</div>', '确认回滚'))) return;
  try {
    const r = await fetch('/api/v1/admin/prompts/rollback' + location.search, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ file: file })
    });
    const j = await r.json();
    if (!j.success) { await prAsk('回滚失败', '<div class="bad">' + esc(j.error || '未知错误') + '</div>', '知道了', true); return; }
    PRV = j.data; PRW = JSON.parse(JSON.stringify(PRV.raw || {})); PRE = null; PRDirty = false;
    prRender();
    prMsg('已回滚到 ' + file);
  } catch (e) { await prAsk('回滚失败', '<div class="bad">' + esc(String(e)) + '</div>', '知道了', true); }
}

// 系统提示词: diff 确认后保存
async function prSaveSys() {
  if (!PRV) return;
  const nv = document.getElementById('prSys').value;
  const ov = PRV.system_prompt || '';
  if (nv === ov) { prMsg('系统提示词无改动'); return; }
  const diff = prDiffHTML(ov, nv);
  if (!(await prAsk('保存系统提示词?', diff + '<div class="mut11" style="margin-top:8px">红=删除的行, 绿=新增的行, 灰=未变的行</div>', '确认保存'))) return;
  PRW.system_prompt = nv;
  if (await prSave()) prRender();
}
async function prResetSys() {
  if (!PRV) return;
  if (!(await prAsk('恢复默认系统提示词?', '<div>清除文件中的 system_prompt 自定义, 回退到种子默认版本(负责人终稿)。</div><div class="mut11">当前自定义内容会保留在备份中, 可回滚找回。</div>', '恢复默认'))) return;
  PRW.system_prompt = '';
  PRDirty = false;
  if (await prSave()) prRender();
}

// 行级 diff(LCS) → HTML
function prDiffHTML(oldT, newT) {
  const a = String(oldT || '').split('\n'), b = String(newT || '').split('\n');
  const m = a.length, n = b.length;
  const dp = [];
  for (let i = 0; i <= m; i++) dp.push(new Array(n + 1).fill(0));
  for (let i = m - 1; i >= 0; i--) for (let j = n - 1; j >= 0; j--)
    dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
  const out = [];
  let i = 0, j = 0;
  while (i < m && j < n) {
    if (a[i] === b[j]) { out.push(['=', a[i]]); i++; j++; }
    else if (dp[i + 1][j] >= dp[i][j + 1]) { out.push(['-', a[i]]); i++; }
    else { out.push(['+', b[j]]); j++; }
  }
  while (i < m) { out.push(['-', a[i]]); i++; }
  while (j < n) { out.push(['+', b[j]]); j++; }
  let h = '<div style="max-height:340px;overflow:auto;border:1px solid var(--line);border-radius:8px;padding:8px">';
  for (const [t, line] of out) {
    if (t === '=') h += '<div class="diff-ctx">  ' + esc(line) + '</div>';
    else if (t === '-') h += '<div class="diff-old">- ' + esc(line) + '</div>';
    else h += '<div class="diff-new">+ ' + esc(line) + '</div>';
  }
  return h + '</div>';
}

// ---- 提示词编辑器: 事件绑定 ----
(function prInit() {
  const sysTa = document.getElementById('prSys');
  if (sysTa) sysTa.addEventListener('input', () => { PRDirty = true; });
  const on = (id, ev, fn) => { const e = document.getElementById(id); if (e) e.addEventListener(ev, fn); };
  on('prSysSave', 'click', prSaveSys);
  on('prSysReset', 'click', prResetSys);
  on('prReload', 'click', () => prLoad());
  on('prAdd', 'click', () => {
    if (!PRV) return;
    PRE = '__new__';
    prRenderEntries();
    const el = document.getElementById('prEName'); if (el) el.focus();
  });
  on('prDimF', 'change', () => prRenderEntries());
  on('prStatF', 'change', () => prRenderEntries());
  on('prSearch', 'input', () => prRenderEntries());
  const bind = (id, fn) => {
    const tb = document.getElementById(id);
    if (!tb) return;
    tb.addEventListener('click', ev => {
      const b = ev.target.closest('button[data-act]');
      if (!b) return;
      fn(b.dataset.act, b.dataset.id || b.dataset.file);
    });
  };
  bind('prTb', (act, id) => {
    if (act === 'edit') { PRE = id; prRenderEntries(); const el = document.getElementById('prEPrompt'); if (el) el.focus(); }
    else if (act === 'del') prDoDel(id);
  });
  on('prPackAdd', 'click', () => { if (!PRV) return; PPK = -1; prRenderPacks(); });
  bind('prPackTb', (act, id) => {
    const i = parseInt(id, 10);
    if (act === 'pedit') { PPK = i; prRenderPacks(); }
    else if (act === 'pdel') prPackDel(i);
    else if (act === 'psave') prPackSave();
    else if (act === 'pcancel') { PPK = null; prRenderPacks(); }
  });
  bind('prBakTb', (act, f) => { if (act === 'rb') prDoRollback(f); });
  // 编辑行内按钮(事件委托到表格, 行是动态的)
  document.getElementById('prTb').addEventListener('click', ev => {
    const b = ev.target.closest('button[data-act]');
    if (!b) return;
    if (b.dataset.act === 'save') prDoEdit(PRE);
    else if (b.dataset.act === 'cancel') { PRE = null; prRenderEntries(); }
  });
})();
document.querySelectorAll('nav button').forEach(b=>{
  b.onclick = ()=>{
    document.querySelectorAll('nav button').forEach(x=>x.classList.remove('on'));
    b.classList.add('on');
    document.querySelectorAll('main section').forEach(s=>s.classList.remove('on'));
    document.getElementById(b.dataset.t).classList.add('on');
    (TABDRAW[b.dataset.t] || function(){})();
    requestAnimationFrame(()=>{ for (const k in CH) CH[k].resize(); });
  };
});
// ---- 局部自动刷新(60s): 状态灯+外部资源卡+今日KPI, 不整页重载/不重画图表/不关抽屉 ----
function setText(id, v){ const e = document.getElementById(id); if (e) e.textContent = v; }
function setCls(id, c){ const e = document.getElementById(id); if (e) e.className = c; }
async function pollStatus(){
  if (document.hidden) return;
  let d;
  try {
    const r = await fetch('/api/v1/admin/status' + location.search);
    const j = await r.json();
    if (!j.success) return;
    d = j.data;
  } catch (e) { return; }
  const lc = document.getElementById('lights');
  if (lc && d.lights) {
    lc.innerHTML = d.lights.map(l =>
      '<span class="light ' + l.state + '">' + esc(l.name) + ' · ' + esc(l.text) + '</span>').join('');
  }
  setText('kLLMConn', d.llm_conn); setText('kLLMBal', d.llm_bal);
  setText('kKOss', d.oss); setText('kKOssLink', d.oss_link);
  setText('kPromptsConf', d.prompts_conf);
  setText('kSched', d.sched_card); setText('kAgent', d.agent_card);
  setText('kTodayGen', d.today_gen); setText('kTodayOK', d.today_ok);
  setText('kRate', d.rate); setText('kTodayImgDL', d.today_img);
  setText('kTodayGenD', d.gen_diff); setCls('kTodayGenD', 'd ' + (d.gen_cls || ''));
  setText('kTodayOKD', d.ok_diff); setCls('kTodayOKD', 'd ' + (d.ok_cls || ''));
  setText('kTodayImgDLD', d.img_diff); setCls('kTodayImgDLD', 'd ' + (d.img_cls || ''));
}
setInterval(pollStatus, 60000);
document.addEventListener('visibilitychange', () => { if (!document.hidden) pollStatus(); });
window.addEventListener('resize', ()=>{ for (const k in CH) CH[k].resize(); });
</script>
</body></html>`))

// ---------- 数据组装 ----------

// lightRow 概览状态灯(五主题之"概览": 5 秒知道现在好吗)。
type lightRow struct {
	Name  string
	State string // ok / warn / bad
	Text  string
}

// diffText 环比文本: 今日 vs 昨日(空=昨日无数据不显示)。
func diffText(today, prev int64) (text, cls string) {
	if prev == 0 && today == 0 {
		return "", ""
	}
	d := today - prev
	switch {
	case d > 0:
		return fmt.Sprintf("较昨日 +%d", d), "up"
	case d < 0:
		return fmt.Sprintf("较昨日 %d", d), "down"
	default:
		return "较昨日 持平", ""
	}
}

// humanBytes 字节数转人可读(看板 KPI 用)。
func humanBytes(n int64) string {
	const (
		KB = 1 << 10
		MB = 1 << 20
		GB = 1 << 30
	)
	switch {
	case n >= GB:
		return fmt.Sprintf("%.2f GB", float64(n)/GB)
	case n >= MB:
		return fmt.Sprintf("%.1f MB", float64(n)/MB)
	case n >= KB:
		return fmt.Sprintf("%.1f KB", float64(n)/KB)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

type userTblRow struct {
	UserID, CreatedAt, LastAt, PackCN   string
	PromptCount                         int64
	Style, Subject, Palette, Mood, Comp string
	DevN                                int64 // 绑定设备数
	DislikeN                            int
	Disabled                            bool
	VIP                                 bool
}

// cnLabel 维度值中文名(词典缺失回退英文键; dict=nil 回退内置)。
func cnLabel(dict []taxonomy.Dimension, dim, val string) string {
	if val == "" {
		return "—"
	}
	if v := taxonomy.ValueOfIn(dict, dim, val); v != nil && v.NameCN != "" {
		return v.NameCN
	}
	return val
}

// dimTops 解析画像:各维度"未点踩的最高权重"标签(并列全显, 最多 5 个 + 溢出计数)。无有效值返回 "—"。
// dict=运行时词典(nil 回退内置), 供新词条/改名显示中文。
func dimTops(dict []taxonomy.Dimension, profileJSON, dislikedJSON string) map[string]string {
	out := map[string]string{}
	for _, d := range dict {
		out[d.ID] = "—"
	}
	if profileJSON == "" {
		return out
	}
	var w map[string]float64
	if err := json.Unmarshal([]byte(profileJSON), &w); err != nil {
		return out
	}
	dis := map[string]bool{}
	if dislikedJSON != "" {
		var arr []string
		if err := json.Unmarshal([]byte(dislikedJSON), &arr); err == nil {
			for _, k := range arr {
				dis[k] = true
			}
		}
	}
	for _, d := range dict {
		prefix := d.ID + "/"
		maxW := 0.0
		var tops []string
		for k, v := range w {
			if !strings.HasPrefix(k, prefix) || dis[k] {
				continue
			}
			if v > maxW+1e-9 {
				maxW, tops = v, []string{strings.TrimPrefix(k, prefix)}
			} else if maxW > 0 && v >= maxW-1e-9 {
				tops = append(tops, strings.TrimPrefix(k, prefix))
			}
		}
		if len(tops) == 0 {
			continue
		}
		sort.Strings(tops)
		names := make([]string, 0, len(tops))
		for i, t := range tops {
			if i >= 5 {
				names = append(names, fmt.Sprintf("+%d", len(tops)-5))
				break
			}
			names = append(names, cnLabel(dict, d.ID, t))
		}
		out[d.ID] = strings.Join(names, " / ")
	}
	return out
}

// packCN 风格包字段转展示文本。
func packCN(packsJSON string) string {
	if packsJSON == "" {
		return "未设置(推断)"
	}
	if packsJSON == "[]" {
		return "显式清空"
	}
	var arr []string
	if err := json.Unmarshal([]byte(packsJSON), &arr); err != nil || len(arr) == 0 {
		return "未设置(推断)"
	}
	return strings.Join(arr, "、")
}

// topN map 计数取前 n(降序, 同数按 key 升序), 返回 [label,count] 对。
func topN(m map[string]int, n int) [][2]any {
	type kv struct {
		k string
		v int
	}
	arr := make([]kv, 0, len(m))
	for k, v := range m {
		arr = append(arr, kv{k, v})
	}
	sort.Slice(arr, func(i, j int) bool {
		if arr[i].v != arr[j].v {
			return arr[i].v > arr[j].v
		}
		return arr[i].k < arr[j].k
	})
	if len(arr) > n {
		arr = arr[:n]
	}
	out := make([][2]any, 0, len(arr))
	for _, e := range arr {
		out = append(out, [2]any{e.k, e.v})
	}
	return out
}

// buildPrefAgg 聚合全部用户画像:风格包分布 / 各维声明喜欢计数 / 点踩计数。
func buildPrefAgg(dict []taxonomy.Dimension, rows []store.UserPrefRow) (packs map[string]int, likes map[string]map[string]int, dislikes map[string]int) {
	packs = map[string]int{}
	likes = map[string]map[string]int{}
	dislikes = map[string]int{}
	for _, d := range dict {
		likes[d.ID] = map[string]int{}
	}
	for _, r := range rows {
		// 风格包
		if r.Packs == "" {
			packs["未设置(推断)"]++
		} else if r.Packs == "[]" {
			packs["显式清空"]++
		} else {
			var arr []string
			if err := json.Unmarshal([]byte(r.Packs), &arr); err == nil {
				for _, p := range arr {
					packs[p]++
				}
			}
		}
		if r.Profile == "" {
			continue
		}
		var w map[string]float64
		if err := json.Unmarshal([]byte(r.Profile), &w); err != nil {
			continue
		}
		dis := map[string]bool{}
		if r.Disliked != "" {
			var arr []string
			if err := json.Unmarshal([]byte(r.Disliked), &arr); err == nil {
				for _, k := range arr {
					dis[k] = true
				}
			}
		}
		// 点踩(按词条计数, 键形如 dim/val)
		for k := range dis {
			dim, val, ok := strings.Cut(k, "/")
			if !ok {
				continue
			}
			dislikes[cnLabel(dict, dim, val)]++
		}
		// 声明喜欢(权重达 LikeWeight 且不在点踩清单)
		for k, v := range w {
			if v < survey.LikeWeight-1e-9 {
				continue
			}
			dim, val, ok := strings.Cut(k, "/")
			if !ok || dis[k] {
				continue
			}
			if _, ok := likes[dim]; ok {
				likes[dim][cnLabel(dict, dim, val)]++
			}
		}
	}
	return
}

// buildComboUse 近 30 天出图组合按题材/风格聚合。
func buildComboUse(dict []taxonomy.Dimension, rows []store.ComboCountRow) (subj, style map[string]int64) {
	subj, style = map[string]int64{}, map[string]int64{}
	for _, r := range rows {
		var m map[string]string
		if err := json.Unmarshal([]byte(r.Combo), &m); err != nil {
			continue
		}
		if v := m["subject"]; v != "" {
			subj[cnLabel(dict, "subject", v)] += r.N
		}
		if v := m["style"]; v != "" {
			style[cnLabel(dict, "style", v)] += r.N
		}
	}
	return
}

// topN64 int64 版 topN。
func topN64(m map[string]int64, n int) [][2]any {
	type kv struct {
		k string
		v int64
	}
	arr := make([]kv, 0, len(m))
	for k, v := range m {
		arr = append(arr, kv{k, v})
	}
	sort.Slice(arr, func(i, j int) bool {
		if arr[i].v != arr[j].v {
			return arr[i].v > arr[j].v
		}
		return arr[i].k < arr[j].k
	})
	if len(arr) > n {
		arr = arr[:n]
	}
	out := make([][2]any, 0, len(arr))
	for _, e := range arr {
		out = append(out, [2]any{e.k, e.v})
	}
	return out
}

// reversePairs 横向条形图需要"最大在最上", ECharts 类目轴自下而上 → 反转。
func reversePairs(p [][2]any) [][2]any {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
	return p
}

func (a *API) handleEcharts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(echartsJS)
}

// handleAdminDeleteUser POST /api/v1/admin/users/delete {user_id, force} 管理员删除身份。
// 空壳(无出图无画像)直接删; 有数据先返回 need_force=true, 前端二次确认后带 force 重发。
func (a *API) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var body struct {
		UserID string `json:"user_id"`
		Force  bool   `json:"force"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || body.UserID == "" {
		writeFail(w, http.StatusBadRequest, "bad request")
		return
	}
	deleted, needForce, err := a.st.AdminDeleteUser(body.UserID, body.Force)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if needForce {
		writeOK(w, map[string]bool{"need_force": true})
		return
	}
	if !deleted {
		writeFail(w, http.StatusNotFound, "身份不存在")
		return
	}
	a.logf("管理面板删除身份 %s (force=%v)", body.UserID, body.Force)
	writeOK(w, map[string]bool{"ok": true})
}

// handleAdminUserVIP POST /api/v1/admin/users/{uid}/vip {on} 详情抽屉 VIP 开关(不限配额)。
func (a *API) handleAdminUserVIP(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	var body struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeFail(w, http.StatusBadRequest, "bad request")
		return
	}
	ok, err := a.st.SetUserVIP(r.PathValue("uid"), body.On)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeFail(w, http.StatusNotFound, "用户不存在")
		return
	}
	a.logf("用户 %s VIP → %v", r.PathValue("uid"), body.On)
	writeOK(w, map[string]bool{"vip": body.On})
}

// handleAdminUserDetail GET /api/v1/admin/users/{uid}/detail 单用户 360°(详情抽屉数据)。
// 含身份/画像/配额/设备(last_seen)/出图缩略图(OSS 签名)/任务流水/可归因访问 IP。
func (a *API) handleAdminUserDetail(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	uid := r.PathValue("uid")
	if uid == "" {
		writeFail(w, http.StatusBadRequest, "missing uid")
		return
	}
	prefRows, _ := a.st.AdminUserPrefRows()
	var pr *store.UserPrefRow
	for i := range prefRows {
		if prefRows[i].UserID == uid {
			pr = &prefRows[i]
			break
		}
	}
	if pr == nil {
		writeFail(w, http.StatusNotFound, "用户不存在")
		return
	}
	// 画像: 五维 Top(中文维名) + 点踩(中文)
	pc := a.loadPrompts()
	dict := pc.Dict()
	tops := dimTops(dict, pr.Profile, pr.Disliked)
	topsCN := map[string]string{}
	for _, d := range dict {
		if v := tops[d.ID]; v != "" && v != "—" {
			topsCN[d.NameCN] = v
		}
	}
	var dislikes []string
	if pr.Disliked != "" {
		var arr []string
		if err := json.Unmarshal([]byte(pr.Disliked), &arr); err == nil {
			for _, k := range arr {
				if dim, val, ok := strings.Cut(k, "/"); ok {
					dislikes = append(dislikes, cnLabel(dict, dim, val))
				}
			}
		}
	}
	active, _ := a.st.UserLastActive(uid)

	// 偏好微调原料(2026-12-02 三端统一): 原始权重/点踩 + 运行时词典 + 包三态与覆盖(三态筹码编辑器)
	var rawW map[string]float64
	if pr.Profile != "" {
		_ = json.Unmarshal([]byte(pr.Profile), &rawW)
	}
	if rawW == nil {
		rawW = map[string]float64{}
	}
	var rawD []string
	if pr.Disliked != "" {
		_ = json.Unmarshal([]byte(pr.Disliked), &rawD)
	}
	if rawD == nil {
		rawD = []string{}
	}
	dimsEdit := make([]map[string]any, 0, len(dict))
	for _, d := range dict {
		vals := make([]map[string]string, 0, len(d.Values))
		for _, v := range d.Values {
			vals = append(vals, map[string]string{"id": v.ID, "name": v.NameCN})
		}
		dimsEdit = append(dimsEdit, map[string]any{"id": d.ID, "name": d.NameCN, "values": vals})
	}
	// 包三态原始值: ""=null(推断) / "[]"=清空 / "[...]"=选中列表(偏好微调筹码行用)
	var packsAny any
	if pr.Packs != "" {
		_ = json.Unmarshal([]byte(pr.Packs), &packsAny)
	}

	// 配额(今日, PC 与安卓作用域)
	gLH, gGH, _ := a.st.UsageHour(uid)
	gLD, gGD, _ := a.st.UsageToday(uid)
	_, agGD, _ := a.st.UsageToday(uid + "@android")
	agGH, _, _ := a.st.UsageHour(uid + "@android")

	// 设备(带 last_seen)
	devs, _ := a.st.AdminUserDevices(uid)
	devOut := make([]map[string]any, 0, len(devs))
	for _, d := range devs {
		screen := ""
		if d.ScreenW > 0 {
			screen = fmt.Sprintf("%dx%d", d.ScreenW, d.ScreenH)
		}
		devOut = append(devOut, map[string]any{
			"device": d.Device, "type": d.Type, "model": d.Model,
			"os": d.OS, "osv": d.OSVersion, "ver": d.AppVer,
			"screen": screen, "last": d.LastSeen,
		})
	}

	// 出图预览(OSS 缩略图签名; 无 oss_key 显示占位)
	archs, _ := a.st.ListArchive(uid, false, 0, 0, 0, 12)
	imgOut := make([]map[string]any, 0, len(archs))
	for _, im := range archs {
		thumb := ""
		if im.OssKey != "" {
			if u, err := presignOSSGETThumb(im.OssKey, 15*time.Minute); err == nil {
				thumb = u
			}
		}
		imgOut = append(imgOut, map[string]any{
			"at": im.CreatedAt, "w": im.Width, "h": im.Height,
			"fav": im.Fav > 0, "thumb": thumb,
		})
	}

	// 任务流水 + 可归因访问 IP(空置为非 nil, JSON 输出 [] 而非 null)
	jobs, _ := a.st.AdminUserJobs(uid, 10)
	if jobs == nil {
		jobs = []store.AdminUserJobRow{}
	}
	evs, _ := a.st.AdminUserEvents(uid, 5)
	if evs == nil {
		evs = []store.AdminUserEventRow{}
	}

	writeOK(w, map[string]any{
		"user": map[string]any{
			"id": uid, "created": pr.CreatedAt, "active": active,
			"disabled": pr.Disabled, "vip": pr.VIP, "ver": pr.ClientVer,
			"prompts": pr.PromptCount, "last_prompt": pr.LastPromptAt,
			"packs": packCN(pr.Packs), "tops": topsCN, "dislikes": dislikes,
		},
		"edit": map[string]any{
			"profile": rawW, "disliked": rawD, "dims": dimsEdit,
			"packs": packsAny, "pack_list": dictPacksOf(dict, pc.Packs),
		},
		"quota": map[string]any{
			"gen_hour": a.genHour, "gen_day": a.genDay,
			"llm_hour": a.llmHour, "llm_day": a.llmDay,
			"g_h": gGH, "g_d": gGD, "l_h": gLH, "l_d": gLD,
			"ag_h": agGH, "ag_d": agGD,
		},
		"devices": devOut,
		"images":  imgOut,
		"jobs":    jobs,
		"events":  evs,
	})
}

// buildLights 概览四状态灯(调度心跳/出图机/队列/最近完成)。
// handleAdmin 与 /admin/status 局部刷新端点共用。
func (a *API) buildLights() []lightRow {
	lights := []lightRow{}
	schedTxt := a.schedStatusText()
	schedState := "ok"
	switch {
	case strings.Contains(schedTxt, "停滞"), strings.Contains(schedTxt, "未见"):
		schedState = "bad"
	case strings.Contains(schedTxt, "偏慢"):
		schedState = "warn"
	}
	lights = append(lights, lightRow{"调度心跳", schedState, schedTxt})
	agentTxt := a.agentStatusText()
	agentState := "ok"
	switch {
	case strings.Contains(agentTxt, "未连接"), strings.Contains(agentTxt, "离线"):
		agentState = "bad"
	}
	lights = append(lights, lightRow{"出图机", agentState, agentTxt})
	qQueued, qRunning, _ := a.st.JobCounts()
	queueState := "ok"
	switch {
	case qQueued > 10 || qRunning > 4:
		queueState = "bad"
	case qQueued > 3 || qRunning > 2:
		queueState = "warn"
	}
	lights = append(lights, lightRow{"任务队列", queueState, fmt.Sprintf("待领%d · 渲染中%d", qQueued, qRunning)})
	if at, ok := a.st.LastJobDoneAt(); ok {
		if t, err := time.ParseInLocation(time.RFC3339, at, time.Local); err == nil {
			d := time.Since(t)
			doneState, doneTxt := "ok", ""
			switch {
			case d < 15*time.Minute:
				doneTxt = fmt.Sprintf("%d分钟前", int(d.Minutes()))
			case d < 2*time.Hour:
				doneState = "warn"
				doneTxt = fmt.Sprintf("%d分钟前", int(d.Minutes()))
			default:
				doneState = "bad"
				doneTxt = fmt.Sprintf("%d小时前", int(d.Hours()))
			}
			lights = append(lights, lightRow{"最近完成", doneState, doneTxt})
		}
	} else {
		lights = append(lights, lightRow{"最近完成", "bad", "从未完成"})
	}
	return lights
}

// llmStatusText 大模型连接与套餐余额(面板加载/轮询即实测 Token Plan 端点, 6s 超时)。
func (a *API) llmStatusText() (conn, bal string) {
	// 大模型状态(2026-11-28): 面板加载即实测 Token Plan 端点 —— 连接与余额是同一次请求
	// (官方 credits-get: GET /platform/token_plan, tp- key 专用), 与 OSS 连通卡同模式。
	if !a.llm.Enabled() {
		return "未配置", "—"
	} else {
		tLLM := time.Now()
		tctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		tp, err := a.llm.TokenPlanStatus(tctx)
		cancel()
		if err != nil {
			msg := err.Error()
			if len(msg) > 24 {
				msg = msg[:24] + "…"
			}
			conn = "失败: " + msg
			bal = "—"
		} else {
			conn = fmt.Sprintf("正常 · %dms", time.Since(tLLM).Milliseconds())
			total, rem := tp.Quota.TotalCredits, tp.Quota.RemainingCredits
			pct := 0.0
			if total > 0 {
				pct = float64(rem) / float64(total) * 100
			}
			end := tp.Period.EndAt
			if len(end) >= 10 {
				end = end[:10]
			}
			renew := "续费关"
			if tp.AutoRenew {
				renew = "续费开"
			}
			bal = fmt.Sprintf("%.1f%% · %d/%d亿 · 至%s · %s",
				pct, rem/100000000, total/100000000, end, renew)
		}
	}
	return conn, bal
}

// ossStatusText OSS 存储用量与连通(同一次 GetBucketStat, 页面加载/轮询即实测网络往返)。
func (a *API) ossStatusText() (storageTxt, link string) {
	// OSS 连通: 与存储卡共用同一次 GetBucketStat(页面加载即实测一次网络往返)
	tOss := time.Now()
	if storage, objects, err := ossBucketStat(); err == nil {
		storageTxt = fmt.Sprintf("%s · %d 个", humanBytes(storage), objects)
		link = fmt.Sprintf("正常 · %dms", time.Since(tOss).Milliseconds())
	} else if strings.Contains(err.Error(), "未配置") {
		storageTxt, link = "—", "未配置"
	} else {
		storageTxt = "—"
		msg := err.Error()
		if len(msg) > 26 {
			msg = msg[:26] + "…"
		}
		link = "不可达 " + msg
	}
	return storageTxt, link
}

// handleAdminSiteTrend GET /api/v1/admin/sitetrend?g=day|week|month
// 官网访问趋势按粒度切换: 返回升序 [label, pv, uv, 壁纸下载, 客户端下载] 序列。
func (a *API) handleAdminSiteTrend(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	rows, err := a.st.SiteTrend(r.URL.Query().Get("g"))
	if err != nil {
		writeFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([][]any, 0, len(rows))
	for _, t := range rows {
		items = append(items, []any{t.Label, t.PV, t.UV, t.WallDL, t.ClientDL})
	}
	writeOK(w, map[string]any{"items": items})
}

// handleAdminStatus GET /api/v1/admin/status 轻量活状态(局部自动刷新: 前端 60s 轮询,
// 只替换状态灯与外部资源卡的 DOM —— 不整页重载/不重画图表/不关详情抽屉)。
// 含 4 状态灯 + 大模型/OSS 外呼实测 + 今日 KPI 环比; 图表与表格数据不在此端点。
func (a *API) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	// 今日 KPI + 环比(近 2 天)
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	var todayGen, todayOK, prevGen, prevOK int64
	if _, _, daily, err := a.st.GenStats(2); err == nil {
		for _, d := range daily {
			switch d.Day {
			case today:
				todayGen, todayOK = d.Total, d.Success
			case yesterday:
				prevGen, prevOK = d.Total, d.Success
			}
		}
	}
	var todayImg, prevImg int64
	if _, _, _, _, siteDaily, err := a.st.SiteStats(2); err == nil {
		for _, d := range siteDaily {
			switch d.Day {
			case today:
				todayImg = d.ImgDL
			case yesterday:
				prevImg = d.ImgDL
			}
		}
	}
	rate := "—"
	if todayGen > 0 {
		rate = fmt.Sprintf("%.1f%%", float64(todayOK)*100/float64(todayGen))
	}
	genDiff, genCls := diffText(todayGen, prevGen)
	okDiff, okCls := diffText(todayOK, prevOK)
	imgDiff, imgCls := diffText(todayImg, prevImg)
	llmConn, llmBal := a.llmStatusText()
	ossSt, ossLink := a.ossStatusText()
	qQ, qR, _ := a.st.JobCounts()
	writeOK(w, map[string]any{
		"lights":       a.buildLights(),
		"sched_card":   fmt.Sprintf("%s · 待领%d 渲染中%d", a.schedStatusText(), qQ, qR),
		"agent_card":   a.agentStatusText(),
		"llm_conn":     llmConn,
		"llm_bal":      llmBal,
		"oss":          ossSt,
		"oss_link":     ossLink,
		"prompts_conf": a.promptsConfStatus(),
		"today_gen":    todayGen,
		"today_ok":     todayOK,
		"rate":         rate,
		"today_img":    todayImg,
		"gen_diff":     genDiff, "gen_cls": genCls,
		"ok_diff": okDiff, "ok_cls": okCls,
		"img_diff": imgDiff, "img_cls": imgCls,
	})
}

func (a *API) handleAdmin(w http.ResponseWriter, r *http.Request) {
	if a.adminToken == "" || r.URL.Query().Get("token") != a.adminToken {
		http.NotFound(w, r)
		return
	}
	data := map[string]any{"App": appNameCN, "Version": a.version}

	// ---- 用户 + 画像 ----
	prefRows, _ := a.st.AdminUserPrefRows()
	dict := a.loadPrompts().Dict()
	userRows := make([]userTblRow, 0, len(prefRows))
	for _, pr := range prefRows {
		tops := dimTops(dict, pr.Profile, pr.Disliked)
		disN := 0
		if pr.Disliked != "" {
			var arr []string
			if err := json.Unmarshal([]byte(pr.Disliked), &arr); err == nil {
				disN = len(arr)
			}
		}
		userRows = append(userRows, userTblRow{
			UserID: pr.UserID, CreatedAt: pr.CreatedAt, LastAt: pr.LastPromptAt,
			PromptCount: pr.PromptCount, PackCN: packCN(pr.Packs),
			Style: tops["style"], Subject: tops["subject"], Palette: tops["palette"],
			Mood: tops["mood"], Comp: tops["composition"],
			DevN:     pr.DevN,
			DislikeN: disN, Disabled: pr.Disabled, VIP: pr.VIP,
		})
	}
	data["UserRows"] = userRows

	// ---- KPI ----
	usersN := int64(len(prefRows))
	var kNew7 int64
	day7 := time.Now().AddDate(0, 0, -6).Format("2006-01-02")
	growth, _ := a.st.UserGrowthDaily(90)
	gRows := make([][]any, 0, len(growth))
	for _, g := range growth {
		gRows = append(gRows, []any{g.Day, g.New})
		if g.Day >= day7 {
			kNew7 += g.New
		}
	}
	data["KUsers"], data["KNew7"] = usersN, kNew7

	var kTodayGen, kTodayOK int64
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	var kPrevGen, kPrevOK int64
	genTotal, genOK, genDaily, _ := a.st.GenStats(30)
	gdRows := make([][]any, 0, len(genDaily))
	for i := len(genDaily) - 1; i >= 0; i-- { // 倒序转升序
		d := genDaily[i]
		gdRows = append(gdRows, []any{d.Day, d.Total, d.Success})
		if d.Day == today {
			kTodayGen, kTodayOK = d.Total, d.Success
		}
		if d.Day == yesterday {
			kPrevGen, kPrevOK = d.Total, d.Success
		}
	}
	rate := "—"
	if genTotal > 0 {
		rate = fmt.Sprintf("%.1f%%", float64(genOK)*100/float64(genTotal))
	}
	data["KTodayGen"], data["KTodayOK"], data["KRate"] = kTodayGen, kTodayOK, rate
	// 环比(五主题·概览 KPI): 今日 vs 昨日
	data["KTodayGenD"], data["KTodayGenCls"] = diffText(kTodayGen, kPrevGen)
	data["KTodayOKD"], data["KTodayOKCls"] = diffText(kTodayOK, kPrevOK)

	pv, uv, dl, imgDL, siteDaily, _ := a.st.SiteStats(30)
	pickDL, _ := a.st.SiteEventCount("pick_dl") // 官网大神审美下载(与 img_dl 合并=壁纸下载口径)
	data["KPV"], data["KUV"], data["KDL"], data["KImgDL"] = pv, uv, dl, imgDL+pickDL
	apkDL, _ := a.st.SiteEventCount("apk_dl")
	data["KApkDL"] = apkDL
	stRows := make([][]any, 0, len(siteDaily))
	var kTodayImg, kPrevImg int64
	for i := len(siteDaily) - 1; i >= 0; i-- {
		s := siteDaily[i]
		stRows = append(stRows, []any{s.Day, s.PV, s.UV, s.DL, s.ImgDL})
		if s.Day == today {
			kTodayImg = s.ImgDL
		}
		if s.Day == yesterday {
			kPrevImg = s.ImgDL
		}
	}
	data["KTodayImgDL"] = kTodayImg
	data["KTodayImgDLD"], data["KTodayImgDLCls"] = diffText(kTodayImg, kPrevImg)

	// ---- 出图按通道 / 分辨率 / combo ----
	// 口径(负责人 2026-11-17): 只分池缓冲(pregen)/出图机直出(gen), 数据=archive 完成量;
	// 旧 prompt_records.source 的 llm/local 是提示词决策来源, 不再用于此图。
	srcRows, _ := a.st.GenDailyByKind(30)
	kindCN := map[string]string{"pregen": "池缓冲", "gen": "直出"}
	daysSet := map[string]bool{}
	srcSeen := map[string]map[string]int64{}
	for _, r := range srcRows {
		daysSet[r.Day] = true
		name := kindCN[r.Source]
		if name == "" {
			name = r.Source
		}
		if srcSeen[name] == nil {
			srcSeen[name] = map[string]int64{}
		}
		srcSeen[name][r.Day] = r.Total
	}
	var dayList []string
	for d := range daysSet {
		dayList = append(dayList, d)
	}
	sort.Strings(dayList)
	srcSeries := map[string][]int64{}
	srcNames := make([]string, 0, len(srcSeen))
	for n := range srcSeen {
		srcNames = append(srcNames, n)
	}
	sort.Strings(srcNames)
	for _, n := range srcNames {
		series := make([]int64, 0, len(dayList))
		for _, d := range dayList {
			series = append(series, srcSeen[n][d])
		}
		srcSeries[n] = series
	}

	resRows, _ := a.st.ResolutionTop(30, 10)
	resPairs := make([][2]any, 0, len(resRows))
	for _, r := range resRows {
		resPairs = append(resPairs, [2]any{fmt.Sprintf("%dx%d", r.W, r.H), r.N})
	}

	comboRows, _ := a.st.ComboFreq(30)
	useSubj, useStyle := buildComboUse(dict, comboRows)

	// ---- 偏好聚合 ----
	packs, likes, dislikes := buildPrefAgg(dict, prefRows)
	likeOut := map[string][][2]any{}
	for _, d := range dict {
		likeOut[d.ID] = reversePairs(topN(likes[d.ID], 10))
	}

	// ---- 用量 ----
	usageRows, _ := a.st.UsageDaily(7)
	uDays := make([]string, 0, len(usageRows))
	uLLM := make([]int64, 0, len(usageRows))
	uGen := make([]int64, 0, len(usageRows))
	for _, u := range usageRows {
		uDays = append(uDays, u.Day)
		uLLM = append(uLLM, u.LLM)
		uGen = append(uGen, u.Gen)
	}

	// ---- 系统 ----
	schema, _ := a.st.CurrentSchema()
	pgTotal, pgReady, _ := a.st.PregenStats()
	data["KSchema"] = schema
	data["KPregen"] = fmt.Sprintf("%d / %d", pgReady, pgTotal)
	data["KQuotaG"] = fmt.Sprintf("%d / %d", a.genHour, a.genDay)
	data["KAgent"] = a.agentStatusText()
	// 任务调度(m016 心跳): 队列在云服务进程, 面板跨进程回读——停摆即"停滞"
	qQueued, qRunning, _ := a.st.JobCounts()
	data["KSched"] = fmt.Sprintf("%s · 待领%d 渲染中%d", a.schedStatusText(), qQueued, qRunning)

	data["Lights"] = a.buildLights()

	// 概览异常区: 最近失败任务
	if fails, err := a.st.AdminFailedJobs(8); err == nil {
		data["FailRows"] = fails
	} else {
		data["FailRows"] = []store.AdminFailRow{}
	}
	// 运维·数据库大小(SQLite 单文件会静默膨胀)
	data["KDB"] = "—"
	if fi, err := os.Stat(filepath.Join(a.dataDir, "cloud.db")); err == nil {
		data["KDB"] = humanBytes(fi.Size())
	}
	data["KQuotaL"] = fmt.Sprintf("%d / %d", a.llmHour, a.llmDay)
	llmConn, llmBal := a.llmStatusText()
	data["KLLMConn"], data["KLLMBal"] = llmConn, llmBal
	ossSt, ossLink := a.ossStatusText()
	data["KOss"], data["KOssLink"] = ossSt, ossLink
	data["KPROMPTS"] = a.promptsConfStatus()

	verRows, _ := a.st.DeviceVerDist()
	verMapPC, verMapAndroid := map[string]int64{}, map[string]int64{}
	for _, v := range verRows {
		switch v.Type {
		case "pc":
			verMapPC[v.Ver] = v.N
		case "android":
			verMapAndroid[v.Ver] = v.N
		}
		// unknown/tablet 等极少量杂型不入图(m008 已把存量回填 pc, 正常应为 0)
	}

	// ---- 表格 ----
	// 出图流水只留运营字段(五主题·内容): 提示词全文不再内嵌页面(排障走服务端 prompt_records)。
	type pr struct {
		At, User, Source, WorkflowID string
		W, H                         int
		Success                      bool
	}
	var prompts []pr
	if rows, err := a.st.AdminRecentPrompts(20); err == nil {
		for _, x := range rows {
			prompts = append(prompts, pr{x.At, x.UserID, x.Source, x.WorkflowID, x.Width, x.Height, x.Success})
		}
	}
	data["Prompts"] = prompts

	type sg struct{ At, User, Type, Detail string }
	var sigs []sg
	if rows, err := a.st.AdminRecentSignals(30); err == nil {
		for _, x := range rows {
			sigs = append(sigs, sg{x.At, x.UserID, x.Type, x.Detail})
		}
	}
	data["Signals"] = sigs

	if jobs, err := a.st.AdminRecentJobs(15); err == nil {
		data["Jobs"] = jobs
	} else {
		data["Jobs"] = []store.AdminJobRow{}
	}
	if devs, err := a.st.AdminDeviceRows(50); err == nil {
		data["Devices"] = devs
	} else {
		data["Devices"] = []store.AdminDeviceRow{}
	}
	if evs, err := a.st.AdminRecentSiteEvents(20); err == nil {
		data["SiteEvents"] = evs
	} else {
		data["SiteEvents"] = []store.SiteEventRow{}
	}

	// ---- 图表数据(JSON 内嵌) ----
	chart := map[string]any{
		"gen_daily":  gdRows,
		"growth":     gRows,
		"site_daily": stRows,
		"src":        map[string]any{"days": dayList, "series": srcSeries},
		"res":        reversePairs(resPairs),
		"packs":      reversePairs(topN(packs, 12)),
		"likes":      likeOut,
		"dislikes":   reversePairs(topN(dislikes, 10)),
		"usage":      map[string]any{"days": uDays, "llm": uLLM, "gen": uGen},
		"verpc":      reversePairs(topN64(verMapPC, 20)),
		"verandroid": reversePairs(topN64(verMapAndroid, 20)),
		"use":        map[string]any{"subject": reversePairs(topN64(useSubj, 10)), "style": reversePairs(topN64(useStyle, 10))},
	}
	b, err := json.Marshal(chart)
	if err != nil {
		b = []byte("{}")
	}
	data["DataJS"] = template.JS(b)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = adminTmpl.Execute(w, data)
}

// registerAdmin 管理面板 4 条路由: 面板模式(--panel)直连; cloud 模式经 adminViaPanel 反代。
func (a *API) registerAdmin(mux *http.ServeMux, wrap func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /admin", wrap(a.handleAdmin))
	mux.Handle("POST /api/v1/admin/users/delete", wrap(a.handleAdminDeleteUser))
	mux.Handle("GET /api/v1/admin/users/{uid}/detail", wrap(a.handleAdminUserDetail))
	mux.Handle("POST /api/v1/admin/users/{uid}/profile", wrap(a.handleAdminUserProfileSave))
	mux.Handle("GET /api/v1/admin/status", wrap(a.handleAdminStatus))
	mux.Handle("GET /api/v1/admin/prompts", wrap(a.handleAdminPromptsGet))
	mux.Handle("POST /api/v1/admin/prompts", wrap(a.handleAdminPromptsSave))
	mux.Handle("POST /api/v1/admin/prompts/rollback", wrap(a.handleAdminPromptsRollback))
	mux.Handle("GET /api/v1/admin/picks", wrap(a.handleAdminPicksList))
	mux.Handle("POST /api/v1/admin/picks/toggle", wrap(a.handleAdminPickToggle))
	mux.Handle("GET /api/v1/admin/sitetrend", wrap(a.handleAdminSiteTrend))
	mux.Handle("POST /api/v1/admin/users/{uid}/vip", wrap(a.handleAdminUserVIP))
	mux.Handle("GET /api/v1/admin/workflow", wrap(a.handleAdminWorkflowGet))
	mux.Handle("POST /api/v1/admin/workflow", wrap(a.handleAdminWorkflowSet))
	mux.Handle("GET /admin/migrate-oss", wrap(a.handleMigrateOSS))
	mux.Handle("GET /admin/echarts.min.js", wrap(a.handleEcharts))
}

// adminViaPanel P3 面板/调度分离: cloud 进程把管理路由反代到面板进程(默认 127.0.0.1:8708),
// 面板重启只影响 /admin, 服务面零波及; panelAddr 为空(测试/单进程开发)时直连本地 handler。
func (a *API) adminViaPanel() func(http.HandlerFunc) http.Handler {
	if a.panelAddr == "" {
		return func(h http.HandlerFunc) http.Handler { return h }
	}
	target, err := url.Parse("http://" + a.panelAddr)
	if err != nil {
		a.logf("面板地址无效(%q), 管理路由直连: %v", a.panelAddr, err)
		return func(h http.HandlerFunc) http.Handler { return h }
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		a.logf("面板进程不可达(%s) %s: %v", a.panelAddr, r.URL.Path, err)
		writeFail(w, http.StatusServiceUnavailable, "面板进程不可达")
	}
	return func(http.HandlerFunc) http.Handler { return rp }
}

// PanelRoutes 面板模式路由(--panel): 仅管理面板; 不含客户端API/agent/官网, 也不跑调度。
func (a *API) PanelRoutes() http.Handler {
	mux := http.NewServeMux()
	a.registerAdmin(mux, func(h http.HandlerFunc) http.Handler { return h })
	return mux
}

// schedStatusText 看板用: 调度服务心跳(队列进程每 10s 落库 m016, 面板跨进程回读)。
func (a *API) schedStatusText() string {
	ts, ok := a.st.SchedTick()
	if !ok {
		return "未见心跳"
	}
	d := time.Since(time.Unix(ts, 0))
	switch {
	case d < 45*time.Second:
		return fmt.Sprintf("正常 · %d秒前", int(d.Seconds()))
	case d < 10*time.Minute:
		return fmt.Sprintf("偏慢 · %d秒前", int(d.Seconds()))
	default:
		return fmt.Sprintf("停滞 · %d分钟前", int(d.Minutes()))
	}
}

// agentStatusText 看板用: 出图机代理在线状态(每台最近一次 claim/rendered 请求时间)。
// 心跳源合并: DB(m017 agent_state, 面板进程/服务重启后视角) ∪ 服务进程内存(更新鲜),
// 按 agent_id 取较新; 单台保持原格式, 多台逐台列出(机器名 · 状态)。
func (a *API) agentStatusText() string {
	type seen struct {
		ts  int64
		ver string
	}
	merge := map[string]seen{}
	if rows, err := a.st.AgentStates(); err == nil {
		for _, r := range rows {
			merge[r.ID] = seen{ts: r.LastSeen, ver: r.Version}
		}
	}
	a.agentMu.Lock()
	for id, ts := range a.agentSeen {
		cur := merge[id]
		if ts > cur.ts {
			cur.ts = ts
		}
		if v := a.agentVer[id]; v != "" {
			cur.ver = v
		}
		merge[id] = cur
	}
	for id, v := range a.agentVer { // 内存已报版本但尚未落库的台
		if _, ok := merge[id]; !ok && v != "" {
			merge[id] = seen{ver: v}
		}
	}
	a.agentMu.Unlock()

	if len(merge) == 0 {
		return "未连接"
	}
	ids := make([]string, 0, len(merge))
	for id := range merge {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	line := func(id string, s seen) string {
		if s.ts == 0 {
			if s.ver != "" {
				return fmt.Sprintf("%s 未连接(v%s)", id, s.ver)
			}
			return id + " 未连接"
		}
		d := time.Since(time.Unix(s.ts, 0))
		switch {
		case d < 2*time.Minute:
			if s.ver != "" {
				return fmt.Sprintf("%s 在线·v%s·%d秒前", id, s.ver, int(d.Seconds()))
			}
			return fmt.Sprintf("%s 在线·%d秒前", id, int(d.Seconds()))
		case d < time.Hour:
			return fmt.Sprintf("%s 离线·%d分钟前", id, int(d.Minutes()))
		default:
			return fmt.Sprintf("%s 离线·%d小时前", id, int(d.Hours()))
		}
	}
	// 单台/多台一律显示机器名(负责人 2026-12-20: 任何时候都要看到是哪台在线/离线)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, line(id, merge[id]))
	}
	return strings.Join(parts, "; ")
}
