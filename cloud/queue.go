package main

import (
	"context"
	"strings"
	"time"

	"wallpaper/cloud/store"
)

// queue 云端协调器(S3): 出图机代理(aw-agent)领任务渲染, 云端不再直连 ComfyUI、
// 不再有隧道兜底——代理是唯一渲染链路, 因此保留两件事保命:
// ①空闲周期触发主动预生成钩子; ②代理卡死回收(认领超时 → 明确失败, 客户端可续传重试)。
type queue struct {
	st       *store.Store
	logf     func(string, ...any)
	lastIdle time.Time
	idleHook func() // 空闲周期钩子(主动预生成调度器), 可为 nil
}

// Run 工作循环。
func (q *queue) Run(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		q.tick(ctx)
	}
}

func (q *queue) tick(ctx context.Context) {
	// 代理卡死回收: 认领后 10 分钟未回报(进程死亡/断网) → 明确失败(失败后进入可重领窗口);
	// 清单带认领机器名, 多出图机时一眼定位是哪台掉了
	if stale, err := q.st.FailStaleRunning(time.Now().Add(-10 * time.Minute)); err != nil {
		q.logf("卡死任务回收失败: %v", err)
	} else if len(stale) > 0 {
		detail := make([]string, 0, len(stale))
		for _, j := range stale {
			owner := j.AgentID
			if owner == "" {
				owner = "未知"
			}
			detail = append(detail, j.JobID+"("+owner+")")
		}
		q.logf("%d 个任务标记失败(出图机离线或渲染超时): %s", len(stale), strings.Join(detail, ", "))
		if m, err := q.st.DropPregensForFailed(); err == nil && m > 0 {
			q.logf("清理失败任务残留预生成行: %d", m)
		}
	}
	// 等待超时取消(负责人 2026-11-17, 默认 24h 可配): queued/failed 超窗 → 终态失败,
	// 不再认领; 顺带清这些任务的预生成订单, 防 pending 虚增压制主动补池(m013 教训)。
	if n, err := q.st.CancelTimedOutJobs(); err != nil {
		q.logf("任务等待超时取消失败: %v", err)
	} else if n > 0 {
		q.logf("任务等待超时, %d 个已取消(未在时限内完成)", n)
		if m, err := q.st.DropPregensForFailed(); err == nil && m > 0 {
			q.logf("清理超时任务残留预生成行: %d", m)
		}
	}
	// 调度心跳(m016): 面板系统页跨进程回读——服务进程停摆时心跳停走, 看板立即可见
	if err := q.st.TouchSched(time.Now().Unix()); err != nil {
		q.logf("调度心跳落库失败: %v", err)
	}
	// 空闲周期主动预生成(为近24h活跃用户保持 ready 库存; 每分钟至多一次)
	if time.Since(q.lastIdle) > time.Minute {
		q.lastIdle = time.Now()
		if q.idleHook != nil {
			q.idleHook()
		}
	}
}
