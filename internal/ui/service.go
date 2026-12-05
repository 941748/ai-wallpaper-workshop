package ui

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/lxn/walk"

	"wallpaper/internal/backend"
	"wallpaper/internal/cloud"
	"wallpaper/internal/config"
	"wallpaper/internal/desktop"
	"wallpaper/internal/version"
)

// makeBackend 返回出图后端与云客户端(云端为唯一出图模式)。
func makeBackend(cfg *config.Config) (backend.ImageBackend, *cloud.Client) {
	cc := cloud.New(cfg.CloudURL, cfg.UserID, cfg.Token, hostName())
	return &cloud.Backend{C: cc}, cc
}

// hostName 设备名(注册/统计用)。
// pcDeviceInfo 读本机 OEM 厂商/型号组装设备属性(注册/配对随行上报, 配对列表显示用)。
func pcDeviceInfo() *cloud.DeviceInfoPc {
	man, model := desktop.SystemManufacturerModel()
	return cloud.NewPCDeviceInfo(man, model, version.Version)
}

func hostName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "windows-pc"
	}
	return h
}

// ensureRegistered 匿名注册(零注册零登录); 已有身份则跳过。
func ensureRegistered(ctx context.Context, cfg *config.Config) error {
	if cfg.UserID != "" && cfg.Token != "" {
		return nil
	}
	c := cloud.New(cfg.CloudURL, "", "", hostName())
	resp, err := c.Register(ctx, hostName(), pcDeviceInfo())
	if err != nil {
		return fmt.Errorf("匿名注册失败: %w", err)
	}
	cfg.UserID = resp.UserID
	cfg.Token = resp.Token
	return nil
}

// testConnection 连通性测试: 云主站+配额由 err 表达, 并读 /health 的 render_ok 探测出图链路。
func testConnection(cfg *config.Config) (renderOK bool, err error) {
	c := cloud.New(cfg.CloudURL, cfg.UserID, cfg.Token, hostName())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h, err := c.Health(ctx)
	if err != nil {
		return false, err
	}
	if !h.OK {
		return false, fmt.Errorf("云端未就绪")
	}
	if !h.QuotaOK {
		return false, fmt.Errorf("云端配额已用尽")
	}
	return h.RenderOK, nil
}

// showError 弹出错误提示。
func showError(owner walk.Form, format string, args ...any) {
	walk.MsgBox(owner, config.AppNameCN, fmt.Sprintf(format, args...), walk.MsgBoxIconError)
}

// showInfo 弹出信息提示。
func showInfo(owner walk.Form, format string, args ...any) {
	walk.MsgBox(owner, config.AppNameCN, fmt.Sprintf(format, args...), walk.MsgBoxIconInformation)
}
