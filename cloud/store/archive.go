package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// ArchiveRow 归档记录(用户图片历史): jobs 7 天即 Purge, 归档独立存活直到用户删除。
// 配方字段(positive/negative/combo/seed/workflow)随落档保存, 支撑展示与"同款复现"。
type ArchiveRow struct {
	JobID      string
	UserID     string
	Kind       string // gen | pregen
	CreatedAt  string
	Width      int
	Height     int
	Seed       int64
	Positive   string
	Negative   string
	Combo      string
	WorkflowID string
	OssKey     string
	ImagePath  string
	Fav        int
}

const archiveCols = `job_id, user_id, kind, created_at, width, height, seed,
positive, negative, combo, workflow_id, oss_key, image_path, fav`

func scanArchive(row *sql.Row) (*ArchiveRow, error) {
	var a ArchiveRow
	if err := row.Scan(&a.JobID, &a.UserID, &a.Kind, &a.CreatedAt, &a.Width, &a.Height,
		&a.Seed, &a.Positive, &a.Negative, &a.Combo, &a.WorkflowID, &a.OssKey, &a.ImagePath, &a.Fav); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

// ArchiveJob gen 完成落归档(幂等; pregen 不在此落——提货时才归档, 未提货的不算用户历史)。
func (s *Store) ArchiveJob(jobID string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO archive
(job_id, user_id, kind, created_at, width, height, seed, positive, negative, combo, workflow_id, oss_key, image_path)
SELECT job_id, user_id, kind, created_at, width, height, seed,
       COALESCE(positive,''), COALESCE(negative,''), COALESCE(combo,''),
       COALESCE(workflow_id,''), COALESCE(oss_key,''), COALESCE(image_path,'')
FROM jobs WHERE job_id=? AND status='done' AND kind='gen'
  AND (COALESCE(image_path,'')<>'' OR COALESCE(oss_key,'')<>'')`, jobID)
	return err
}

// ArchivePregen pregen 提货落归档(行已弹出, 用弹出值; created_at=交付时刻)。
func (s *Store) ArchivePregen(p Pregen) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO archive
(job_id, user_id, kind, created_at, width, height, seed, positive, negative, combo, workflow_id, oss_key, image_path)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.JobID, p.UserID, "pregen", time.Now().Format(timeFmt),
		p.Width, p.Height, p.Seed, p.Positive, p.Negative, p.Combo, p.WorkflowID, p.OssKey, p.ImagePath)
	return err
}

// Archive 查单条归档(删除联动/历史取图), 不存在返回 (nil, nil)。
func (s *Store) Archive(jobID string) (*ArchiveRow, error) {
	return scanArchive(s.db.QueryRow(`SELECT `+archiveCols+` FROM archive WHERE job_id=?`, jobID))
}

// ListArchive 用户历史: 纯时间倒序(新→旧; 负责人 2026-11-11 撤掉收藏置顶——
// 有 ?fav=1 只看收藏筛选即可, 收藏置顶会把最新图挤到列表深处); onlyFav 时仅收藏;
// w/h 均 >0 时按出图规格过滤(按设备取回: 客户端上报自己屏幕, 只看本规格);
// offset>0 跳过前 N 条(全部召回翻页用)。
func (s *Store) ListArchive(userID string, onlyFav bool, w, h, offset, limit int) ([]ArchiveRow, error) {
	q := `SELECT ` + archiveCols + ` FROM archive WHERE user_id=?`
	args := []any{userID}
	if onlyFav {
		q += ` AND fav=1`
	}
	if w > 0 && h > 0 {
		q += ` AND width=? AND height=?`
		args = append(args, w, h)
	}
	q += ` ORDER BY created_at DESC, rowid DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArchiveRow{}
	for rows.Next() {
		var a ArchiveRow
		if err := rows.Scan(&a.JobID, &a.UserID, &a.Kind, &a.CreatedAt, &a.Width, &a.Height,
			&a.Seed, &a.Positive, &a.Negative, &a.Combo, &a.WorkflowID, &a.OssKey, &a.ImagePath, &a.Fav); err != nil {
			return nil, fmt.Errorf("scan archive: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetArchiveFav 收藏/取消收藏。
func (s *Store) SetArchiveFav(jobID string, fav bool) error {
	v := 0
	if fav {
		v = 1
	}
	_, err := s.db.Exec(`UPDATE archive SET fav=? WHERE job_id=?`, v, jobID)
	return err
}

// ---------- 大神审美推荐(picked, m019) ----------

// PickRow 推荐视角的归档行(官网栏目与面板浏览共用)。
type PickRow struct {
	JobID      string
	Width      int
	Height     int
	Positive   string
	Combo      string
	WorkflowID string
	CreatedAt  string
	OssKey     string
	PickedAt   string
	Picked     bool
}

const pickCols = `job_id, width, height, positive, combo, COALESCE(workflow_id,''), created_at, oss_key, picked_at, picked`

func scanPick(rows interface{ Scan(...any) error }) (*PickRow, error) {
	var p PickRow
	var picked int
	if err := rows.Scan(&p.JobID, &p.Width, &p.Height, &p.Positive, &p.Combo, &p.WorkflowID,
		&p.CreatedAt, &p.OssKey, &p.PickedAt, &picked); err != nil {
		return nil, err
	}
	p.Picked = picked == 1
	return &p, nil
}

// TogglePick 勾选/取消推荐(面板大神审美页); 归档行不存在返回 false。
// picked_at 存 Unix 毫秒字符串(13 位定长, 字典序=时间序)——秒级时间戳在同一秒内
// 勾选多张时无法区分先后, 推荐序会乱。
func (s *Store) TogglePick(jobID string, on bool) (bool, error) {
	v, at := 0, ""
	if on {
		v = 1
		at = strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	res, err := s.db.Exec(`UPDATE archive SET picked=?, picked_at=? WHERE job_id=?`, v, at, jobID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ListPicks 官网「大神的审美」栏目: 已推荐列表, 推荐时间倒序(最新勾选在前)。
func (s *Store) ListPicks(limit int) ([]PickRow, error) {
	rows, err := s.db.Query(`SELECT `+pickCols+` FROM archive WHERE picked=1
AND COALESCE(oss_key,'')<>'' ORDER BY picked_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PickRow{}
	for rows.Next() {
		p, err := scanPick(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// PickOnly 仅已推荐的单行(官网下载路由校验: 只有推荐图可从 /go/pick 下)。
func (s *Store) PickOnly(jobID string) (*PickRow, error) {
	row := s.db.QueryRow(`SELECT `+pickCols+` FROM archive WHERE job_id=? AND picked=1`, jobID)
	p, err := scanPick(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

// PickDLThrottled 同一 IP 在滑动 window 内已成功下载 ≥max 张推荐壁纸 → true(限流)。
// 按 pick_dl 事件的 ip+时间窗计数(成功302才记事件, 被拦的第4次不产生计数, 窗口滚动自然恢复)。
func (s *Store) PickDLThrottled(ip string, window time.Duration, max int) (bool, error) {
	if ip == "" {
		return false, nil // 取不到 IP 不限流(fail-open)
	}
	since := time.Now().Add(-window).Format(timeFmt)
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM site_events
WHERE kind='pick_dl' AND ip=? AND ts>=?`, ip, since).Scan(&n); err != nil {
		return false, err
	}
	return n >= max, nil
}

// ListArchivePicked 面板大神审美页: 分页浏览全部归档, onlyPicked=仅已推荐,
// q 按提示词模糊搜; 返回总条数供分页。
func (s *Store) ListArchivePicked(page, size int, onlyPicked bool, q string) ([]PickRow, int, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 120 {
		size = 48
	}
	where := ` WHERE COALESCE(oss_key,'')<>''`
	args := []any{}
	if onlyPicked {
		where += ` AND picked=1`
	}
	if q != "" {
		where += ` AND (positive LIKE ? OR combo LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM archive`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT ` + pickCols + ` FROM archive` + where +
		` ORDER BY created_at DESC, rowid DESC LIMIT ? OFFSET ?`
	rows, err := s.db.Query(query, append(args, size, (page-1)*size)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []PickRow{}
	for rows.Next() {
		p, err := scanPick(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

// DeleteArchive 删除归档行(用户删除图片时联动)。
func (s *Store) DeleteArchive(jobID string) error {
	_, err := s.db.Exec(`DELETE FROM archive WHERE job_id=?`, jobID)
	return err
}

// ClearPregenImage 清预生成成品引用(删除联动: 该单不再可提货)。
func (s *Store) ClearPregenImage(jobID string) error {
	_, err := s.db.Exec(`UPDATE pregen SET ready=0, image_path='', oss_key='', updated_at=? WHERE job_id=?`,
		time.Now().Format(timeFmt), jobID)
	return err
}
