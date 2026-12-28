// Package store 云服务 SQLite 存储(首版单文件, 量大再迁 PostgreSQL)。
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"wallpaper/internal/taxonomy"

	_ "modernc.org/sqlite"
)

// Store 云服务存储句柄。
type Store struct {
	db *sql.DB
	// 任务等待策略(配置化, env AW_TASK_WAIT_HOURS / AW_TASK_RETRY_MIN 注入):
	// queued/failed 自创建起在 wait 内可(重)认领, 超时取消标失败; failed 重领需距
	// 上次更新 ≥ retry(防确定性失败热循环烧卡)。零值=默认 24h/10min。
	taskWait  time.Duration
	taskRetry time.Duration
}

// SetTaskWait 注入任务等待策略(启动时一次; 0/负值保留现值)。
func (s *Store) SetTaskWait(wait, retry time.Duration) {
	if wait > 0 {
		s.taskWait = wait
	}
	if retry > 0 {
		s.taskRetry = retry
	}
}

func (s *Store) waitDur() time.Duration {
	if s.taskWait > 0 {
		return s.taskWait
	}
	return 24 * time.Hour
}

func (s *Store) retryDur() time.Duration {
	if s.taskRetry > 0 {
		return s.taskRetry
	}
	return 10 * time.Minute
}

// Open 打开(并初始化)数据库。
func Open(path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite 单写
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	// 版本表: 记录已应用的迁移版本(既有生产库无此表 → 视为版本 0, 顺序补齐;
	// 所有迁移均写成幂等(IF NOT EXISTS / 守卫式 ALTER / 主键探测重建), 对旧库重放安全)。
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_version(version INTEGER NOT NULL)`); err != nil {
		return err
	}
	cur, err := s.schemaVersion()
	if err != nil {
		return err
	}
	for _, m := range migrations {
		if m.version <= cur {
			continue
		}
		if err := m.apply(s.db); err != nil {
			return fmt.Errorf("store 迁移 v%d 失败: %w", m.version, err)
		}
		if _, err := s.db.Exec(`INSERT INTO schema_version(version) VALUES(?)`, m.version); err != nil {
			return fmt.Errorf("store 迁移 v%d 版本落库失败: %w", m.version, err)
		}
	}
	return nil
}

// schemaVersion 返回已应用的最高迁移版本(空表视为 0)。
func (s *Store) schemaVersion() (int, error) {
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&v)
	return v, err
}

// migration 一次顺序迁移(版本号严格递增)。
type migration struct {
	version int
	apply   func(*sql.DB) error
}

// migrations 顺序迁移表: 新增迁移时追加更高版本, 勿改动既有项(保证旧库重放一致)。
var migrations = []migration{
	{1, m001BaselineSchema},
	{2, m002UserLastActive},
	{3, m003UserProfiles},
	{4, m004Pregen},
	{5, m005SiteEventIP},
	{6, m006ProfilePacks},
	{7, m007UserClientVer},
	{8, m008DeviceAttrs},
	{9, m009OssKey},
	{10, m0010JobRender},
	{11, m011Archive},
	{12, m012ArchiveRecipe},
	{13, m013FailedPregen},
	{14, m014DeviceManufacturer},
	{15, m015AgentState},
	{16, m016SchedState},
	{17, m017AgentMulti},
	{18, m018JobAgent},
	{19, m019ArchivePicked},
	{20, m020UserVIP},
}

// m001BaselineSchema 基线表结构(全部 IF NOT EXISTS, 对新库建表/对旧库无操作)。
func m001BaselineSchema(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
  user_id    TEXT PRIMARY KEY,
  token      TEXT NOT NULL,
  created_at TEXT NOT NULL,
  disabled   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS devices (
  device     TEXT,
  user_id    TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS prompt_records (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id         TEXT NOT NULL,
  at              TEXT NOT NULL,
  positive        TEXT,
  negative        TEXT,
  combo           TEXT,
  seed            INTEGER,
  width           INTEGER,
  height          INTEGER,
  workflow_id     TEXT,
  source          TEXT,
  duration_ms     INTEGER,
  success         INTEGER,
  profile_version INTEGER
);
CREATE INDEX IF NOT EXISTS idx_prompt_user ON prompt_records(user_id, at);
CREATE TABLE IF NOT EXISTS signals (
  id      TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  at      TEXT NOT NULL,
  type    TEXT NOT NULL,
  detail  TEXT,
  extra   TEXT
);
CREATE INDEX IF NOT EXISTS idx_sig_user ON signals(user_id, at);
CREATE TABLE IF NOT EXISTS usage_counters (
  user_id   TEXT NOT NULL,
  hour      TEXT NOT NULL,
  llm_count INTEGER NOT NULL DEFAULT 0,
  gen_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, hour)
);
CREATE TABLE IF NOT EXISTS jobs (
  job_id      TEXT PRIMARY KEY,
  user_id     TEXT NOT NULL,
  kind        TEXT NOT NULL DEFAULT 'gen',
  priority    TEXT NOT NULL DEFAULT 'normal',
  status      TEXT NOT NULL DEFAULT 'queued',
  error       TEXT,
  positive    TEXT,
  negative    TEXT,
  combo       TEXT,
  width       INTEGER,
  height      INTEGER,
  seed        INTEGER,
  workflow_id TEXT,
  image_path  TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jobs_queue ON jobs(status, priority, created_at);
CREATE TABLE IF NOT EXISTS link_tickets (
  code       TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  used       INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS drift_reports (
  user_id    TEXT PRIMARY KEY,
  summary    TEXT,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS site_events (
  id   INTEGER PRIMARY KEY AUTOINCREMENT,
  ts   TEXT NOT NULL,
  kind TEXT NOT NULL,
  iph  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_site_events ON site_events(kind, ts);
`
	_, err := db.Exec(schema)
	return err
}

// m002UserLastActive 为旧库补 users.last_active 列(活跃窗口判定用); 已含则跳过。
func m002UserLastActive(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='last_active'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE users ADD COLUMN last_active TEXT NOT NULL DEFAULT ''`)
	return err
}

// m003UserProfiles 画像快照表: 服务端空闲主动预生成所需的最近画像。
func m003UserProfiles(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_profiles(
  user_id         TEXT PRIMARY KEY,
  profile_version INTEGER NOT NULL,
  profile         TEXT,
  disliked        TEXT,
  custom          TEXT,
  screen_w        INTEGER NOT NULL DEFAULT 0,
  screen_h        INTEGER NOT NULL DEFAULT 0,
  updated_at      TEXT NOT NULL
)`)
	return err
}

// m004Pregen 建(或确保)新版 pregen 表: 以 job_id 为主键, 支持每用户多单并存
// (补池"一次出多张"); 检测到旧版主键(user_id, 每用户单行)时重建。表内容仅为待提货
// 短周期缓冲, 重建后客户端下轮自动重新补池, 无实质损失。
// 注意: 索引必须在表结构确认为新版后创建(旧表无 created_at 列)。
func m004Pregen(db *sql.DB) error {
	const ddl = `CREATE TABLE IF NOT EXISTS pregen (
  job_id          TEXT PRIMARY KEY,
  user_id         TEXT NOT NULL,
  profile_version INTEGER NOT NULL,
  ready           INTEGER NOT NULL DEFAULT 0,
  positive        TEXT,
  negative        TEXT,
  combo           TEXT,
  seed            INTEGER,
  workflow_id     TEXT,
  width           INTEGER,
  height          INTEGER,
  image_path      TEXT,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
)`
	if _, err := db.Exec(ddl); err != nil {
		return err
	}
	var pkCol string
	if err := db.QueryRow(`SELECT name FROM pragma_table_info('pregen') WHERE pk>0 LIMIT 1`).Scan(&pkCol); err == nil && pkCol != "" && pkCol != "job_id" {
		if _, err := db.Exec(`DROP TABLE pregen`); err != nil {
			return err
		}
		if _, err := db.Exec(ddl); err != nil {
			return err
		}
	}
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_pregen_user ON pregen(user_id, ready, created_at)`)
	return err
}

// m005SiteEventIP 为 site_events 补 ip 列(访客来源 IP, 供后续分析客户区域); 已含则跳过。
func m005SiteEventIP(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('site_events') WHERE name='ip'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE site_events ADD COLUMN ip TEXT NOT NULL DEFAULT ''`)
	return err
}

// m006ProfilePacks 画像快照表补 packs 列: 风格包(一图一包)必须随快照同步,
// 否则服务端主动预生成在包党画像(权重全 0.3、推不出包)下逐维采样, 满词典乱出
// (枪械/飞机/漫画等非偏好题材)。守卫式 ALTER(与 m005 同式), 重放安全。
func m006ProfilePacks(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('user_profiles') WHERE name='packs'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE user_profiles ADD COLUMN packs TEXT NOT NULL DEFAULT ''`)
	return err
}

// m007UserClientVer users 加客户端版本两列(更新检查时上报)。逐列守卫: 任一列缺失即补, 避免半途失败后早退。
func m007UserClientVer(db *sql.DB) error {
	for _, col := range []struct{ name, ddl string }{
		{"client_ver", `ALTER TABLE users ADD COLUMN client_ver TEXT NOT NULL DEFAULT ''`},
		{"client_ver_at", `ALTER TABLE users ADD COLUMN client_ver_at TEXT NOT NULL DEFAULT ''`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name=?`, col.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(col.ddl); err != nil {
			return err
		}
	}
	return nil
}

// SetClientVersion 记录用户最近一次上报的客户端版本(更新检查 /client/latest 时调用)。
func (s *Store) SetClientVersion(userID, ver string) error {
	_, err := s.db.Exec(`UPDATE users SET client_ver=?, client_ver_at=? WHERE user_id=?`,
		ver, time.Now().Format(timeFmt), userID)
	return err
}

// m008DeviceAttrs devices 加设备属性/屏幕列(安卓配套, 方案A: screen 按设备存)。
// 顺序: 逐列加 → 旧数据回填 type=pc(现存设备全为 Windows 客户端) → 去重 → 建 (device,user_id) 唯一索引
// (索引必须在去重之后, 否则存量重复行会令 CREATE UNIQUE INDEX 失败)。
func m008DeviceAttrs(db *sql.DB) error {
	for _, col := range []struct{ name, ddl string }{
		{"device_type", `ALTER TABLE devices ADD COLUMN device_type TEXT NOT NULL DEFAULT ''`},
		{"model", `ALTER TABLE devices ADD COLUMN model TEXT NOT NULL DEFAULT ''`},
		{"os", `ALTER TABLE devices ADD COLUMN os TEXT NOT NULL DEFAULT ''`},
		{"os_version", `ALTER TABLE devices ADD COLUMN os_version TEXT NOT NULL DEFAULT ''`},
		{"app_version", `ALTER TABLE devices ADD COLUMN app_version TEXT NOT NULL DEFAULT ''`},
		{"screen_w", `ALTER TABLE devices ADD COLUMN screen_w INTEGER NOT NULL DEFAULT 0`},
		{"screen_h", `ALTER TABLE devices ADD COLUMN screen_h INTEGER NOT NULL DEFAULT 0`},
		{"last_seen", `ALTER TABLE devices ADD COLUMN last_seen TEXT NOT NULL DEFAULT ''`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('devices') WHERE name=?`, col.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(col.ddl); err != nil {
			return err
		}
	}
	if _, err := db.Exec(`UPDATE devices SET device_type='pc' WHERE device_type=''`); err != nil {
		return err
	}
	if _, err := db.Exec(`DELETE FROM devices WHERE rowid NOT IN
(SELECT MIN(rowid) FROM devices GROUP BY device, user_id)`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_devices_du ON devices(device, user_id)`)
	return err
}

// m009OssKey jobs/pregen 加 oss_key(OSS 对象键; 非空=图片在 OSS, 端点302签名直下, 空=本地文件回退)。
func m009OssKey(db *sql.DB) error {
	for _, c := range []struct{ table, name string }{
		{"jobs", "oss_key"},
		{"pregen", "oss_key"},
	} {
		var n int
		q := fmt.Sprintf(`SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name=?`, c.table)
		if err := db.QueryRow(q, c.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		ddl := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN oss_key TEXT NOT NULL DEFAULT ''`, c.table)
		if _, err := db.Exec(ddl); err != nil {
			return err
		}
	}
	return nil
}

// SetJobOssKey 记录任务成品的 OSS 对象键(出图机代理上传完成后回报)。
func (s *Store) SetJobOssKey(id, ossKey string) error {
	_, err := s.db.Exec(`UPDATE jobs SET oss_key=?, updated_at=? WHERE job_id=?`,
		ossKey, time.Now().Format(timeFmt), id)
	return err
}

// SetPregenOssKey 记录预生成成品的 OSS 对象键。
func (s *Store) SetPregenOssKey(jobID, ossKey string) error {
	_, err := s.db.Exec(`UPDATE pregen SET oss_key=?, updated_at=? WHERE job_id=?`,
		ossKey, time.Now().Format(timeFmt), jobID)
	return err
}

// ClearJobImage 清除任务成品引用(用户删除图片: OSS 对象与本地文件已删, 行保留供统计)。
func (s *Store) ClearJobImage(id string) error {
	_, err := s.db.Exec(`UPDATE jobs SET image_path='', oss_key='', updated_at=? WHERE job_id=?`,
		time.Now().Format(timeFmt), id)
	return err
}

// DeviceAttr 设备属性(register/link 携带的 device_info)。
type DeviceAttr struct {
	Device, UserID                     string
	Type, Model, OS, OSVersion, AppVer string
	Manufacturer                       string
	ScreenW, ScreenH                   int
}

// DeviceRow 配对设备列表行(双端设置页展示: 手机显示 model, PC 显示 device=机器名)。
type DeviceRow struct {
	Device       string `json:"device"`
	Type         string `json:"type"` // pc / android(旧空值按 pc 展示)
	Model        string `json:"model"`
	Manufacturer string `json:"manufacturer"`
	LastSeen     string `json:"last_seen"`
	CreatedAt    string `json:"created_at"`
}

// ListDevices 用户全部设备(最后活跃在前)。
func (s *Store) ListDevices(userID string) ([]DeviceRow, error) {
	rows, err := s.db.Query(`SELECT device, device_type, model, manufacturer, last_seen, created_at
FROM devices WHERE user_id=? ORDER BY COALESCE(NULLIF(last_seen,''), created_at) DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceRow
	for rows.Next() {
		var d DeviceRow
		if err := rows.Scan(&d.Device, &d.Type, &d.Model, &d.Manufacturer, &d.LastSeen, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AddDevice 登记设备(兼容旧调用): 按 (device,user_id) 幂等插入, 仅刷新活跃时间; 存量流量全为 PC。
func (s *Store) AddDevice(device, userID string) error {
	now := time.Now().Format(timeFmt)
	_, err := s.db.Exec(`INSERT INTO devices(device, user_id, created_at, last_seen, device_type)
VALUES(?,?,?,?, 'pc')
ON CONFLICT(device, user_id) DO UPDATE SET last_seen=excluded.last_seen`,
		device, userID, now, now)
	return err
}

// UpsertDeviceAttrs 登记/更新设备属性与屏幕(device_info 上报; 空值字段不覆盖已有值)。
func (s *Store) UpsertDeviceAttrs(d DeviceAttr) error {
	now := time.Now().Format(timeFmt)
	_, err := s.db.Exec(`INSERT INTO devices
(device, user_id, created_at, last_seen, device_type, model, manufacturer, os, os_version, app_version, screen_w, screen_h)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(device, user_id) DO UPDATE SET
  device_type=CASE WHEN excluded.device_type<>'' THEN excluded.device_type ELSE devices.device_type END,
  model=CASE WHEN excluded.model<>'' THEN excluded.model ELSE devices.model END,
  manufacturer=CASE WHEN excluded.manufacturer<>'' THEN excluded.manufacturer ELSE devices.manufacturer END,
  os=CASE WHEN excluded.os<>'' THEN excluded.os ELSE devices.os END,
  os_version=CASE WHEN excluded.os_version<>'' THEN excluded.os_version ELSE devices.os_version END,
  app_version=CASE WHEN excluded.app_version<>'' THEN excluded.app_version ELSE devices.app_version END,
  screen_w=CASE WHEN excluded.screen_w>0 THEN excluded.screen_w ELSE devices.screen_w END,
  screen_h=CASE WHEN excluded.screen_h>0 THEN excluded.screen_h ELSE devices.screen_h END,
  last_seen=excluded.last_seen`,
		d.Device, d.UserID, now, now, d.Type, d.Model, d.Manufacturer, d.OS, d.OSVersion, d.AppVer, d.ScreenW, d.ScreenH)
	return err
}

// UpdateDeviceAppVer 方案B: 随任意鉴权请求刷新设备应用版本(X-Device/X-App-Version 头)。
// 条件更新——同版本零写入; 行不存在不动(注册时才建行)。此前版本只在注册/配对/设置页上报,
// 升级客户端后看板版本不更新(负责人 2026-11-29 反馈)。
func (s *Store) UpdateDeviceAppVer(device, userID, ver string) error {
	_, err := s.db.Exec(`UPDATE devices SET app_version=? WHERE device=? AND user_id=? AND app_version<>?`,
		ver, device, userID, ver)
	return err
}

// DeleteDevice 删除配对设备行(仅本人身份下; PC 端清理重装产生的重复设备用)。返回是否删到。
func (s *Store) DeleteDevice(userID, device string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM devices WHERE user_id=? AND device=?`, userID, device)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// TouchDeviceScreen 出图请求随行 device_id: 刷新屏幕(仅正值)与活跃时间; 只更新已登记行。
func (s *Store) TouchDeviceScreen(device, userID string, w, h int) error {
	now := time.Now().Format(timeFmt)
	if w > 0 && h > 0 {
		_, err := s.db.Exec(`UPDATE devices SET screen_w=?, screen_h=?, last_seen=? WHERE device=? AND user_id=?`,
			w, h, now, device, userID)
		return err
	}
	_, err := s.db.Exec(`UPDATE devices SET last_seen=? WHERE device=? AND user_id=?`, now, device, userID)
	return err
}

// DeviceIsAndroid 设备是否安卓端(device_info 上报过 type=android); 未登记返回 false。
func (s *Store) DeviceIsAndroid(device, userID string) (bool, error) {
	var t string
	err := s.db.QueryRow(`SELECT device_type FROM devices WHERE device=? AND user_id=?`, device, userID).Scan(&t)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return t == "android", nil
}

// RecentPCScreen 最近活跃 PC 设备的屏幕尺寸(无则 0,0)。预生成池只服务 PC, 以设备维度为准。
func (s *Store) RecentPCScreen(userID string) (w, h int, err error) {
	err = s.db.QueryRow(`SELECT screen_w, screen_h FROM devices
WHERE user_id=? AND device_type='pc' AND screen_w>0 AND screen_h>0
ORDER BY COALESCE(NULLIF(last_seen,''), created_at) DESC LIMIT 1`, userID).Scan(&w, &h)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return
}

const timeFmt = time.RFC3339

// ---------- users / devices ----------

// CreateUser 创建匿名用户。
func (s *Store) CreateUser(userID, token string) error {
	_, err := s.db.Exec(`INSERT INTO users(user_id, token, created_at) VALUES(?,?,?)`,
		userID, token, time.Now().Format(timeFmt))
	return err
}

// User 用户信息。
type User struct {
	UserID    string
	Token     string
	CreatedAt string
	Disabled  bool
	VIP       bool // VIP: 不限配额(用量照常计数)
}

// UserByToken 按令牌查询用户。
func (s *Store) UserByToken(token string) (*User, error) {
	return s.queryUser(`SELECT user_id, token, created_at, disabled, vip FROM users WHERE token=?`, token)
}

// UserByID 按 ID 查询用户。
func (s *Store) UserByID(userID string) (*User, error) {
	return s.queryUser(`SELECT user_id, token, created_at, disabled, vip FROM users WHERE user_id=?`, userID)
}

func (s *Store) queryUser(q string, arg any) (*User, error) {
	row := s.db.QueryRow(q, arg)
	var u User
	var disabled, vip int
	if err := row.Scan(&u.UserID, &u.Token, &u.CreatedAt, &disabled, &vip); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	u.Disabled = disabled != 0
	u.VIP = vip != 0
	return &u, nil
}

// TouchUser 刷新用户活跃时间(每次认证请求调用)。
func (s *Store) TouchUser(userID string) error {
	_, err := s.db.Exec(`UPDATE users SET last_active=? WHERE user_id=?`,
		time.Now().Format(timeFmt), userID)
	return err
}

// ListActiveUsers 返回 last_active >= since 且未禁用的用户 ID(空闲主动预生成用)。
func (s *Store) ListActiveUsers(since time.Time) ([]string, error) {
	rows, err := s.db.Query(`SELECT user_id FROM users WHERE disabled=0 AND last_active >= ?
ORDER BY last_active DESC`, since.Format(timeFmt))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ProfileSnapshot 用户最近一次随行画像快照(服务端主动预生成用)。
type ProfileSnapshot struct {
	UserID         string
	ProfileVersion int
	Profile        string // JSON map[string]float64
	Disliked       string // JSON []string
	Custom         string // JSON []string
	Packs          string // JSON []string 风格包名(""=旧快照无此字段, nil→权重反推)
	ScreenW        int
	ScreenH        int
}

// SaveProfileSnapshot upsert 画像快照。
func (s *Store) SaveProfileSnapshot(p ProfileSnapshot) error {
	_, err := s.db.Exec(`INSERT INTO user_profiles
(user_id, profile_version, profile, disliked, custom, packs, screen_w, screen_h, updated_at)
VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(user_id) DO UPDATE SET profile_version=excluded.profile_version, profile=excluded.profile,
 disliked=excluded.disliked, custom=excluded.custom, packs=excluded.packs,
 screen_w=excluded.screen_w, screen_h=excluded.screen_h, updated_at=excluded.updated_at`,
		p.UserID, p.ProfileVersion, p.Profile, p.Disliked, p.Custom, p.Packs,
		p.ScreenW, p.ScreenH, time.Now().Format(timeFmt))
	return err
}

// LoadProfileSnapshot 读取画像快照(无则返回 nil)。
func (s *Store) LoadProfileSnapshot(userID string) (*ProfileSnapshot, error) {
	row := s.db.QueryRow(`SELECT user_id, profile_version, COALESCE(profile,''), COALESCE(disliked,''),
COALESCE(custom,''), COALESCE(packs,''), screen_w, screen_h FROM user_profiles WHERE user_id=?`, userID)
	var p ProfileSnapshot
	if err := row.Scan(&p.UserID, &p.ProfileVersion, &p.Profile, &p.Disliked, &p.Custom, &p.Packs, &p.ScreenW, &p.ScreenH); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	// 2026-11-27 维度归位: 读时迁移旧权重键(幂等; 旧客户端存上来的旧键下次读即归位)
	if p.Profile != "" {
		var w map[string]float64
		if json.Unmarshal([]byte(p.Profile), &w) == nil {
			taxonomy.MigrateWeights(w)
			if b, err := json.Marshal(w); err == nil {
				p.Profile = string(b)
			}
		}
	}
	return &p, nil
}

// AddDevice 记录设备。
// (旧 AddDevice 已由下方带 upsert 的实现替代, 迁移 v8 建 (device,user_id) 唯一索引后幂等)

// ---------- prompt records ----------

// PromptRecord 一轮出图记录。
type PromptRecord struct {
	At         time.Time
	Positive   string
	Negative   string
	Combo      string
	Seed       int64
	Width      int
	Height     int
	WorkflowID string
	Source     string
	DurationMs int64
	Success    bool
	ProfileVer int
}

// InsertPrompt 存一条记录。
func (s *Store) InsertPrompt(userID string, r PromptRecord) error {
	_, err := s.db.Exec(`INSERT INTO prompt_records
(user_id, at, positive, negative, combo, seed, width, height, workflow_id, source, duration_ms, success, profile_version)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		userID, r.At.Format(timeFmt), r.Positive, r.Negative, r.Combo, r.Seed,
		r.Width, r.Height, r.WorkflowID, r.Source, r.DurationMs, b2i(r.Success), r.ProfileVer)
	return err
}

// RecentPrompts 最近 n 条记录(供 LLM 参考)。
func (s *Store) RecentPrompts(userID string, n int) ([]PromptRecord, error) {
	rows, err := s.db.Query(`SELECT at, positive, negative, combo, seed, width, height, workflow_id, source, duration_ms, success, profile_version
FROM prompt_records WHERE user_id=? ORDER BY id DESC LIMIT ?`, userID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PromptRecord
	for rows.Next() {
		var r PromptRecord
		var at string
		var success int
		if err := rows.Scan(&at, &r.Positive, &r.Negative, &r.Combo, &r.Seed, &r.Width, &r.Height,
			&r.WorkflowID, &r.Source, &r.DurationMs, &success, &r.ProfileVer); err != nil {
			return nil, err
		}
		r.At, _ = time.Parse(timeFmt, at)
		r.Success = success != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------- signals ----------

// Signal 漂移事件。
type Signal struct {
	ID     string
	At     time.Time
	Type   string
	Detail string
	Extra  string
}

// InsertSignals 批量存事件(按 ID 去重)。
func (s *Store) InsertSignals(userID string, evs []Signal) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range evs {
		_, err := tx.Exec(`INSERT OR IGNORE INTO signals(id, user_id, at, type, detail, extra) VALUES(?,?,?,?,?,?)`,
			e.ID, userID, e.At.Format(timeFmt), e.Type, e.Detail, e.Extra)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecentSignals 一段时间内的最近事件。
func (s *Store) RecentSignals(userID string, since time.Time, n int) ([]Signal, error) {
	rows, err := s.db.Query(`SELECT id, at, type, detail FROM signals
WHERE user_id=? AND at>=? ORDER BY at DESC LIMIT ?`, userID, since.Format(timeFmt), n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Signal
	for rows.Next() {
		var e Signal
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Type, &e.Detail); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(timeFmt, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountSignals 统计某类事件(用于漂移摘要)。
func (s *Store) CountSignals(userID, typ string, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM signals WHERE user_id=? AND type=? AND at>=?`,
		userID, typ, since.Format(timeFmt)).Scan(&n)
	return n, err
}

// ---------- usage ----------

// BumpUsage 计数(hour 桶; kind: llm | gen)。
func (s *Store) BumpUsage(userID, kind string) error {
	hour := time.Now().Format("2006-01-02T15")
	col := "llm_count"
	if kind == "gen" {
		col = "gen_count"
	}
	_, err := s.db.Exec(fmt.Sprintf(`INSERT INTO usage_counters(user_id, hour, %s) VALUES(?,?,1)
ON CONFLICT(user_id, hour) DO UPDATE SET %s = %s + 1`, col, col, col), userID, hour)
	return err
}

// UsageToday 今日用量。
func (s *Store) UsageToday(userID string) (llm, gen int, err error) {
	day := time.Now().Format("2006-01-02")
	err = s.db.QueryRow(`SELECT COALESCE(SUM(llm_count),0), COALESCE(SUM(gen_count),0) FROM usage_counters
WHERE user_id=? AND hour LIKE ?`, userID, day+"%").Scan(&llm, &gen)
	return
}

// UsageHour 本小时用量。
func (s *Store) UsageHour(userID string) (llm, gen int, err error) {
	hour := time.Now().Format("2006-01-02T15")
	err = s.db.QueryRow(`SELECT COALESCE(llm_count,0), COALESCE(gen_count,0) FROM usage_counters
WHERE user_id=? AND hour=?`, userID, hour).Scan(&llm, &gen)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return
}

// ---------- jobs ----------

// Job 出图任务。
type Job struct {
	JobID      string
	UserID     string
	Kind       string // gen | pregen
	Priority   string // normal | idle
	Status     string // queued | running | done | failed
	Error      string
	Positive   string
	Negative   string
	Combo      string
	Width      int
	Height     int
	Seed       int64
	WorkflowID string
	ImagePath  string
	OssKey     string // OSS 对象键(非空=图片在 OSS, 下发302签名URL)
	AgentID    string // 认领者(出图机机器名; 空=旧任务或旧版代理所领)
}

// CreateJob 建任务。
func (s *Store) CreateJob(j Job) error {
	now := time.Now().Format(timeFmt)
	_, err := s.db.Exec(`INSERT INTO jobs(job_id, user_id, kind, priority, status, positive, negative, combo, width, height, seed, workflow_id, created_at, updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.JobID, j.UserID, j.Kind, j.Priority, "queued", j.Positive, j.Negative, j.Combo,
		j.Width, j.Height, j.Seed, j.WorkflowID, now, now)
	return err
}

// Job 查询任务。
func (s *Store) Job(id string) (*Job, error) {
	row := s.db.QueryRow(`SELECT job_id, user_id, kind, priority, status, COALESCE(error,''),
positive, negative, COALESCE(combo,''), width, height, seed, workflow_id, COALESCE(image_path,''), COALESCE(oss_key,''), COALESCE(agent_id,'')
FROM jobs WHERE job_id=?`, id)
	var j Job
	if err := row.Scan(&j.JobID, &j.UserID, &j.Kind, &j.Priority, &j.Status, &j.Error,
		&j.Positive, &j.Negative, &j.Combo, &j.Width, &j.Height, &j.Seed, &j.WorkflowID, &j.ImagePath, &j.OssKey, &j.AgentID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &j, nil
}

// NextQueuedJob 取下一个可执行任务: 优先 normal; idleOK 时才取 idle。
func (s *Store) NextQueuedJob(idleOK bool) (*Job, error) {
	ttlCut := time.Now().Add(-s.waitDur()).Format(timeFmt)
	retryCut := time.Now().Add(-s.retryDur()).Format(timeFmt)
	// 可认领窗口(负责人 2026-11-17): queued 未超时, 或 failed 未超时且过重领冷却——
	// 失败任务一直等领取, 直到整体等待超时才取消; FIFO 按 created_at。
	cond := `((status='queued' AND created_at>=?) OR (status='failed' AND created_at>=? AND updated_at<=?))`
	row := s.db.QueryRow(`SELECT job_id, user_id, kind, priority, status, positive, negative, COALESCE(combo,''), width, height, seed, workflow_id
FROM jobs WHERE `+cond+` AND priority='normal' ORDER BY created_at LIMIT 1`, ttlCut, ttlCut, retryCut)
	j, err := scanQueued(row)
	if err == nil && j != nil {
		return j, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	if !idleOK {
		return nil, nil
	}
	row = s.db.QueryRow(`SELECT job_id, user_id, kind, priority, status, positive, negative, COALESCE(combo,''), width, height, seed, workflow_id
FROM jobs WHERE `+cond+` AND priority='idle' ORDER BY created_at LIMIT 1`, ttlCut, ttlCut, retryCut)
	j, err = scanQueued(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return j, err
}

func scanQueued(row *sql.Row) (*Job, error) {
	var j Job
	if err := row.Scan(&j.JobID, &j.UserID, &j.Kind, &j.Priority, &j.Status,
		&j.Positive, &j.Negative, &j.Combo, &j.Width, &j.Height, &j.Seed, &j.WorkflowID); err != nil {
		return nil, err
	}
	return &j, nil
}

// SetJobStatus 更新任务状态。
func (s *Store) SetJobStatus(id, status, errMsg, imagePath string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status=?, error=?, image_path=?, updated_at=? WHERE job_id=?`,
		status, errMsg, imagePath, time.Now().Format(timeFmt), id)
	return err
}

// PurgeJobs 清理 N 天前的终态任务。
func (s *Store) PurgeJobs(before time.Time) error {
	_, err := s.db.Exec(`DELETE FROM jobs WHERE status IN ('done','failed') AND updated_at < ?`,
		before.Format(timeFmt))
	return err
}

// PurgeJobsByKind 删除指定类型的全部任务(含 queued/running)。
// 用于机制退役后的存量清理(如探针池遗留的 probe 任务, 避免残留任务被 worker 消费)。
func (s *Store) PurgeJobsByKind(kind string) error {
	_, err := s.db.Exec(`DELETE FROM jobs WHERE kind = ?`, kind)
	return err
}

// ---------- pregen ----------

// maxPregenPerUser 每用户保留的预生成条数上限(防御异常积累; 正常节奏由客户端补池与提货删除控制)。
const maxPregenPerUser = 6

// Pregen 预生成状态(一次预生成=一行, 以 job_id 唯一)。
type Pregen struct {
	UserID         string
	ProfileVersion int
	JobID          string
	Ready          bool
	Positive       string
	Negative       string
	Combo          string
	Seed           int64
	WorkflowID     string
	Width          int
	Height         int
	ImagePath      string
	OssKey         string // OSS 对象键(非空=图片在 OSS)
}

const pregenCols = `job_id, user_id, profile_version, ready, positive, negative, COALESCE(combo,''), seed, workflow_id, width, height, COALESCE(image_path,''), COALESCE(oss_key,'')`

func scanPregen(row *sql.Row) (*Pregen, error) {
	var p Pregen
	var ready int
	if err := row.Scan(&p.JobID, &p.UserID, &p.ProfileVersion, &ready, &p.Positive, &p.Negative,
		&p.Combo, &p.Seed, &p.WorkflowID, &p.Width, &p.Height, &p.ImagePath, &p.OssKey); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	p.Ready = ready != 0
	return &p, nil
}

// InsertPregen 写入一条预生成请求(每单一行, 不覆盖已有单)。
func (s *Store) InsertPregen(p Pregen) error {
	now := time.Now().Format(timeFmt)
	_, err := s.db.Exec(`INSERT INTO pregen(job_id, user_id, profile_version, ready, positive, negative, combo, seed, workflow_id, width, height, image_path, created_at, updated_at)
VALUES(?,?,?,0,?,?,?,?,?,?,?, '', ?, ?)`,
		p.JobID, p.UserID, p.ProfileVersion, p.Positive, p.Negative, p.Combo, p.Seed, p.WorkflowID,
		p.Width, p.Height, now, now)
	if err != nil {
		return err
	}
	// 每用户上限: 超出时清理最旧(异常积累不影响正常滚动)
	_, _ = s.db.Exec(`DELETE FROM pregen WHERE user_id=? AND job_id NOT IN (
		SELECT job_id FROM pregen WHERE user_id=? ORDER BY created_at DESC, rowid DESC LIMIT ?)`,
		p.UserID, p.UserID, maxPregenPerUser)
	return nil
}

// PeekPregenReady 取该用户最早就绪的一条(profileVersion>0 时按画像版本过滤), 不删除。
func (s *Store) PeekPregenReady(userID string, profileVersion int) (*Pregen, error) {
	q := `SELECT ` + pregenCols + ` FROM pregen WHERE user_id=? AND ready=1`
	args := []any{userID}
	if profileVersion > 0 {
		q += ` AND profile_version=?`
		args = append(args, profileVersion)
	}
	q += ` ORDER BY created_at ASC, rowid ASC LIMIT 1`
	return scanPregen(s.db.QueryRow(q, args...))
}

// PeekPregenByJob 查指定单状态(校验归属, 不删除)。
func (s *Store) PeekPregenByJob(userID, jobID string) (*Pregen, error) {
	return scanPregen(s.db.QueryRow(`SELECT `+pregenCols+` FROM pregen WHERE user_id=? AND job_id=?`, userID, jobID))
}

// PopPregenReady 原子取走该用户"当前画像版本(ready 行中最大版本)最早就绪"的一条, 老客户端无 job_id 路径。
// 老客户端提货不带版本参数, 取最大版本可避免弹到改偏好前残留的旧版本成品。
func (s *Store) PopPregenReady(userID string) (*Pregen, error) {
	return s.popPregen(userID, "")
}

// PopPregenByJob 原子取走指定单(校验归属), 新版客户端按 job_id 提货。
func (s *Store) PopPregenByJob(userID, jobID string) (*Pregen, error) {
	return s.popPregen(userID, jobID)
}

func (s *Store) popPregen(userID, jobID string) (*Pregen, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := `SELECT ` + pregenCols + ` FROM pregen WHERE user_id=? AND ready=1`
	args := []any{userID}
	if jobID != "" {
		q += ` AND job_id=?`
		args = append(args, jobID)
	} else {
		q += ` AND profile_version=(SELECT COALESCE(MAX(profile_version),0) FROM pregen p2 WHERE p2.user_id=? AND p2.ready=1)`
		args = append(args, userID)
	}
	q += ` ORDER BY created_at ASC, rowid ASC LIMIT 1`
	p, err := scanPregen(tx.QueryRow(q, args...))
	if err != nil || p == nil {
		return p, err
	}
	if _, err := tx.Exec(`DELETE FROM pregen WHERE job_id=?`, p.JobID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return p, nil
}

// SetPregenReady 预生成完成(按 job_id 定位)。
func (s *Store) SetPregenReady(jobID, imagePath string) error {
	_, err := s.db.Exec(`UPDATE pregen SET ready=1, image_path=?, updated_at=? WHERE job_id=?`,
		imagePath, time.Now().Format(timeFmt), jobID)
	return err
}

// CountPregens 该用户当前预生成条数(测试/诊断)。
func (s *Store) CountPregens(userID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM pregen WHERE user_id=?`, userID).Scan(&n)
	return n, err
}

// CountPregenReady 该用户指定画像版本已就绪待提的预生成数。
func (s *Store) CountPregenReady(userID string, profileVersion int) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM pregen WHERE user_id=? AND ready=1 AND profile_version=?`,
		userID, profileVersion).Scan(&n)
	return n, err
}

// CountPregenPending 该用户在途(未就绪)预生成单数。
func (s *Store) CountPregenPending(userID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM pregen WHERE user_id=? AND ready=0`, userID).Scan(&n)
	return n, err
}

// CountReadyPregens 该用户已就绪的预生成条数(测试/诊断)。
func (s *Store) CountReadyPregens(userID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM pregen WHERE user_id=? AND ready=1`, userID).Scan(&n)
	return n, err
}

// ---------- link tickets ----------

// CreateTicket 生成一次性配对票据。
func (s *Store) CreateTicket(code, userID string, expires time.Time) error {
	_, err := s.db.Exec(`INSERT INTO link_tickets(code, user_id, created_at, expires_at, used) VALUES(?,?,?,?,0)`,
		code, userID, time.Now().Format(timeFmt), expires.Format(timeFmt))
	return err
}

// RedeemTicket 兑换配对码, 返回目标 user_id; ok=false 表示无效/过期/已用。
func (s *Store) RedeemTicket(code string, now time.Time) (string, bool, error) {
	row := s.db.QueryRow(`SELECT user_id, expires_at, used FROM link_tickets WHERE code=?`, code)
	var userID, exp string
	var used int
	if err := row.Scan(&userID, &exp, &used); err != nil {
		if err == sql.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	expT, err := time.Parse(timeFmt, exp)
	if err != nil || used != 0 || now.After(expT) {
		return "", false, nil
	}
	if _, err := s.db.Exec(`UPDATE link_tickets SET used=1 WHERE code=?`, code); err != nil {
		return "", false, err
	}
	return userID, true, nil
}

// ---------- drift ----------

// UpsertDrift 保存漂移摘要。
func (s *Store) UpsertDrift(userID, summary string) error {
	_, err := s.db.Exec(`INSERT INTO drift_reports(user_id, summary, updated_at) VALUES(?,?,?)
ON CONFLICT(user_id) DO UPDATE SET summary=excluded.summary, updated_at=excluded.updated_at`,
		userID, summary, time.Now().Format(timeFmt))
	return err
}

// GetDrift 读取漂移摘要。
func (s *Store) GetDrift(userID string) (string, error) {
	var summary string
	err := s.db.QueryRow(`SELECT summary FROM drift_reports WHERE user_id=?`, userID).Scan(&summary)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return summary, err
}

// AllUsers 管理看板用。
func (s *Store) AllUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT user_id, token, created_at, disabled, vip FROM users ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var disabled, vip int
		if err := rows.Scan(&u.UserID, &u.Token, &u.CreatedAt, &disabled, &vip); err != nil {
			return nil, err
		}
		u.Disabled = disabled != 0
		u.VIP = vip != 0
		out = append(out, u)
	}
	return out, rows.Err()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- P1 OSS 直传(出图机代理) ----------

// m0010JobRender jobs 加渲染引用(prompt_id+Comfy 文件名), 供代理取图与超时兜底。
func m0010JobRender(db *sql.DB) error {
	for _, c := range []struct{ name, ddl string }{
		{"prompt_id", `ALTER TABLE jobs ADD COLUMN prompt_id TEXT NOT NULL DEFAULT ''`},
		{"image_name", `ALTER TABLE jobs ADD COLUMN image_name TEXT NOT NULL DEFAULT ''`},
		{"image_sub", `ALTER TABLE jobs ADD COLUMN image_sub TEXT NOT NULL DEFAULT ''`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('jobs') WHERE name=?`, c.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(c.ddl); err != nil {
			return err
		}
	}
	return nil
}

// ClaimNextJob 认领下一个待渲染任务(S3: 出图机代理渲染), 记认领者 agentID(机器名)。
// normal 优先, 空了才给 idle(空闲预生成); 条件更新置 running 防重复认领——多出图机并发安全。
// 可认领=queued 或过冷却的 failed(见 NextQueuedJob 窗口), 故更新守卫含 failed。
func (s *Store) ClaimNextJob(agentID string) (*Job, error) {
	if agentID == "" {
		agentID = "unknown"
	}
	for i := 0; i < 3; i++ {
		for _, idleOK := range []bool{false, true} {
			job, err := s.NextQueuedJob(idleOK)
			if err != nil {
				return nil, err
			}
			if job == nil {
				continue
			}
			res, err := s.db.Exec(`UPDATE jobs SET status='running', agent_id=?, updated_at=? WHERE job_id=? AND status IN ('queued','failed')`,
				agentID, time.Now().Format(timeFmt), job.JobID)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				job.AgentID = agentID
				return job, nil
			}
		}
	}
	return nil, nil
}

// CancelTimedOutJobs 等待超时取消: queued/failed 超过 wait 未完成 → 标失败(终态原因=超时,
// 客户端可见; 且 created_at 已过窗, 不会再被认领)。queue 周期调用。
// error<>msg 守卫防重入: 已按本原因取消的 failed 行不再命中(否则每 tick 重复取消刷日志)。
func (s *Store) CancelTimedOutJobs() (int64, error) {
	h := int(s.waitDur().Hours())
	msg := fmt.Sprintf("等待超过%d小时未完成, 已取消", h)
	cut := time.Now().Add(-s.waitDur()).Format(timeFmt)
	res, err := s.db.Exec(`UPDATE jobs SET status='failed', error=?, updated_at=?
WHERE status IN ('queued','failed') AND created_at < ? AND (error IS NULL OR error <> ?)`,
		msg, time.Now().Format(timeFmt), cut, msg)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// StaleJob 卡死回收清单项(job + 认领机器名), 供日志定位是哪台出图机掉了。
type StaleJob struct {
	JobID   string
	AgentID string
}

// FailStaleRunning 代理卡死回收: 认领后超时未回报 → 明确失败(出图机离线或渲染超时),
// 客户端凭失败状态走断点续传/重试, 不会无限等待。返回被回收清单(含认领者)。
func (s *Store) FailStaleRunning(cutoff time.Time) ([]StaleJob, error) {
	cut := cutoff.Format(timeFmt)
	rows, err := s.db.Query(`SELECT job_id, COALESCE(agent_id,'') FROM jobs WHERE status='running' AND updated_at < ?`, cut)
	if err != nil {
		return nil, err
	}
	var stale []StaleJob
	for rows.Next() {
		var j StaleJob
		if err := rows.Scan(&j.JobID, &j.AgentID); err != nil {
			rows.Close()
			return nil, err
		}
		stale = append(stale, j)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(stale) == 0 {
		return nil, nil
	}
	// 带 status='running' 守卫: 查询与更新之间被回报 done 的不会被误改
	if _, err := s.db.Exec(`UPDATE jobs SET status='failed', error='出图机离线或渲染超时', updated_at=?
WHERE status='running' AND updated_at < ?`, time.Now().Format(timeFmt), cut); err != nil {
		return nil, err
	}
	return stale, nil
}

// ClearOssPending 启动迁移: S3 切换时清掉旧协议残留的 oss_pending(图在出图机 ComfyUI,
// 新协议无法续传), 明确标失败让客户端重试。
func (s *Store) ClearOssPending() (int64, error) {
	res, err := s.db.Exec(`UPDATE jobs SET status='failed', error='协议升级中断, 请重新出图'
WHERE status='oss_pending'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// m011Archive 归档表(用户图片历史): jobs 7 天即 Purge, 历史须独立存活;
// 回填存量 done 任务(pregen 仅回填已提货的=行已从 pregen 弹出), fav 列为 S2④ 收藏预留。
func m011Archive(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS archive (
  job_id     TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL,
  kind       TEXT NOT NULL DEFAULT 'gen',
  created_at TEXT NOT NULL,
  width      INTEGER NOT NULL DEFAULT 0,
  height     INTEGER NOT NULL DEFAULT 0,
  seed       INTEGER NOT NULL DEFAULT 0,
  positive   TEXT NOT NULL DEFAULT '',
  workflow_id TEXT NOT NULL DEFAULT '',
  oss_key    TEXT NOT NULL DEFAULT '',
  image_path TEXT NOT NULL DEFAULT '',
  fav        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_archive_user ON archive(user_id, created_at);
INSERT OR IGNORE INTO archive
(job_id, user_id, kind, created_at, width, height, seed, positive, workflow_id, oss_key, image_path)
SELECT job_id, user_id, kind, created_at, width, height, seed,
       COALESCE(positive,''), COALESCE(workflow_id,''), COALESCE(oss_key,''), COALESCE(image_path,'')
FROM jobs
WHERE status='done'
  AND (COALESCE(image_path,'')<>'' OR COALESCE(oss_key,'')<>'')
  AND (kind<>'pregen' OR NOT EXISTS (SELECT 1 FROM pregen p WHERE p.job_id=jobs.job_id))`)
	return err
}

// m012ArchiveRecipe 归档补全配方(负向词+风格组合): 收藏"同款复现"与偏好学习用;
// 从仍存活的 jobs 行回填存量(已被 7 天 Purge 的行拿不回, 属预期)。
func m012ArchiveRecipe(db *sql.DB) error {
	for _, c := range []struct{ name, ddl string }{
		{"negative", `ALTER TABLE archive ADD COLUMN negative TEXT NOT NULL DEFAULT ''`},
		{"combo", `ALTER TABLE archive ADD COLUMN combo TEXT NOT NULL DEFAULT ''`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('archive') WHERE name=?`, c.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(c.ddl); err != nil {
			return err
		}
	}
	_, err := db.Exec(`UPDATE archive SET
negative=(SELECT COALESCE(negative,'') FROM jobs j WHERE j.job_id=archive.job_id),
    combo=(SELECT COALESCE(combo,'') FROM jobs j WHERE j.job_id=archive.job_id)
WHERE (negative='' OR combo='') AND EXISTS(SELECT 1 FROM jobs j WHERE j.job_id=archive.job_id)`)
	return err
}

// m014DeviceManufacturer devices 加厂商列(需求: 配对列表显示厂商+型号, 双端共用)。
// 幂等(同 m008 风格): 列已存在跳过——迁移重放测试会清版本号全量重跑。
func m014DeviceManufacturer(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('devices') WHERE name='manufacturer'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE devices ADD COLUMN manufacturer TEXT NOT NULL DEFAULT ''`)
	return err
}

// m015AgentState 出图机心跳持久化(P3 面板/调度分离): 心跳本在服务进程内存(agentSeen),
// 面板进程拆出后看板 KPI 无从读取——落单行表, 面板回读; 服务进程重启后也仍可见最近心跳。
func m015AgentState(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS agent_state (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  last_seen  INTEGER NOT NULL,
  version    TEXT NOT NULL DEFAULT ''
)`)
	return err
}

// TouchAgent 心跳落库(按 agent_id 多行 upsert; version 空=仅刷时间, 保留原版本号;
// 空 agent_id 归一为 unknown——出图机 v1.2.0+ 必报机器名, 空只可能是异常调用)。
func (s *Store) TouchAgent(agentID string, lastSeen int64, version string) error {
	if agentID == "" {
		agentID = "unknown"
	}
	_, err := s.db.Exec(`INSERT INTO agent_state(agent_id, last_seen, version) VALUES(?, ?, ?)
ON CONFLICT(agent_id) DO UPDATE SET last_seen=excluded.last_seen,
  version=CASE WHEN excluded.version<>'' THEN excluded.version ELSE agent_state.version END`,
		agentID, lastSeen, version)
	return err
}

// AgentRow 一台出图机的心跳。
type AgentRow struct {
	ID       string
	LastSeen int64
	Version  string
}

// AgentStates 读全部出图机心跳(按 id 排序; 面板进程看板用)。
func (s *Store) AgentStates() ([]AgentRow, error) {
	rows, err := s.db.Query(`SELECT agent_id, last_seen, version FROM agent_state ORDER BY agent_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentRow
	for rows.Next() {
		var a AgentRow
		if err := rows.Scan(&a.ID, &a.LastSeen, &a.Version); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// m016SchedState 调度心跳(P3 拆分后面板跨进程看队列状态): cloud 进程 queue 每 tick 落库,
// 面板回读判"正常/停滞"——服务进程没跑时心跳停走, 看板立刻可见。
func m016SchedState(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS sched_state (
  id        INTEGER PRIMARY KEY CHECK (id = 1),
  last_tick INTEGER NOT NULL
)`)
	return err
}

// TouchSched 调度心跳落库(幂等单行)。
func (s *Store) TouchSched(t int64) error {
	_, err := s.db.Exec(`INSERT INTO sched_state(id, last_tick) VALUES(1, ?)
ON CONFLICT(id) DO UPDATE SET last_tick=excluded.last_tick`, t)
	return err
}

// SchedTick 读调度心跳; ok=false 表示从未跳动。
func (s *Store) SchedTick() (int64, bool) {
	var t int64
	err := s.db.QueryRow(`SELECT last_tick FROM sched_state WHERE id=1`).Scan(&t)
	return t, err == nil
}

// m017AgentMulti 出图机多机心跳: agent_state 由单行(CHECK id=1)改按 agent_id 多行;
// 旧单行心跳直接丢弃(2026-12-20 负责人拍板不兼容旧版出图机——现网出图机 v1.2.0+ 必报机器名,
// 升级窗口内最多 60s 后新行即出现)。
func m017AgentMulti(db *sql.DB) error {
	var hasID int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('agent_state') WHERE name='agent_id'`).Scan(&hasID); err != nil {
		return err
	}
	if hasID > 0 {
		return nil // 已是多行结构(幂等重放)
	}
	if _, err := db.Exec(`DROP TABLE agent_state`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE TABLE agent_state (
  agent_id  TEXT PRIMARY KEY,
  last_seen INTEGER NOT NULL,
  version   TEXT NOT NULL DEFAULT ''
)`)
	return err
}

// m018JobAgent jobs 加认领者 agent_id: 渲染回报归属校验 + 卡死回收日志定位机器。
func m018JobAgent(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('jobs') WHERE name='agent_id'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE jobs ADD COLUMN agent_id TEXT NOT NULL DEFAULT ''`)
	return err
}

// m019ArchivePicked 大神审美推荐标记(管理面板勾选 → 官网栏目展示):
// archive 加 picked/picked_at, 推荐序按 picked_at 倒序。
func m019ArchivePicked(db *sql.DB) error {
	for _, c := range []struct{ name, ddl string }{
		{"picked", `ALTER TABLE archive ADD COLUMN picked INTEGER NOT NULL DEFAULT 0`},
		{"picked_at", `ALTER TABLE archive ADD COLUMN picked_at TEXT NOT NULL DEFAULT ''`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('archive') WHERE name=?`, c.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(c.ddl); err != nil {
			return err
		}
	}
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_archive_picked ON archive(picked, picked_at)`)
	return err
}

// m020UserVIP 用户 VIP 属性(负责人 2026-12-28): VIP 不限配额, 面板详情开关。
func m020UserVIP(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='vip'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE users ADD COLUMN vip INTEGER NOT NULL DEFAULT 0`)
	return err
}

// SetUserVIP 开关用户 VIP(面板详情抽屉)。
func (s *Store) SetUserVIP(userID string, on bool) (bool, error) {
	res, err := s.db.Exec(`UPDATE users SET vip=? WHERE user_id=?`, b2i(on), userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// JobCounts 队列即时计数(待领/渲染中), 面板系统页用。
func (s *Store) JobCounts() (queued, running int64, err error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM jobs WHERE status IN ('queued','running') GROUP BY status`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int64
		if err := rows.Scan(&st, &n); err != nil {
			return 0, 0, err
		}
		switch st {
		case "queued":
			queued = n
		case "running":
			running = n
		}
	}
	return queued, running, rows.Err()
}

// m013FailedPregen 清理失败任务的预生成行: CountPregenPending 把 ready=0 都算在途,
// 失败行永不就绪会虚增 pending 压制主动预生成; 任务行已 Purge 的孤儿行一并清。
func m013FailedPregen(db *sql.DB) error {
	_, err := db.Exec(`DELETE FROM pregen WHERE ready=0 AND (
  NOT EXISTS (SELECT 1 FROM jobs j WHERE j.job_id=pregen.job_id)
  OR EXISTS (SELECT 1 FROM jobs j WHERE j.job_id=pregen.job_id AND j.status='failed'))`)
	return err
}

// DropPregen 预生成任务失败时删除对应行(失败即清, 不占用在途计数)。
func (s *Store) DropPregen(jobID string) error {
	_, err := s.db.Exec(`DELETE FROM pregen WHERE job_id=?`, jobID)
	return err
}

// DropPregensForFailed 批量清理失败任务残留的预生成行(卡死回收后调用)。
func (s *Store) DropPregensForFailed() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM pregen WHERE ready=0 AND job_id IN (
  SELECT job_id FROM jobs WHERE status='failed')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// OssKeyFor 按用户+出图分辨率生成对象键(u/{user_id}/{W}x{H}/{jobID}.jpg):
// 同用户多设备按规格分目录, 取回按设备规格归组; 宽高未知(0)落 legacy/。
// 存量平铺键 u/{user_id}/{jobID}.jpg 不强制迁移——读取全走库里的 oss_key,
// 新旧布局共存, 重键由 migrate-oss 按需另行触发。
func OssKeyFor(userID, jobID string, w, h int) string {
	if w > 0 && h > 0 {
		return fmt.Sprintf("u/%s/%dx%d/%s.jpg", userID, w, h, jobID)
	}
	return "u/" + userID + "/legacy/" + jobID + ".jpg"
}
