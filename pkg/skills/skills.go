package skills

import (
	"Buding-Harness/pkg"
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/adrg/frontmatter"
)

const (
	skillsDirName = "skills"
	skillFileName = "SKILL.md"

	sourceExecutable = "executable"
	sourceHome       = "home"
	sourceCustom     = "custom"

	// Agent Skills 规范中的字段限制。
	maxNameLen        = 64
	maxDescriptionLen = 1024

	// 兜底描述（从正文提取）的最大长度。
	maxFallbackDescLen = 200

	// 单个 Skill 最多扫描的资源文件数，防止数据集/模板目录导致列表膨胀。
	maxResources = 200

	defaultInstruction = "Choose the most relevant skill based on the user's request."
)

var (
	// name 规范：小写字母/数字，以单个连字符分隔，不允许首尾或连续连字符。
	reValidName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

	reMdImage      = regexp.MustCompile(`!\[(.*?)\]\(.*?\)`)
	reMdLink       = regexp.MustCompile(`\[(.*?)\]\(.*?\)`)
	reMdInlineCode = regexp.MustCompile("`([^`]*)`")
	reMdBold       = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	// 斜体：要求 * 紧贴文字（两侧不是空白），避免误伤 "a * b"、"*.go and *.md" 这类通配符/乘号。
	reMdItalic = regexp.MustCompile(`\*([^*\s]|[^*\s][^*]*?[^*\s])\*`)
)

// StringList 表示字符串列表，支持多种 YAML 书写格式。
type StringList []string

// UnmarshalYAML 自定义 YAML 反序列化逻辑，同时兼容字符串数组（如 ["Bash", "Read"]）
// 和空格分隔字符串（如 "Bash Read"）。
//
// 注意：该签名适用于 gopkg.in/yaml.v2（adrg/frontmatter 的默认实现）。
// 若将来切换到 yaml.v3，需改为 UnmarshalYAML(*yaml.Node) error。
func (s *StringList) UnmarshalYAML(unmarshal func(any) error) error {
	var list []string
	if err := unmarshal(&list); err == nil {
		*s = list
		return nil
	}
	var str string
	if err := unmarshal(&str); err != nil {
		return fmt.Errorf("allowed-tools must be a list or a space-separated string: %w", err)
	}
	*s = strings.Fields(str)
	return nil
}

type skillSource struct {
	dir  string
	name string
}

type SkillLoader struct {
	sources     []skillSource
	instruction string
}

// SkillInfo 描述一个 Skill 的完整元数据（含资源清单），用于 LoadSkill 等场景。
type SkillInfo struct {
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	Description   string   `json:"description"`
	Source        string   `json:"source"`
	Compatibility string   `json:"compatibility,omitempty"`
	AllowedTools  []string `json:"allowed_tools,omitempty"`
	Resources     []string `json:"resources,omitempty"`
}

type SkillContent struct {
	SkillInfo
	Content string `json:"content"`
}

type SkillMeta struct {
	Name          string     `yaml:"name"`
	Description   string     `yaml:"description"`
	Compatibility string     `yaml:"compatibility"`
	AllowedTools  StringList `yaml:"allowed-tools"`
}

// SkillSummary 是注入系统提示词的精简视图，只含 name + description。
// 完整内容与资源清单按需通过 LoadSkill 获取（渐进式披露），以节省 token。
type SkillSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// NewSkillLoader 创建默认的 SkillLoader 实例。
// 按优先级依次加载：1. 当前可执行文件目录下的 .agents/skills/；2. 用户主目录下的 ~/.agents/skills/。
func NewSkillLoader() *SkillLoader {
	var sources []skillSource

	// 1. 当前可执行文件所在目录下的 /skills/
	if execPath, err := os.Executable(); err == nil {
		execSkillsDir := filepath.Join(filepath.Dir(execPath), pkg.AgentsDirName, skillsDirName)
		sources = append(sources, skillSource{dir: execSkillsDir, name: sourceExecutable})
	}

	// 2. 用户主目录下的 ~/.agents/skills/
	if homeDir, err := os.UserHomeDir(); err == nil {
		homeSkillsDir := filepath.Join(homeDir, pkg.AgentsDirName, skillsDirName)
		sources = append(sources, skillSource{dir: homeSkillsDir, name: sourceHome})
	}

	return &SkillLoader{sources: sources, instruction: defaultInstruction}
}

// NewSkillLoaderWithDirs 使用指定的自定义目录列表创建 SkillLoader 实例，
// 便于单元测试或扩展额外的加载路径。
// 各目录的来源名依次为 custom-1、custom-2……，以便区分。
func NewSkillLoaderWithDirs(dirs ...string) *SkillLoader {
	sources := make([]skillSource, 0, len(dirs))
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		sources = append(sources, skillSource{
			dir:  dir,
			name: fmt.Sprintf("%s-%d", sourceCustom, len(sources)+1),
		})
	}
	return &SkillLoader{sources: sources, instruction: defaultInstruction}
}

// WithInstruction 自定义 LoadSkillsSummary 中的选择指令（例如改为中文），返回自身以便链式调用。
func (l *SkillLoader) WithInstruction(instruction string) *SkillLoader {
	l.instruction = instruction
	return l
}

// ListSkills 按目录优先级扫描所有可用的 Skill，提取元数据与配套资源清单。
// 同名 Skill 会自动去重，高优先级目录覆盖低优先级目录。
func (l *SkillLoader) ListSkills() []SkillInfo {
	return l.discover(true)
}

// discover 是扫描的内部实现。withResources 为 false 时跳过资源目录的递归遍历，
// 供 LoadSkill 这类只需要定位 Skill 的场景使用，避免无谓的 IO。
func (l *SkillLoader) discover(withResources bool) []SkillInfo {
	var result []SkillInfo
	seen := make(map[string]string) // name -> 生效的 Skill 目录

	for _, src := range l.sources {
		entries, err := os.ReadDir(src.dir)
		if err != nil {
			// 目录不存在是常态（用户没建过），其他错误才值得提示。
			if !os.IsNotExist(err) {
				slog.Warn("skills: cannot read skills dir", "dir", src.dir, "err", err)
			}
			continue
		}
		for _, entry := range entries {
			dirName := entry.Name()
			if strings.HasPrefix(dirName, ".") {
				continue
			}

			skillDir := filepath.Join(src.dir, dirName)
			skillFile := filepath.Join(skillDir, skillFileName)

			// 注意：这里刻意使用 os.Stat 而不是 entry.IsDir()。
			// 软链接目录的 entry.IsDir() 为 false，用 Stat 才能兼容软链接形式的 Skill。
			// 请勿"优化"为 entry.IsDir()。
			info, err := os.Stat(skillFile)
			if err != nil || info.IsDir() {
				continue
			}

			meta, err := l.readSkillMeta(skillFile)
			if err != nil {
				slog.Warn("skills: skip skill with invalid SKILL.md", "path", skillFile, "err", err)
				continue
			}
			if meta.Description == "" {
				slog.Warn("skills: skip skill without description", "path", skillFile)
				continue
			}
			if meta.Name == "" {
				meta.Name = dirName
			}
			if !validateName(meta.Name) {
				slog.Warn("skills: skip skill with invalid name",
					"path", skillFile, "name", meta.Name,
					"rule", fmt.Sprintf("lowercase letters/digits/hyphens, <=%d chars", maxNameLen))
				continue
			}
			if meta.Name != dirName {
				slog.Warn("skills: skill name differs from directory name",
					"name", meta.Name, "dir", dirName, "path", skillDir)
			}
			if n := len([]rune(meta.Description)); n > maxDescriptionLen {
				slog.Warn("skills: description too long, truncated",
					"name", meta.Name, "len", n, "max", maxDescriptionLen)
				meta.Description = truncateRunes(meta.Description, maxDescriptionLen)
			}

			if winner, exists := seen[meta.Name]; exists {
				slog.Debug("skills: duplicate skill ignored (higher-priority one wins)",
					"name", meta.Name, "ignored", skillDir, "effective", winner)
				continue
			}
			seen[meta.Name] = skillDir

			skill := SkillInfo{
				Name:          meta.Name,
				Path:          skillDir,
				Description:   meta.Description,
				Source:        src.name,
				Compatibility: meta.Compatibility,
				AllowedTools:  meta.AllowedTools,
			}
			if withResources {
				skill.Resources = scanResources(skillDir)
			}
			result = append(result, skill)
		}
	}

	return result
}

// readSkillMeta 读取并解析 SKILL.md 顶部的 YAML Frontmatter。
// Frontmatter 格式错误时返回错误（不再用损坏的内容兜底，避免抓到垃圾描述）。
// 若 Frontmatter 中未提供 description，则自动提取 Markdown 正文第一段作为兜底描述。
func (l *SkillLoader) readSkillMeta(skillPath string) (SkillMeta, error) {
	content, err := os.ReadFile(skillPath)
	if err != nil {
		return SkillMeta{}, err
	}

	var meta SkillMeta
	body, err := frontmatter.Parse(bytes.NewReader(content), &meta)
	if err != nil {
		// 解析失败时 meta 可能已被部分填充，整体丢弃。
		return SkillMeta{}, fmt.Errorf("parse frontmatter: %w", err)
	}
	if meta.Description != "" {
		return meta, nil
	}

	meta.Description = fallbackDescription(string(body))
	return meta, nil
}

// fallbackDescription 提取 Markdown 正文的第一段普通文本作为描述。
// 会跳过标题、代码块、引用、表格、HTML 注释和分隔线等非正文内容。
func fallbackDescription(body string) string {
	var descLines []string
	started := false
	inFence := false

	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)

		// 代码块围栏：描述开始前整块跳过；开始后遇到则结束。
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			if started {
				break
			}
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		if line == "" {
			if started {
				break
			}
			continue
		}

		if isNonProseLine(line) {
			if started {
				break
			}
			continue
		}

		started = true
		descLines = append(descLines, line)
	}

	desc := cleanMarkdown(strings.Join(descLines, " "))
	return truncateRunes(desc, maxFallbackDescLen)
}

// isNonProseLine 判断一行是否属于标题、引用、表格、HTML 注释、分隔线等非正文块。
func isNonProseLine(line string) bool {
	switch {
	case strings.HasPrefix(line, "#"),
		strings.HasPrefix(line, ">"),
		strings.HasPrefix(line, "|"),
		strings.HasPrefix(line, "<!--"),
		strings.HasPrefix(line, "---"),
		strings.HasPrefix(line, "***"),
		strings.HasPrefix(line, "___"):
		return true
	}
	return false
}

// validateName 校验 Skill 名称是否符合规范：小写字母/数字/连字符，长度 <= 64。
func validateName(name string) bool {
	return len(name) <= maxNameLen && reValidName.MatchString(name)
}

// scanResources 递归扫描 Skill 目录下的配套资源文件（如 scripts/、references/ 等），
// 自动排除 SKILL.md、隐藏文件/目录及 node_modules，返回统一以 "/" 分隔的相对路径列表。
// 最多返回 maxResources 项，超出部分被忽略。
func scanResources(skillDir string) []string {
	var resources []string
	_ = filepath.WalkDir(skillDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == skillDir {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || (filepath.Dir(path) == skillDir && name == skillFileName) {
			return nil
		}
		if rel, err := filepath.Rel(skillDir, path); err == nil {
			resources = append(resources, filepath.ToSlash(rel))
			if len(resources) >= maxResources {
				slog.Warn("skills: too many resources, list truncated", "dir", skillDir, "max", maxResources)
				return filepath.SkipAll
			}
		}
		return nil
	})
	return resources
}

// cleanMarkdown 清理文本中的图片、链接、行内代码与加粗/斜体标记，避免格式符号污染摘要描述。
// 处理顺序很重要：图片必须先于普通链接，否则会残留开头的 "!"。
func cleanMarkdown(s string) string {
	s = reMdImage.ReplaceAllString(s, "$1")
	s = reMdLink.ReplaceAllString(s, "$1")
	s = reMdInlineCode.ReplaceAllString(s, "$1")
	s = reMdBold.ReplaceAllString(s, "$1$2")
	s = reMdItalic.ReplaceAllString(s, "$1")
	return s
}

// truncateRunes 按 Unicode 字符数（rune）安全截断字符串，总长度（含省略号）不超过 maxLen，
// 防止按字节截断导致中文等多字节字符出现乱码。
func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	const ellipsis = "..."
	if maxLen <= len(ellipsis) {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-len(ellipsis)]) + ellipsis
}

// LoadSkill 根据 Skill 名称加载完整的元数据与 Markdown 正文。
// 通过扫描反查真实目录路径，兼容 YAML 中 name 字段与文件夹名不一致的情况。
// 定位阶段不遍历资源目录，仅对命中的 Skill 扫描一次资源。
func (l *SkillLoader) LoadSkill(name string) (*SkillContent, error) {
	if name == "" {
		return nil, fmt.Errorf("skill name cannot be empty")
	}

	for _, info := range l.discover(false) {
		if info.Name != name {
			continue
		}
		data, err := os.ReadFile(filepath.Join(info.Path, skillFileName))
		if err != nil {
			return nil, fmt.Errorf("read skill %q: %w", name, err)
		}
		info.Resources = scanResources(info.Path)
		return &SkillContent{
			SkillInfo: info,
			Content:   extractContent(data),
		}, nil
	}

	return nil, fmt.Errorf("skill %q not found", name)
}

// extractContent 剥离 SKILL.md 顶部的 YAML Frontmatter，仅返回纯 Markdown 正文。
// 若解析失败，则回退返回原始文本内容。
func extractContent(content []byte) string {
	var ignore any
	body, err := frontmatter.Parse(bytes.NewReader(content), &ignore)
	if err == nil {
		return string(body)
	}
	return string(content)
}

// LoadSkillsSummary 将所有可用 Skill 的精简信息（name + description）及选择指令
// 序列化为 JSON 字符串，便于直接注入大模型的系统提示词或工具上下文。
// 模型选定 Skill 后，再通过 LoadSkill 按需获取完整内容与资源清单。
func (l *SkillLoader) LoadSkillsSummary() string {
	infos := l.discover(false)
	if len(infos) == 0 {
		return ""
	}

	items := make([]SkillSummary, 0, len(infos))
	for _, info := range infos {
		items = append(items, SkillSummary{Name: info.Name, Description: info.Description})
	}

	instruction := l.instruction
	if instruction == "" {
		instruction = defaultInstruction
	}

	summary := struct {
		Skills      []SkillSummary `json:"skills"`
		Instruction string         `json:"instruction"`
	}{
		Skills:      items,
		Instruction: instruction,
	}

	data, err := json.Marshal(summary)
	if err != nil {
		slog.Error("skills: marshal summary failed", "err", err)
		return ""
	}
	return string(data)
}
