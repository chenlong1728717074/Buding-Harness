package mcp

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolNamePrefix     = "mcp_"
	maxFullToolNameLen = 64
)

var (
	errManagerClosed = errors.New("mcp manager is closed")

	// 工具名中不符合 ^[a-zA-Z0-9_-]+$ 的字符统一替换为下划线。
	reUnsafeToolChar = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
)

// ToolRoute 记录对外暴露的工具名与底层 Server/原始工具名的映射
type ToolRoute struct {
	FullName     string // 格式：mcp_{server}_{tool}（已清洗，总长 <= 64）
	ServerName   string
	OriginalName string
	Tool         *mcp.Tool
}

// ServerConnection 表示单个已连接的 MCP Server。
// Name / Config / Tools 在创建后不再修改；Client / Session 只在持有 Manager.mu 写锁时变更。
type ServerConnection struct {
	Name    string
	Config  ServerConfig
	Client  *mcp.Client
	Session *mcp.ClientSession
	Tools   []*mcp.Tool

	reconnMu sync.Mutex
}

// findTool 按原始名称查找工具定义（Tools 创建后不可变，无需加锁）。
func (c *ServerConnection) findTool(name string) *mcp.Tool {
	for _, t := range c.Tools {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// Manager 全局 MCP 管理器：负责配置持久化、连接池维护与工具路由表
type Manager struct {
	configPath string
	configs    map[string]ServerConfig // 值在存入后不再原地修改，只会整体替换
	servers    map[string]*ServerConnection
	routes     map[string]ToolRoute // fullToolName -> ToolRoute

	mu     sync.RWMutex
	closed atomic.Bool
	wg     sync.WaitGroup
	logger *slog.Logger

	// 配置落盘：快照在 mu 内生成，磁盘 IO 在 mu 外进行，由 saveMu 串行化。
	saveSeq  uint64     // 最近一次快照的序号，受 mu 保护
	saveMu   sync.Mutex // 串行化磁盘写入
	savedSeq uint64     // 已落盘的最大快照序号，受 saveMu 保护
}

var (
	globalMgr  *Manager
	globalOnce sync.Once
)

// Global 获取全局唯一的 MCP Manager 单例（默认读取当前工作目录下的 mcp.json）
func Global() *Manager {
	globalOnce.Do(func() {
		path, err := DefaultConfigPath()
		if err != nil {
			slog.Error("resolve default mcp config path failed", "err", err)
		}
		globalMgr = NewManager(path, slog.Default())
	})
	return globalMgr
}

// NewManager 创建指定配置路径的 Manager（便于测试或自定义路径）
func NewManager(configPath string, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		configPath: configPath,
		configs:    make(map[string]ServerConfig),
		servers:    make(map[string]*ServerConnection),
		routes:     make(map[string]ToolRoute),
		logger:     logger,
	}
}

// LoadAndConnect 从 mcp.json 加载配置并并发连接所有启用的 MCP Server
func (m *Manager) LoadAndConnect(ctx context.Context) error {
	if m.closed.Load() {
		return errManagerClosed
	}

	cfgFile, err := LoadConfigFile(m.configPath)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.configs = cfgFile.MCPServers
	m.mu.Unlock()

	var (
		wg           sync.WaitGroup
		errs         = make(chan error, len(cfgFile.MCPServers))
		enabledCount int
	)

	for name, cfg := range cfgFile.MCPServers {
		if cfg.Disabled {
			continue
		}
		enabledCount++

		if err := ValidateServerName(name); err != nil {
			m.logger.Error("mcp server skipped: invalid name", "server", name, "err", err)
			errs <- fmt.Errorf("server %s: %w", name, err)
			continue
		}

		wg.Add(1)
		go func(name string, cfg ServerConfig) {
			defer wg.Done()
			if err := m.connectServer(ctx, name, cfg); err != nil {
				m.logger.Error("mcp connect failed", "server", name, "err", err)
				errs <- fmt.Errorf("server %s: %w", name, err)
			}
		}(name, cfg)
	}

	wg.Wait()
	close(errs)

	var allErrs []error
	for e := range errs {
		allErrs = append(allErrs, e)
	}
	if enabledCount > 0 && len(allErrs) == enabledCount {
		return errors.Join(allErrs...)
	}
	return nil
}

// AddServer 新增 MCP 配置、持久化到 mcp.json，并在未禁用时立即建立连接
func (m *Manager) AddServer(ctx context.Context, name string, cfg ServerConfig) error {
	if err := ValidateServerName(name); err != nil {
		return err
	}
	cfg = cfg.Clone()

	m.mu.Lock()
	if _, exists := m.configs[name]; exists {
		m.mu.Unlock()
		return fmt.Errorf("mcp server %q already exists", name)
	}
	m.configs[name] = cfg
	snap, seq := m.snapshotLocked()
	m.mu.Unlock()

	if err := m.persist(snap, seq); err != nil {
		return err
	}

	if cfg.Disabled {
		return nil
	}
	return m.connectServer(ctx, name, cfg)
}

// UpdateServer 修改已有 MCP 配置、持久化到 mcp.json，并热重启对应连接
func (m *Manager) UpdateServer(ctx context.Context, name string, cfg ServerConfig) error {
	if err := ValidateServerName(name); err != nil {
		return err
	}
	cfg = cfg.Clone()

	m.mu.Lock()
	if _, exists := m.configs[name]; !exists {
		m.mu.Unlock()
		return fmt.Errorf("mcp server %q not found", name)
	}
	m.configs[name] = cfg

	// 在锁内取出旧 Session（reconnect 会在写锁内修改它），关闭动作放到锁外。
	var oldSess *mcp.ClientSession
	if oldConn := m.servers[name]; oldConn != nil {
		oldSess = oldConn.Session
	}
	delete(m.servers, name) // 之后在途调用的 reconnect 会发现 conn 已被移除而放弃重连
	m.rebuildRoutesLocked()
	snap, seq := m.snapshotLocked()
	m.mu.Unlock()

	if oldSess != nil {
		_ = oldSess.Close()
	}
	if err := m.persist(snap, seq); err != nil {
		return err
	}

	if cfg.Disabled {
		return nil
	}
	return m.connectServer(ctx, name, cfg)
}

// RemoveServer 删除 MCP 配置、持久化到 mcp.json，并关闭对应连接
func (m *Manager) RemoveServer(name string) error {
	m.mu.Lock()
	if _, exists := m.configs[name]; !exists {
		m.mu.Unlock()
		return fmt.Errorf("mcp server %q not found", name)
	}
	delete(m.configs, name)

	var oldSess *mcp.ClientSession
	if oldConn := m.servers[name]; oldConn != nil {
		oldSess = oldConn.Session
	}
	delete(m.servers, name)
	m.rebuildRoutesLocked()
	snap, seq := m.snapshotLocked()
	m.mu.Unlock()

	if oldSess != nil {
		_ = oldSess.Close()
	}
	return m.persist(snap, seq)
}

// ConfigPath 返回当前 Manager 绑定的 mcp.json 配置文件路径
func (m *Manager) ConfigPath() string {
	return m.configPath
}

// ReloadConfigs 从磁盘重新加载 mcp.json 到内存配置表（不影响现有已建立的连接），
// 避免手动编辑 mcp.json 后查询不到最新配置。
func (m *Manager) ReloadConfigs() error {
	if m.configPath == "" {
		return nil
	}
	cfgFile, err := LoadConfigFile(m.configPath)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.configs = cfgFile.MCPServers
	m.mu.Unlock()
	return nil
}

// GetConfig 返回指定 MCP Server 配置的深拷贝
func (m *Manager) GetConfig(name string) (ServerConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	cfg, ok := m.configs[name]
	if !ok {
		return ServerConfig{}, false
	}
	return cfg.Clone(), true
}

// IsConnected 判断指定 MCP Server 当前是否已建立活跃连接
func (m *Manager) IsConnected(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, ok := m.servers[name]
	return ok && conn != nil && conn.Session != nil
}

// ListConfigs 返回当前所有已配置的 MCP Server 的深拷贝
func (m *Manager) ListConfigs() map[string]ServerConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make(map[string]ServerConfig, len(m.configs))
	for k, v := range m.configs {
		out[k] = v.Clone()
	}
	return out
}

// FetchServerTools 确保指定且已启用的 MCP Server 处于连接状态，并实时查询其暴露的全部工具列表。
// 若 Server 被禁用则返回 (nil, false, nil)；若连接或查询失败则返回对应错误与当前连接状态。
func (m *Manager) FetchServerTools(ctx context.Context, name string) ([]ToolRoute, bool, error) {
	cfg, ok := m.GetConfig(name)
	if !ok {
		return nil, false, fmt.Errorf("mcp server %q not found", name)
	}
	if cfg.Disabled {
		return nil, false, nil
	}
	if err := ValidateServerName(name); err != nil {
		return nil, false, err
	}

	// 若尚未连接则立即尝试连接（connectServer 内部会拉取并缓存工具列表）
	if !m.IsConnected(name) {
		if err := m.connectServer(ctx, name, cfg); err != nil {
			return nil, false, err
		}
		return m.listServerRoutes(name), true, nil
	}

	// 已连接时直接向活跃 Session 实时拉取最新工具列表；若会话失效则尝试重连一次
	conn, sess, err := m.acquire(name)
	if err != nil {
		return nil, false, err
	}
	defer m.wg.Done()

	routes, iterErr := collectSessionTools(ctx, name, sess)
	if iterErr != nil && isSessionInvalidError(iterErr) {
		m.logger.Warn("mcp session invalid when listing tools, reconnecting", "server", name, "err", iterErr)
		newSess, reconnErr := m.reconnect(ctx, conn, sess)
		if reconnErr != nil {
			return m.listServerRoutes(name), false, fmt.Errorf("%w (reconnect failed: %v)", iterErr, reconnErr)
		}
		routes, iterErr = collectSessionTools(ctx, name, newSess)
	}
	if iterErr != nil {
		return m.listServerRoutes(name), true, iterErr
	}
	return routes, true, nil
}

func collectSessionTools(ctx context.Context, serverName string, sess *mcp.ClientSession) ([]ToolRoute, error) {
	routes := make([]ToolRoute, 0)
	for tool, err := range sess.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		routes = append(routes, ToolRoute{
			FullName:     buildFullToolName(serverName, tool.Name),
			ServerName:   serverName,
			OriginalName: tool.Name,
			Tool:         tool,
		})
	}
	slices.SortFunc(routes, func(a, b ToolRoute) int {
		return strings.Compare(a.FullName, b.FullName)
	})
	return routes, nil
}

func (m *Manager) listServerRoutes(serverName string) []ToolRoute {
	m.mu.RLock()
	routes := make([]ToolRoute, 0)
	for _, r := range m.routes {
		if r.ServerName == serverName {
			routes = append(routes, r)
		}
	}
	m.mu.RUnlock()

	slices.SortFunc(routes, func(a, b ToolRoute) int {
		return strings.Compare(a.FullName, b.FullName)
	})
	return routes
}

// ListTools 返回所有已连接 Server 暴露的工具路由列表，按 FullName 升序排列（顺序稳定）。
func (m *Manager) ListTools() []ToolRoute {
	m.mu.RLock()
	out := make([]ToolRoute, 0, len(m.routes))
	for _, r := range m.routes {
		out = append(out, r)
	}
	m.mu.RUnlock()

	slices.SortFunc(out, func(a, b ToolRoute) int {
		return strings.Compare(a.FullName, b.FullName)
	})
	return out
}

// GetToolRoute 根据全局工具名（如 mcp_filesystem_read_file）查找路由信息
func (m *Manager) GetToolRoute(fullName string) (ToolRoute, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.routes[fullName]
	return r, ok
}

// Close 优雅关闭所有连接：拒绝新调用 -> 等待在途调用结束 -> 关闭全部 Session
func (m *Manager) Close() error {
	if m.closed.Swap(true) {
		return nil
	}

	// 写锁屏障：acquire 在 RLock 内完成"检查 closed + wg.Add"。
	// 拿到写锁说明所有已通过检查的调用都已完成 wg.Add，之后新进入的调用只会看到 closed=true，
	// 这样 wg.Wait 不会与 wg.Add 并发。
	m.mu.Lock()
	m.mu.Unlock() //nolint:staticcheck // 空临界区是有意为之的屏障

	m.wg.Wait()

	m.mu.Lock()
	sessions := make(map[string]*mcp.ClientSession, len(m.servers))
	for name, conn := range m.servers {
		if conn.Session != nil {
			sessions[name] = conn.Session
		}
	}
	m.servers = make(map[string]*ServerConnection)
	m.routes = make(map[string]ToolRoute)
	m.mu.Unlock()

	var errs []error
	for name, sess := range sessions {
		if err := sess.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// --- 内部方法 ---

// acquire 获取指定 Server 的连接与当前 Session，并登记一次在途调用（wg.Add）。
// 调用方必须在结束时调用 m.wg.Done()。
// "检查 closed"与"wg.Add"都在 RLock 内完成，与 Close 的写锁屏障配合。
func (m *Manager) acquire(serverName string) (*ServerConnection, *mcp.ClientSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.closed.Load() {
		return nil, nil, errManagerClosed
	}
	conn, ok := m.servers[serverName]
	if !ok {
		return nil, nil, fmt.Errorf("mcp server %q is not connected", serverName)
	}
	m.wg.Add(1)
	return conn, conn.Session, nil
}

// checkActiveLocked 判断 conn 是否仍是 Manager 当前登记的连接。
// 调用方需持有 m.mu（读锁或写锁均可）。
func (m *Manager) checkActiveLocked(conn *ServerConnection) error {
	if m.closed.Load() {
		return errManagerClosed
	}
	if m.servers[conn.Name] != conn {
		return fmt.Errorf("mcp server %q was removed or replaced", conn.Name)
	}
	return nil
}

// snapshotLocked 在持有 m.mu 时生成配置快照与递增序号。
// m.configs 中的值存入后不会被原地修改，因此对 map 做浅拷贝即可。
func (m *Manager) snapshotLocked() (*ConfigFile, uint64) {
	cfgs := make(map[string]ServerConfig, len(m.configs))
	for k, v := range m.configs {
		cfgs[k] = v
	}
	m.saveSeq++
	return &ConfigFile{MCPServers: cfgs}, m.saveSeq
}

// persist 在不持有 m.mu 的情况下将快照写盘，避免磁盘 IO 阻塞 callRaw 等读路径。
// 快照是完整状态，序号更大的快照一定包含更小序号快照的全部修改，
// 因此若更新的快照已经落盘，较旧的快照直接跳过，防止并发写入时旧数据覆盖新数据。
func (m *Manager) persist(snap *ConfigFile, seq uint64) error {
	if m.configPath == "" {
		return nil
	}

	m.saveMu.Lock()
	defer m.saveMu.Unlock()

	if seq <= m.savedSeq {
		return nil
	}
	if err := SaveConfigFile(m.configPath, snap); err != nil {
		return err
	}
	m.savedSeq = seq
	return nil
}

// rebuildRoutesLocked 重建路由表。按 server 名排序遍历，保证冲突时的取舍是确定的。
func (m *Manager) rebuildRoutesLocked() {
	serverNames := make([]string, 0, len(m.servers))
	for name := range m.servers {
		serverNames = append(serverNames, name)
	}
	slices.Sort(serverNames)

	routes := make(map[string]ToolRoute)
	for _, serverName := range serverNames {
		for _, tool := range m.servers[serverName].Tools {
			fullName := buildFullToolName(serverName, tool.Name)
			if prev, dup := routes[fullName]; dup {
				m.logger.Warn("mcp tool name collision, tool skipped",
					"full_name", fullName,
					"skipped", serverName+"/"+tool.Name,
					"kept", prev.ServerName+"/"+prev.OriginalName)
				continue
			}
			routes[fullName] = ToolRoute{
				FullName:     fullName,
				ServerName:   serverName,
				OriginalName: tool.Name,
				Tool:         tool,
			}
		}
	}
	m.routes = routes
}

// buildFullToolName 生成对外暴露的工具名 mcp_{server}_{tool}：
//  1. 工具名中的非法字符替换为下划线；
//  2. 总长超过 64 时截断，并追加由原始名称计算的短哈希，保证截断后仍然唯一。
//
// server 名已由 ValidateServerName 约束为 [a-zA-Z0-9-]，因此结果全为 ASCII，按字节截断是安全的。
func buildFullToolName(server, tool string) string {
	full := toolNamePrefix + server + "_" + reUnsafeToolChar.ReplaceAllString(tool, "_")
	if len(full) <= maxFullToolNameLen {
		return full
	}
	sum := sha1.Sum([]byte(server + "\x00" + tool))
	suffix := "_" + hex.EncodeToString(sum[:4])
	return full[:maxFullToolNameLen-len(suffix)] + suffix
}

func (m *Manager) connectServer(ctx context.Context, name string, cfg ServerConfig) error {
	if m.closed.Load() {
		return errManagerClosed
	}

	client, session, err := m.dial(ctx, cfg)
	if err != nil {
		return err
	}

	var tools []*mcp.Tool
	if initRes := session.InitializeResult(); initRes != nil && initRes.Capabilities.Tools != nil {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				m.logger.Warn("mcp list tool error", "server", name, "err", err)
				continue
			}
			tools = append(tools, tool)
		}
	}

	conn := &ServerConnection{
		Name:    name,
		Config:  cfg,
		Client:  client,
		Session: session,
		Tools:   tools,
	}

	m.mu.Lock()
	// dial 期间 Manager 可能已被关闭，或该 Server 已被删除：此时必须丢弃新连接，否则会泄漏。
	if m.closed.Load() {
		m.mu.Unlock()
		_ = session.Close()
		return errManagerClosed
	}
	if _, stillConfigured := m.configs[name]; !stillConfigured {
		m.mu.Unlock()
		_ = session.Close()
		return fmt.Errorf("mcp server %q was removed while connecting", name)
	}

	// 已存在同名连接（例如重复调用 LoadAndConnect）时，替换并关闭旧连接。
	var oldSess *mcp.ClientSession
	if old := m.servers[name]; old != nil {
		oldSess = old.Session
	}
	m.servers[name] = conn
	m.rebuildRoutesLocked()
	m.mu.Unlock()

	if oldSess != nil {
		_ = oldSess.Close()
	}

	m.logger.Info("mcp server connected", "server", name, "tools", len(tools))
	return nil
}

// resolveTransportType 归一化并推断传输类型。
// 留空时：有 url 推断为 http（Streamable HTTP），有 command 推断为 stdio。
// 连接旧版 SSE 端点（/sse）的服务需要显式配置 "type": "sse"。
func resolveTransportType(cfg ServerConfig) (string, error) {
	t := strings.ToLower(strings.TrimSpace(cfg.Type))
	switch t {
	case "":
		switch {
		case cfg.URL != "":
			return "http", nil
		case cfg.Command != "":
			return "stdio", nil
		default:
			return "", fmt.Errorf("either command or url must be configured")
		}
	case "streamable-http", "streamable_http", "streamablehttp":
		return "http", nil
	default:
		return t, nil
	}
}

func newHTTPClient(headers map[string]string) *http.Client {
	if len(headers) == 0 {
		return nil
	}
	return &http.Client{
		Transport: &headerRoundTripper{
			base:    http.DefaultTransport,
			headers: headers,
		},
	}
}

func (m *Manager) dial(ctx context.Context, cfg ServerConfig) (*mcp.Client, *mcp.ClientSession, error) {
	transportType, err := resolveTransportType(cfg)
	if err != nil {
		return nil, nil, err
	}

	var transport mcp.Transport
	switch transportType {
	case "stdio":
		if cfg.Command == "" {
			return nil, nil, fmt.Errorf("command is required for stdio transport")
		}
		cmd := exec.Command(cfg.Command, cfg.Args...)
		cmd.Env = mergeEnv(os.Environ(), cfg.Env)
		transport = &mcp.CommandTransport{Command: cmd}

	case "sse":
		// 旧版 HTTP+SSE 协议（GET /sse 建立事件流 + POST 消息端点），与 Streamable HTTP 不兼容。
		if cfg.URL == "" {
			return nil, nil, fmt.Errorf("url is required for sse transport")
		}
		transport = &mcp.SSEClientTransport{
			Endpoint:   cfg.URL,
			HTTPClient: newHTTPClient(cfg.Headers),
		}

	case "http":
		// Streamable HTTP（当前 MCP 规范的标准 HTTP 传输）。
		if cfg.URL == "" {
			return nil, nil, fmt.Errorf("url is required for http transport")
		}
		transport = &mcp.StreamableClientTransport{
			Endpoint:             cfg.URL,
			HTTPClient:           newHTTPClient(cfg.Headers),
			DisableStandaloneSSE: true,
		}

	default:
		return nil, nil, fmt.Errorf("unsupported transport type: %s", transportType)
	}

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "my-agent",
		Version: "1.0.0",
	}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("connect failed: %w", err)
	}
	return client, session, nil
}

// reconnect 为 conn 重建 Session。
// 重连前后都会校验 conn 仍是 Manager 当前登记的连接：
// 若 Server 已被删除/替换或 Manager 已关闭，则放弃重连并关闭新建的 Session，避免泄漏"幽灵连接"。
func (m *Manager) reconnect(
	ctx context.Context,
	conn *ServerConnection,
	failedSess *mcp.ClientSession,
) (*mcp.ClientSession, error) {
	conn.reconnMu.Lock()
	defer conn.reconnMu.Unlock()

	m.mu.RLock()
	activeErr := m.checkActiveLocked(conn)
	current := conn.Session
	m.mu.RUnlock()
	if activeErr != nil {
		return nil, activeErr
	}
	// 其他 goroutine 已经完成重连，直接复用。
	if current != nil && current != failedSess {
		return current, nil
	}

	if failedSess != nil {
		_ = failedSess.Close()
	}

	client, newSess, err := m.dial(ctx, conn.Config)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if activeErr := m.checkActiveLocked(conn); activeErr != nil {
		m.mu.Unlock()
		_ = newSess.Close()
		return nil, activeErr
	}
	conn.Client = client
	conn.Session = newSess
	m.mu.Unlock()

	m.logger.Info("mcp reconnected", "server", conn.Name)
	return newSess, nil
}

func mergeEnv(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return base
	}
	envMap := make(map[string]string, len(base)+len(overrides))
	for _, kv := range base {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	for k, v := range overrides {
		envMap[k] = v
	}
	out := make([]string, 0, len(envMap))
	for k, v := range envMap {
		out = append(out, k+"="+v)
	}
	return out
}

type headerRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range h.headers {
		clone.Header.Set(k, v)
	}
	return h.base.RoundTrip(clone)
}
