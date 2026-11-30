package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultToolTimeout = 30 * time.Second

	// defaultMaxResultBytes 单次工具结果返回给模型的最大字节数，超出部分被截断。
	defaultMaxResultBytes = 64 * 1024

	// maxFallbackBlockBytes 未识别类型的 Content 块（走 JSON 兜底）单块的最大字节数。
	maxFallbackBlockBytes = 2 * 1024
)

var errToolTimeout = errors.New("mcp tool call timeout")

// Executor MCP 执行器
type Executor struct {
	manager *Manager

	// MaxResultBytes 限制单次工具结果的最大字节数；<=0 时使用默认值（64KB）。
	MaxResultBytes int
}

// NewExecutor 创建绑定指定 Manager 的执行器；mgr 为 nil 时默认使用全局 Global()
func NewExecutor(mgr *Manager) *Executor {
	if mgr == nil {
		mgr = Global()
	}
	return &Executor{manager: mgr}
}

// Execute 根据全局工具名（如 mcp_filesystem_read_file）执行 MCP 工具并返回归一化文本结果
func (e *Executor) Execute(ctx context.Context, fullToolName string, args map[string]any) (string, error) {
	route, ok := e.manager.GetToolRoute(fullToolName)
	if !ok {
		return "", fmt.Errorf("mcp tool %q not found", fullToolName)
	}
	return e.ExecuteOnServer(ctx, route.ServerName, route.OriginalName, args)
}

// ExecuteOnServer 直接指定 serverName 和原始 toolName 执行工具。
//
// 返回约定：
//   - 调用链路本身失败（连接、超时、协议错误等）→ 返回 error；
//   - 工具已执行但自身报告失败（IsError=true）→ 返回以 "Error: " 开头的文本且 error 为 nil，
//     让模型能看到失败原因并自行修正。
func (e *Executor) ExecuteOnServer(
	ctx context.Context,
	serverName, toolName string,
	args map[string]any,
) (string, error) {
	res, err := e.callRaw(ctx, serverName, toolName, args)
	if err != nil {
		return "", err
	}
	return formatCallResult(res, e.MaxResultBytes), nil
}

func (e *Executor) callRaw(
	ctx context.Context,
	serverName, toolName string,
	args map[string]any,
) (*mcp.CallToolResult, error) {
	m := e.manager

	// acquire 在同一个读锁内完成 closed 检查、查找连接、读取 Session 与 wg.Add，
	// 与 Manager.Close 的写锁屏障配合，避免 Close 与新调用竞态。
	conn, sess, err := m.acquire(serverName)
	if err != nil {
		return nil, err
	}
	defer m.wg.Done()

	timeout := time.Duration(conn.Config.ToolTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = defaultToolTimeout
	}
	tool := conn.findTool(toolName)

	res, err := callWithTimeout(ctx, sess, toolName, args, timeout)
	if err == nil {
		return res, nil
	}

	// 单次调用超时、调用方主动取消、或非会话失效类错误：不重连。
	if errors.Is(err, errToolTimeout) || ctx.Err() != nil || !isSessionInvalidError(err) {
		return nil, err
	}

	m.logger.Warn("mcp session invalid, reconnecting", "server", serverName, "tool", toolName, "err", err)
	newSess, reconnErr := m.reconnect(ctx, conn, sess)
	if reconnErr != nil {
		return nil, fmt.Errorf("%w (reconnect failed: %v)", err, reconnErr)
	}

	// 会话已恢复，但重试可能让非幂等工具（写文件、发消息、下单……）被执行两次，
	// 因此只在"请求确定没送达"或"工具声明只读/幂等"时才重试。
	if !canRetry(tool, err) {
		return nil, fmt.Errorf(
			"mcp tool %s/%s: session was reset and the call was not retried because it may already have been executed: %w",
			serverName, toolName, err)
	}
	return callWithTimeout(ctx, newSess, toolName, args, timeout)
}

func callWithTimeout(
	ctx context.Context,
	sess *mcp.ClientSession,
	toolName string,
	args map[string]any,
	timeout time.Duration,
) (*mcp.CallToolResult, error) {
	childCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := sess.CallTool(childCtx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: args,
	})
	if err != nil && childCtx.Err() != nil && ctx.Err() == nil {
		return nil, fmt.Errorf("%w (%s): %v", errToolTimeout, timeout, err)
	}
	return res, err
}

// canRetry 判断会话重建后是否可以安全地重发本次调用。
func canRetry(tool *mcp.Tool, err error) bool {
	if isNotDeliveredError(err) {
		return true
	}
	if tool != nil && tool.Annotations != nil {
		return tool.Annotations.ReadOnlyHint || tool.Annotations.IdempotentHint
	}
	return false
}

// isNotDeliveredError 判断错误是否表明请求"确定没有被服务端处理"：
// 会话在服务端已失效、连接被拒绝、向已关闭的管道写入。
func isNotDeliveredError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	return containsAny(strings.ToLower(err.Error()),
		"invalid session", "session not found", "connection refused", "broken pipe")
}

// isSessionInvalidError 判断错误是否表明会话/传输已失效、需要重建连接。
// 优先使用类型判断（errors.Is），字符串只匹配几条协议级的固定措辞。
func isSessionInvalidError(err error) bool {
	if err == nil {
		return false
	}
	if isNotDeliveredError(err) {
		return true
	}
	if errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, os.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	return containsAny(strings.ToLower(err.Error()), "transport closed", "connection closed")
}

func containsAny(s string, keywords ...string) bool {
	for _, kw := range keywords {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// formatCallResult 将 MCP 返回的多种 Content 块归一化为文本：
//   - IsError=true 时加 "Error: " 前缀；
//   - 服务端只返回 StructuredContent 时，将其序列化为 JSON 文本
//     （已有文本块时不重复追加，规范要求服务端同时在文本块中给出等价内容）；
//   - 整体结果超过 maxBytes 时截断并附带说明。
func formatCallResult(res *mcp.CallToolResult, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = defaultMaxResultBytes
	}
	if res == nil {
		return "(no output)"
	}

	var (
		parts   []string
		hasText bool
	)
	for _, block := range res.Content {
		switch c := block.(type) {
		case *mcp.TextContent:
			parts = append(parts, c.Text)
			hasText = true
		case *mcp.ImageContent:
			parts = append(parts, fmt.Sprintf("[image: %s, %d bytes]", c.MIMEType, len(c.Data)))
		case *mcp.AudioContent:
			parts = append(parts, fmt.Sprintf("[audio: %s, %d bytes]", c.MIMEType, len(c.Data)))
		case *mcp.EmbeddedResource:
			parts = append(parts, formatEmbeddedResource(c))
		default:
			parts = append(parts, truncateBytes(marshalOrSprint(block), maxFallbackBlockBytes))
		}
	}

	if !hasText && res.StructuredContent != nil {
		parts = append(parts, marshalOrSprint(res.StructuredContent))
	}

	out := "(no output)"
	if len(parts) > 0 {
		out = strings.Join(parts, "\n")
	}
	if res.IsError {
		out = "Error: " + out
	}
	return truncateBytes(out, maxBytes)
}

// formatEmbeddedResource 文本资源直接输出内容；二进制资源（Blob）只输出摘要，避免 base64 撑爆上下文。
func formatEmbeddedResource(c *mcp.EmbeddedResource) string {
	r := c.Resource
	if r == nil {
		return "[resource: (empty)]"
	}
	if r.Text != "" {
		return fmt.Sprintf("[resource: %s]\n%s", r.URI, r.Text)
	}
	return fmt.Sprintf("[resource: %s, %s, %d bytes (binary content omitted)]", r.URI, r.MIMEType, len(r.Blob))
}

func marshalOrSprint(v any) string {
	if raw, err := json.Marshal(v); err == nil {
		return string(raw)
	}
	return fmt.Sprintf("%v", v)
}

// truncateBytes 将 s 截断到不超过 max 字节（不会截断在多字节字符中间），并附带被省略的字节数。
func truncateBytes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("%s\n... (truncated, %d bytes omitted)", s[:cut], len(s)-cut)
}
