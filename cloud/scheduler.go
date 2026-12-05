package main

import (
	"encoding/json"
	"time"

	"wallpaper/internal/config"
	"wallpaper/internal/prompt"
)

// 空闲主动预生成参数: 每用户 ready 目标 / 活跃窗口 / 单次调度上限。
// ready 目标=1(2026-11-17 负责人拍板: 本地池与云池各自只缓存一张, 不存太多);
// 窗口口径=ready+在途, 故在途订单自然 ≤1(在途满即不下单, 客户端先提货现成图)。
const (
	proactiveReadyTarget  = 1
	proactiveActiveWindow = 24 * time.Hour
	proactiveMaxPerTick   = 4
)

// proactivePregen 空闲调度器: 为近 24h 活跃用户在云端主动保持 proactiveReadyTarget 张
// ready 预生成图(不依赖客户端先下单), 使客户端下次唤醒可"秒提"而无需现场等待。
// 由队列 worker 空闲分支周期调用; 复用客户端下单同一路径, 因此同样计入用户配额。
func (a *API) proactivePregen() {
	users, err := a.st.ListActiveUsers(time.Now().Add(-proactiveActiveWindow))
	if err != nil {
		a.logf("主动预生成: 活跃用户查询失败: %v", err)
		return
	}
	submitted := 0
	for _, uid := range users {
		if submitted >= proactiveMaxPerTick {
			return
		}
		snap, err := a.st.LoadProfileSnapshot(uid)
		if err != nil || snap == nil || snap.ProfileVersion <= 0 {
			continue // 尚无画像(如刚注册还未选择), 不代下单
		}
		ready, _ := a.st.CountPregenReady(uid, snap.ProfileVersion)
		pending, _ := a.st.CountPregenPending(uid)
		if proactiveReadyTarget-ready-pending <= 0 {
			continue
		}
		u, err := a.st.UserByID(uid)
		if err != nil || u == nil || u.Disabled {
			continue
		}
		if !a.checkQuota(u, "llm") || !a.checkQuota(u, "gen") {
			continue // 配额不足不代下, 避免挤占用户自用额度
		}
		// 预生成屏幕尺寸(池只服务 PC): 优先最近活跃 PC 设备的屏幕(方案A 设备维度),
		// 兜底共享快照但仅信横向值(快照 screen 语义=PC 主屏; 竖屏多为未知/安卓写入)。
		// 两者皆无(如纯安卓用户, 安卓 MVP 不消费池)则跳过, 不浪费配额。
		sw, sh := 0, 0
		if w, h, err := a.st.RecentPCScreen(uid); err == nil && w > 0 && h > 0 {
			sw, sh = w, h
		} else if snap.ScreenW > 0 && snap.ScreenW >= snap.ScreenH {
			sw, sh = snap.ScreenW, snap.ScreenH
		}
		if sw == 0 {
			continue
		}
		req := nextReq{
			ProfileVersion: snap.ProfileVersion,
			ScreenW:        sw, ScreenH: sh,
		}
		_ = json.Unmarshal([]byte(snap.Profile), &req.Profile)
		_ = json.Unmarshal([]byte(snap.Disliked), &req.Disliked)
		_ = json.Unmarshal([]byte(snap.Custom), &req.CustomKeywords)
		_ = json.Unmarshal([]byte(snap.Packs), &req.Packs)
		// 无包防线: 包党画像(权重全 0.3)推不出包时逐维采样会满词典乱出
		// (枪械/飞机/漫画等非偏好题材), 此时代下单只会污染 ready 图, 直接跳过;
		// "[]"=用户显式清空 → 交由客户端自行下单。
		if req.Packs != nil {
			if len(req.Packs) == 0 {
				continue
			}
		} else if len(req.Profile) == 0 {
			continue
		} else {
			tmp := config.NewProfile()
			tmp.Weights = req.Profile
			if len(prompt.InferPacks(tmp, a.loadPrompts().Packs)) == 0 {
				continue
			}
		}
		if a.submitPregenOrder(u, req) != "" {
			submitted++
		}
	}
}
