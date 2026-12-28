package store

import "time"

// 管理看板查询(只读)。

// AdminPromptRow 看板用出图记录。
type AdminPromptRow struct {
	At         string
	UserID     string
	Source     string
	WorkflowID string
	Positive   string
	Negative   string
	Width      int
	Height     int
	Success    bool
}

// AdminRecentPrompts 最近 n 条出图记录。
func (s *Store) AdminRecentPrompts(n int) ([]AdminPromptRow, error) {
	rows, err := s.db.Query(`SELECT at, user_id, COALESCE(source,''), COALESCE(workflow_id,''), COALESCE(positive,''), COALESCE(negative,''), width, height, success
FROM prompt_records ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminPromptRow
	for rows.Next() {
		var r AdminPromptRow
		var success int
		if err := rows.Scan(&r.At, &r.UserID, &r.Source, &r.WorkflowID, &r.Positive, &r.Negative, &r.Width, &r.Height, &success); err != nil {
			return nil, err
		}
		r.Success = success != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminSignalRow 看板用漂移事件。
type AdminSignalRow struct {
	At     string
	UserID string
	Type   string
	Detail string
}

// AdminRecentSignals 最近 n 条漂移事件。
func (s *Store) AdminRecentSignals(n int) ([]AdminSignalRow, error) {
	rows, err := s.db.Query(`SELECT at, user_id, type, COALESCE(detail,'') FROM signals ORDER BY at DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminSignalRow
	for rows.Next() {
		var r AdminSignalRow
		if err := rows.Scan(&r.At, &r.UserID, &r.Type, &r.Detail); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminJobRow 看板用任务行。
type AdminJobRow struct {
	JobID    string
	Kind     string
	Priority string
	Status   string
	Error    string
}

// AdminRecentJobs 最近 n 条任务。
func (s *Store) AdminRecentJobs(n int) ([]AdminJobRow, error) {
	rows, err := s.db.Query(`SELECT job_id, kind, priority, status, COALESCE(error,'') FROM jobs ORDER BY created_at DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminJobRow
	for rows.Next() {
		var r AdminJobRow
		if err := rows.Scan(&r.JobID, &r.Kind, &r.Priority, &r.Status, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------- 官网统计 ----------

// SiteDailyRow 官网某天的统计行。
type SiteDailyRow struct {
	Day   string
	PV    int64
	UV    int64
	DL    int64
	ImgDL int64
}

// RecordSiteEvent 记录一次官网事件(kind: pv=页面浏览 / dl=客户端下载 / img_dl=图片下载;
// iph 为访客匿名哈希或 user_id, ip 为访客来源明文 IP(供区域分析))。
func (s *Store) RecordSiteEvent(kind, iph, ip string) error {
	_, err := s.db.Exec(`INSERT INTO site_events(ts, kind, iph, ip) VALUES(?,?,?,?)`,
		time.Now().Format(timeFmt), kind, iph, ip)
	return err
}

// SiteStats 官网统计: 总 PV / 总 UV / 总客户端下载 / 总图片下载 + 近 n 天按天明细(日期倒序)。
func (s *Store) SiteStats(n int) (pv, uv, dl, imgDL int64, daily []SiteDailyRow, err error) {
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM site_events WHERE kind='pv'`).Scan(&pv); err != nil {
		return
	}
	if err = s.db.QueryRow(`SELECT COUNT(DISTINCT iph) FROM site_events WHERE kind='pv' AND iph<>''`).Scan(&uv); err != nil {
		return
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM site_events WHERE kind='dl'`).Scan(&dl); err != nil {
		return
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM site_events WHERE kind='img_dl'`).Scan(&imgDL); err != nil {
		return
	}
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, qErr := s.db.Query(`SELECT substr(ts,1,10) AS d,
  COUNT(CASE WHEN kind='pv' THEN 1 END),
  COUNT(DISTINCT CASE WHEN kind='pv' AND iph<>'' THEN iph END),
  COUNT(CASE WHEN kind='dl' THEN 1 END),
  COUNT(CASE WHEN kind='img_dl' THEN 1 END)
FROM site_events WHERE ts >= ? GROUP BY d ORDER BY d DESC`, since)
	if qErr != nil {
		err = qErr
		return
	}
	defer rows.Close()
	for rows.Next() {
		var r SiteDailyRow
		if err = rows.Scan(&r.Day, &r.PV, &r.UV, &r.DL, &r.ImgDL); err != nil {
			return
		}
		daily = append(daily, r)
	}
	err = rows.Err()
	return
}

// SiteTrendRow 官网趋势聚合行(标签升序)。
type SiteTrendRow struct {
	Label    string // day=YYYY-MM-DD / week=该周周一 / month=YYYY-MM
	PV       int64
	UV       int64
	WallDL   int64 // 壁纸下载 = img_dl(客户端取图) + pick_dl(官网优选下载)
	ClientDL int64 // 客户端安装包下载(dl)
}

// SiteTrend 官网浏览量/下载量按粒度聚合: day=近30天 / week=近13周(周一对齐) / month=近12月。
// UV 为窗口内去重访客; 未知粒度回退 day。
func (s *Store) SiteTrend(g string) ([]SiteTrendRow, error) {
	var since, labelExpr string
	switch g {
	case "week":
		since = time.Now().AddDate(0, 0, -91).Format(timeFmt)
		// 所属自然周的周一: 退 (weekday+6)%7 天(周一退0/周日退6), 精确归本周一
		labelExpr = `substr(date(ts,'-' || ((strftime('%w', ts) + 6) % 7) || ' days'),1,10)`
	case "month":
		since = time.Now().AddDate(0, 0, -365).Format(timeFmt)
		labelExpr = `substr(ts,1,7)`
	default:
		since = time.Now().AddDate(0, 0, -30).Format(timeFmt)
		labelExpr = `substr(ts,1,10)`
	}
	rows, err := s.db.Query(`SELECT `+labelExpr+` AS label,
  COUNT(CASE WHEN kind='pv' THEN 1 END),
  COUNT(DISTINCT CASE WHEN kind='pv' AND iph<>'' THEN iph END),
  COUNT(CASE WHEN kind='img_dl' OR kind='pick_dl' THEN 1 END),
  COUNT(CASE WHEN kind='dl' THEN 1 END)
FROM site_events WHERE ts >= ? AND kind IN ('pv','img_dl','pick_dl','dl')
GROUP BY label ORDER BY label`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SiteTrendRow{}
	for rows.Next() {
		var r SiteTrendRow
		if err := rows.Scan(&r.Label, &r.PV, &r.UV, &r.WallDL, &r.ClientDL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SiteEventRow 看板用官网事件行。
type SiteEventRow struct {
	TS   string
	Kind string
	IPh  string
	IP   string
}

// AdminRecentSiteEvents 最近 n 条官网事件(含 IP, 供区域分析)。
func (s *Store) AdminRecentSiteEvents(n int) ([]SiteEventRow, error) {
	rows, err := s.db.Query(`SELECT ts, kind, iph, ip FROM site_events ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SiteEventRow
	for rows.Next() {
		var r SiteEventRow
		if err := rows.Scan(&r.TS, &r.Kind, &r.IPh, &r.IP); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------- 出图统计 ----------

// GenDailyRow 某天的出图统计行。
type GenDailyRow struct {
	Day     string
	Total   int64
	Success int64
}

// GenStats 出图统计: 总出图 / 成功出图 + 近 n 天按天明细(日期倒序)。
func (s *Store) GenStats(n int) (total, success int64, daily []GenDailyRow, err error) {
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM prompt_records`).Scan(&total); err != nil {
		return
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM prompt_records WHERE success=1`).Scan(&success); err != nil {
		return
	}
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, qErr := s.db.Query(`SELECT substr(at,1,10) AS d,
  COUNT(*),
  COUNT(CASE WHEN success=1 THEN 1 END)
FROM prompt_records WHERE at >= ? GROUP BY d ORDER BY d DESC`, since)
	if qErr != nil {
		err = qErr
		return
	}
	defer rows.Close()
	for rows.Next() {
		var r GenDailyRow
		if err = rows.Scan(&r.Day, &r.Total, &r.Success); err != nil {
			return
		}
		daily = append(daily, r)
	}
	err = rows.Err()
	return
}

// ---------- P0 看板改版(2026-11-06): 分页签 + 统计图表 ----------

// GrowthRow 某日新增用户行。
type GrowthRow struct {
	Day string
	New int64
}

// UserGrowthDaily 近 n 天每日新增用户(日期升序)。
func (s *Store) UserGrowthDaily(n int) ([]GrowthRow, error) {
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, err := s.db.Query(`SELECT substr(created_at,1,10) AS d, COUNT(*)
FROM users WHERE created_at >= ? GROUP BY d ORDER BY d`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GrowthRow
	for rows.Next() {
		var r GrowthRow
		if err := rows.Scan(&r.Day, &r.New); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UserPrefRow 看板用户行(含画像原料, 供偏好列与聚合分析)。
type UserPrefRow struct {
	UserID       string
	CreatedAt    string
	Disabled     bool
	PromptCount  int64
	LastPromptAt string
	Profile      string // JSON map[string]float64, ""=无画像
	Packs        string // JSON []string, ""=旧档未设置, "[]"=显式清空
	Disliked     string // JSON []string
	ClientVer    string // 最近上报的客户端版本, ""=尚未上报
	DevN         int64  // 绑定设备数(devices 表, 面板用户列)
	VIP          bool   // VIP: 不限配额(面板列表徽标+详情开关)
}

// AdminUserPrefRows 全部用户 LEFT JOIN 画像快照 + 出图数/最近出图(最近出图倒序, 无出图按注册倒序)。
// 出图数口径 = archive 表(服务端归档, 两端一致; 负责人 2026-12-02: 安卓无上报导致
// prompt_records 口径下安卓用户恒为0, 预览有图而计数为零)——与详情"出图预览"同源。
func (s *Store) AdminUserPrefRows() ([]UserPrefRow, error) {
	rows, err := s.db.Query(`SELECT u.user_id, u.created_at, u.disabled,
  COALESCE((SELECT COUNT(*) FROM archive p WHERE p.user_id = u.user_id), 0),
  COALESCE((SELECT MAX(p.created_at) FROM archive p WHERE p.user_id = u.user_id), '') AS last_at,
  COALESCE(pr.profile, ''), COALESCE(pr.packs, ''), COALESCE(pr.disliked, ''), u.client_ver,
  COALESCE((SELECT COUNT(*) FROM devices d WHERE d.user_id = u.user_id), 0) AS dev_n,
  u.vip
FROM users u LEFT JOIN user_profiles pr ON pr.user_id = u.user_id
ORDER BY last_at DESC, u.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserPrefRow
	for rows.Next() {
		var r UserPrefRow
		var disabled, vip int
		if err := rows.Scan(&r.UserID, &r.CreatedAt, &disabled, &r.PromptCount,
			&r.LastPromptAt, &r.Profile, &r.Packs, &r.Disliked, &r.ClientVer, &r.DevN, &vip); err != nil {
			return nil, err
		}
		r.Disabled = disabled != 0
		r.VIP = vip != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminDeleteUser 管理员删除身份(面板清理配对残留的孤儿身份用; 负责人 2026-11-12 定):
// 空壳(无出图且无画像)直接删; 有数据须 force=前端二次确认后级联全清。
// 级联=遍历全部含 user_id 列的表(免维护表清单); usage_counters 的 scope 是 "uid" 或 "uid@android" 形式, 单独处理。
func (s *Store) AdminDeleteUser(userID string, force bool) (deleted, needForce bool, err error) {
	var prompts int
	var packs string
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM prompt_records WHERE user_id=?`, userID).Scan(&prompts)
	_ = s.db.QueryRow(`SELECT COALESCE(packs,'') FROM user_profiles WHERE user_id=?`, userID).Scan(&packs)
	if prompts == 0 && packs == "" {
		force = true // 空壳: 无需二次确认
	} else if !force {
		return false, true, nil
	}
	// 单条查询定位含 user_id 的表(pragma_table_info 表值函数)——
	// 此前 trows 未关闭即嵌套 crows(PRAGMA), MaxOpenConns(1) 下内层永久等连接,
	// 连接池被占死 → 面板所有查询排队挂死(负责人 2026-11-30 两次删除后复现)。
	trows, err := s.db.Query(`SELECT m.name FROM sqlite_master m WHERE m.type='table'
  AND EXISTS (SELECT 1 FROM pragma_table_info(m.name) WHERE name='user_id')`)
	if err != nil {
		return false, false, err
	}
	var tables []string
	for trows.Next() {
		var name string
		if err := trows.Scan(&name); err != nil {
			trows.Close()
			return false, false, err
		}
		tables = append(tables, name)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return false, false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, false, err
	}
	for _, t := range tables {
		if _, err := tx.Exec(`DELETE FROM `+t+` WHERE user_id=?`, userID); err != nil {
			tx.Rollback()
			return false, false, err
		}
	}
	// 列名是 user_id(双端配额行 = uid 或 uid@android); 此前误写 scope 必报 no such column(潜伏第二雷)。
	if _, err := tx.Exec(`DELETE FROM usage_counters WHERE user_id=? OR user_id LIKE ?`, userID, userID+"@%"); err != nil {
		tx.Rollback()
		return false, false, err
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	return true, false, nil
}

// DeviceVerRow 设备版本分布行(按设备类型拆分)。
type DeviceVerRow struct {
	Type string // pc | android | 其他原样
	Ver  string // devices.app_version, 空归"未上报"
	N    int64
}

// DeviceVerDist 各设备类型的应用版本设备数(设备页同源上报, 比 users.client_ver 全面)。
func (s *Store) DeviceVerDist() ([]DeviceVerRow, error) {
	rows, err := s.db.Query(`SELECT COALESCE(NULLIF(device_type,''),'unknown'),
  COALESCE(NULLIF(app_version,''),'未上报'), COUNT(*)
FROM devices GROUP BY 1, 2 ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceVerRow
	for rows.Next() {
		var r DeviceVerRow
		if err := rows.Scan(&r.Type, &r.Ver, &r.N); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GenSourceRow 某日某出图通道的完成量行(Source 存 archive.kind: pregen=池缓冲, gen=直出)。
type GenSourceRow struct {
	Day    string
	Source string
	Total  int64
}

// GenDailyByKind 近 n 天按天×出图通道的完成量(archive 永久保留; 负责人 2026-11-17 口径:
// 只分池缓冲/直出——旧 prompt_records.source 的 llm/local 是"提示词决策来源", local=LLM
// 失败回退的本地引擎, 与出图通道是两回事, 看板不再用它)。
func (s *Store) GenDailyByKind(n int) ([]GenSourceRow, error) {
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, err := s.db.Query(`SELECT substr(created_at,1,10) AS d, kind, COUNT(*)
FROM archive WHERE created_at >= ? GROUP BY d, kind ORDER BY d`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GenSourceRow
	for rows.Next() {
		var r GenSourceRow
		if err := rows.Scan(&r.Day, &r.Source, &r.Total); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResRow 分辨率统计行。
type ResRow struct {
	W, H int
	N    int64
}

// ResolutionTop 近 n 天成功出图的分辨率 Top(按量倒序)。
func (s *Store) ResolutionTop(n, limit int) ([]ResRow, error) {
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, err := s.db.Query(`SELECT width, height, COUNT(*) AS n FROM prompt_records
WHERE at >= ? AND success = 1 AND width > 0 AND height > 0
GROUP BY width, height ORDER BY n DESC LIMIT ?`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ResRow
	for rows.Next() {
		var r ResRow
		if err := rows.Scan(&r.W, &r.H, &r.N); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ComboCountRow combo 频次行(combo JSON 原文 + 次数)。
type ComboCountRow struct {
	Combo string
	N     int64
}

// ComboFreq 近 n 天成功出图的 combo 频次(按维聚合在调用侧做)。
func (s *Store) ComboFreq(n int) ([]ComboCountRow, error) {
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, err := s.db.Query(`SELECT combo, COUNT(*) AS n FROM prompt_records
WHERE at >= ? AND success = 1 AND combo <> '' GROUP BY combo`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ComboCountRow
	for rows.Next() {
		var r ComboCountRow
		if err := rows.Scan(&r.Combo, &r.N); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UsageDayRow 某日用量行。
type UsageDayRow struct {
	Day string
	LLM int64
	Gen int64
}

// UsageDaily 近 n 天用量按天(日期升序)。
func (s *Store) UsageDaily(n int) ([]UsageDayRow, error) {
	since := time.Now().AddDate(0, 0, -n).Format(timeFmt)
	rows, err := s.db.Query(`SELECT substr(hour,1,10) AS d, COALESCE(SUM(llm_count),0), COALESCE(SUM(gen_count),0)
FROM usage_counters WHERE hour >= ? GROUP BY d ORDER BY d`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageDayRow
	for rows.Next() {
		var r UsageDayRow
		if err := rows.Scan(&r.Day, &r.LLM, &r.Gen); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PregenStats 预生成池统计(总数 / 就绪数)。
func (s *Store) PregenStats() (total, ready int64, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(ready),0) FROM pregen`).Scan(&total, &ready)
	return
}

// CurrentSchema 当前迁移版本号(导出给看板)。
func (s *Store) CurrentSchema() (int, error) {
	return s.schemaVersion()
}

// AdminDeviceRow 设备行。
type AdminDeviceRow struct {
	Device, UserID, CreatedAt          string
	Type, Model, OS, OSVersion, AppVer string
	ScreenW, ScreenH                   int
}

// AdminDeviceRows 最近 n 条设备记录(注册/配对上报)。
func (s *Store) AdminDeviceRows(n int) ([]AdminDeviceRow, error) {
	rows, err := s.db.Query(`SELECT device, user_id, created_at, device_type, model, os, os_version,
  app_version, screen_w, screen_h FROM devices
ORDER BY COALESCE(NULLIF(last_seen,''), created_at) DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminDeviceRow
	for rows.Next() {
		var r AdminDeviceRow
		if err := rows.Scan(&r.Device, &r.UserID, &r.CreatedAt, &r.Type, &r.Model, &r.OS,
			&r.OSVersion, &r.AppVer, &r.ScreenW, &r.ScreenH); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SiteEventCount 某类官网事件总数(如 dl / apk_dl)。
func (s *Store) SiteEventCount(kind string) (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM site_events WHERE kind=?`, kind).Scan(&n)
	return n, err
}

// HasPCDevice 用户是否登记过 PC 设备(= 已与电脑端配对)。
func (s *Store) HasPCDevice(userID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE user_id=? AND device_type='pc'`, userID).Scan(&n)
	return n > 0, err
}

// ---------- 2026-11-29 看板五主题改版(概览状态灯/异常区 + 用户详情抽屉) ----------

// AdminFailRow 最近失败任务(概览异常区)。
type AdminFailRow struct {
	At, JobID, Kind, Error string
}

// AdminFailedJobs 最近 n 条失败任务(按失败时间倒序)。
func (s *Store) AdminFailedJobs(n int) ([]AdminFailRow, error) {
	rows, err := s.db.Query(`SELECT updated_at, job_id, kind, COALESCE(error,'')
FROM jobs WHERE status='failed' ORDER BY updated_at DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminFailRow
	for rows.Next() {
		var r AdminFailRow
		if err := rows.Scan(&r.At, &r.JobID, &r.Kind, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastJobDoneAt 最近一次任务完成时间(概览灯: 空=从未完成)。
func (s *Store) LastJobDoneAt() (string, bool) {
	var at string
	err := s.db.QueryRow(`SELECT MAX(updated_at) FROM jobs WHERE status='done'`).Scan(&at)
	if err != nil || at == "" {
		return "", false
	}
	return at, true
}

// AdminUserDevRow 用户详情: 设备行(带 last_seen)。
type AdminUserDevRow struct {
	Device, Type, Model, OS, OSVersion, AppVer string
	ScreenW, ScreenH                           int
	LastSeen                                   string
}

// AdminUserDevices 指定用户的设备(详情抽屉用)。
func (s *Store) AdminUserDevices(userID string) ([]AdminUserDevRow, error) {
	rows, err := s.db.Query(`SELECT device, COALESCE(device_type,''), COALESCE(model,''),
  COALESCE(os,''), COALESCE(os_version,''), COALESCE(app_version,''),
  COALESCE(screen_w,0), COALESCE(screen_h,0), COALESCE(last_seen,'')
FROM devices WHERE user_id=? ORDER BY COALESCE(NULLIF(last_seen,''), created_at) DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminUserDevRow
	for rows.Next() {
		var r AdminUserDevRow
		if err := rows.Scan(&r.Device, &r.Type, &r.Model, &r.OS, &r.OSVersion,
			&r.AppVer, &r.ScreenW, &r.ScreenH, &r.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminUserJobRow 用户详情: 任务流水行。
type AdminUserJobRow struct {
	At, JobID, Kind, Status, Error string
}

// AdminUserJobs 指定用户最近 n 条任务(详情抽屉排障用)。
func (s *Store) AdminUserJobs(userID string, n int) ([]AdminUserJobRow, error) {
	rows, err := s.db.Query(`SELECT updated_at, job_id, kind, status, COALESCE(error,'')
FROM jobs WHERE user_id=? ORDER BY updated_at DESC LIMIT ?`, userID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminUserJobRow
	for rows.Next() {
		var r AdminUserJobRow
		if err := rows.Scan(&r.At, &r.JobID, &r.Kind, &r.Status, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminUserEventRow 用户详情: 可归因访问事件(iph=user_id 的 img_dl 类, 含 IP)。
type AdminUserEventRow struct {
	TS, Kind, IP string
}

// AdminUserEvents 指定用户最近 n 条事件(详情抽屉: 最近访问 IP)。
func (s *Store) AdminUserEvents(userID string, n int) ([]AdminUserEventRow, error) {
	rows, err := s.db.Query(`SELECT ts, kind, ip FROM site_events
WHERE iph=? ORDER BY id DESC LIMIT ?`, userID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminUserEventRow
	for rows.Next() {
		var r AdminUserEventRow
		if err := rows.Scan(&r.TS, &r.Kind, &r.IP); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UserLastActive 用户最后活跃(users.last_active, TouchUser 每次鉴权刷新)。
func (s *Store) UserLastActive(userID string) (string, bool) {
	var at string
	err := s.db.QueryRow(`SELECT last_active FROM users WHERE user_id=?`, userID).Scan(&at)
	if err != nil || at == "" {
		return "", false
	}
	return at, true
}
