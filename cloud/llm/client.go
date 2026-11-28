// Package llm OpenAI 兼容大模型客户端(默认小米 MiMo; 密钥仅存服务端)。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client LLM 客户端。
type Client struct {
	Base  string // 例 https://api.deepseek.com
	Key   string
	Model string // 例 deepseek-chat
	HTTP  *http.Client
}

// New 创建客户端。
func New(base, key, model string) *Client {
	return &Client{
		Base:  strings.TrimRight(base, "/"),
		Key:   key,
		Model: model,
		HTTP:  &http.Client{Timeout: 60 * time.Second},
	}
}

// TokenPlanInfo Token Plan 套餐余量(官方 credits-get 端点, tp- key 专用, 2026-11-28 接入看板)。
type TokenPlanInfo struct {
	Object   string `json:"object"`
	PlanCode string `json:"plan_code"`
	Period   struct {
		StartAt string `json:"start_at"`
		EndAt   string `json:"end_at"`
	} `json:"period"`
	Quota struct {
		TotalCredits     int64 `json:"total_credits"`
		UsedCredits      int64 `json:"used_credits"`
		RemainingCredits int64 `json:"remaining_credits"`
	} `json:"quota"`
	AutoRenew bool `json:"auto_renew"`
}

// TokenPlanStatus 查询套餐余量: GET {Base}/platform/token_plan。
// 一次请求同时验证连通性与余额; 调用方用短超时(看板页面加载即实测, 与 OSS 连通卡同模式)。
// 错误信息不含密钥(HTTP 层不回显请求头, 上游错误体为固定文案)。
func (c *Client) TokenPlanStatus(ctx context.Context) (*TokenPlanInfo, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("未配置 LLM 密钥")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/platform/token_plan", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 120 {
			msg = msg[:120] + "..."
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	var info TokenPlanInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("响应解析失败: %w", err)
	}
	return &info, nil
}

// Enabled 未配置密钥时禁用 LLM(服务端回退规则引擎)。
func (c *Client) Enabled() bool { return c != nil && c.Key != "" && c.Base != "" }

type chatReq struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	MaxTokens      int           `json:"max_tokens,omitempty"`
	ResponseFormat *respFormat   `json:"response_format,omitempty"`
}

type respFormat struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResp struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// ChatJSON 调用 chat/completions 并返回内容(要求 JSON 输出)。
func (c *Client) ChatJSON(ctx context.Context, system, user string) (string, error) {
	reqBody := chatReq{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		// 0.6→0.8(2026-11-27 负责人拍板): 单值骨架下组合恒定, 提高文案层随机性防壁纸同质化
		Temperature: 0.8,
		// 推理模型思维链与 JSON 输出共用上限: 实测常规约 600, 复杂场景预估 ≤3K; 8192 留足余量
		MaxTokens:      8192,
		ResponseFormat: &respFormat{Type: "json_object"},
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Key)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("LLM HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var out chatResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("LLM 响应解析失败: %w", err)
	}
	if out.Error != nil {
		return "", fmt.Errorf("LLM 错误: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("LLM 无返回内容")
	}
	return out.Choices[0].Message.Content, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
