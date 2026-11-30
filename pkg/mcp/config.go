package mcp

import (
	"Buding-Harness/pkg"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const (
	defaultConfigFile = "mcp.json"

	// maxServerNameLen 限制 server 名长度：对外工具名为 mcp_{server}_{tool}，
	// 而多数 LLM API 要求函数名总长 <= 64，需要给工具名留出空间。
	maxServerNameLen = 32
)

// server 名只允许字母、数字和连字符。
// 刻意不允许下划线：工具名格式为 mcp_{server}_{tool}，server 名里没有下划线，
// 才能保证 (server, tool) -> 全局工具名 的映射不会产生歧义。
var reServerName = regexp.MustCompile(`^[a-zA-Z0-9-]+$`)

// utf8BOM 是部分 Windows 编辑器保存 JSON 时会写入的 BOM，json.Unmarshal 无法识别。
var utf8BOM = []byte("\xef\xbb\xbf")

// ConfigFile 对应 ~/.agents/mcp.json 的根结构
type ConfigFile struct {
	MCPServers map[string]ServerConfig `json:"mcpServers"`
}

// ServerConfig 单个 MCP Server 的配置
type ServerConfig struct {
	Type           string            `json:"type,omitempty"`         // stdio | sse | http（留空自动推断：有 url 为 http，有 command 为 stdio）
	Command        string            `json:"command,omitempty"`      // stdio 启动命令
	Args           []string          `json:"args,omitempty"`         // stdio 命令参数
	Env            map[string]string `json:"env,omitempty"`          // stdio 环境变量
	URL            string            `json:"url,omitempty"`          // sse / http 地址
	Headers        map[string]string `json:"headers,omitempty"`      // sse / http 请求头
	ToolTimeoutSec int               `json:"tool_timeout,omitempty"` // 单次工具调用超时（秒），默认 30
	Disabled       bool              `json:"disabled,omitempty"`     // 是否禁用
}

// Clone 返回深拷贝，避免 Args/Env/Headers 与调用方或内部状态共享底层数据。
func (c ServerConfig) Clone() ServerConfig {
	out := c
	out.Args = slices.Clone(c.Args)
	out.Env = maps.Clone(c.Env)
	out.Headers = maps.Clone(c.Headers)
	return out
}

// ValidateServerName 校验 server 名是否可用于生成合法的全局工具名。
func ValidateServerName(name string) error {
	if name == "" {
		return errors.New("server name cannot be empty")
	}
	if len(name) > maxServerNameLen {
		return fmt.Errorf("server name %q is too long (max %d)", name, maxServerNameLen)
	}
	if !reServerName.MatchString(name) {
		return fmt.Errorf("server name %q is invalid: only letters, digits and hyphens are allowed", name)
	}
	return nil
}

// DefaultConfigPath 返回默认的 ~/.agents/mcp.json 绝对路径
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get user home dir: %w", err)
	}
	return filepath.Join(home, pkg.AgentsDirName, defaultConfigFile), nil
}

// LoadConfigFile 从指定路径读取 mcp.json；文件不存在、为空或只含空白字符时返回空配置
func LoadConfigFile(path string) (*ConfigFile, error) {
	cfg := &ConfigFile{MCPServers: make(map[string]ServerConfig)}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read mcp config %s: %w", path, err)
	}

	data = bytes.TrimSpace(bytes.TrimPrefix(data, utf8BOM))
	if len(data) == 0 {
		return cfg, nil
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse mcp config %s: %w", path, err)
	}
	if cfg.MCPServers == nil {
		cfg.MCPServers = make(map[string]ServerConfig)
	}
	return cfg, nil
}

// SaveConfigFile 将配置原子写入 mcp.json
func SaveConfigFile(path string, cfg *ConfigFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if cfg.MCPServers == nil {
		cfg.MCPServers = make(map[string]ServerConfig)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal mcp config: %w", err)
	}
	data = append(data, '\n')

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace config file: %w", err)
	}
	return nil
}
