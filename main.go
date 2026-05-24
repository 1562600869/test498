package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	ANSIReset  = "\033[0m"
	ANSIRed    = "\033[31m"
	ANSIGreen  = "\033[32m"
	ANSIYellow = "\033[33m"
	ANSIBlue   = "\033[34m"
)

type TodoItem struct {
	Type       string    `json:"type"`
	Assignee   string    `json:"assignee,omitempty"`
	Priority   string    `json:"priority,omitempty"`
	Deadline   string    `json:"deadline,omitempty"`
	Expired    bool      `json:"expired"`
	Message    string    `json:"message"`
	File       string    `json:"file"`
	Line       int       `json:"line"`
	Comment    string    `json:"comment"`
	RawComment string    `json:"-"`
}

type Statistics struct {
	Total      int            `json:"total"`
	ByType     map[string]int `json:"by_type"`
	ByAssignee map[string]int `json:"by_assignee"`
	Expired    int            `json:"expired"`
}

type Report struct {
	Items      []TodoItem          `json:"items"`
	Stats      Statistics          `json:"statistics"`
	FileDist   map[string][]int    `json:"file_distribution"`
	Today      string              `json:"today"`
}

var (
	typeRegex     = regexp.MustCompile(`(?i)\b(TODO|FIXME|HACK|NOTE)\b`)
	assigneeRegex = regexp.MustCompile(`\(([^)]+)\)`)
	priorityRegex = regexp.MustCompile(`\[(HIGH|MEDIUM|LOW)\]`)
	deadlineRegex = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2})\]`)
	commentStyles = []string{"//", "#", "/*", "--"}
)

func main() {
	srcDir := flag.String("src", ".", "要扫描的源目录")
	format := flag.String("format", "text", "输出格式: text 或 json")
	excludeDirs := flag.String("exclude", "", "要排除的目录，多个用逗号分隔")
	filterAssignee := flag.String("assignee", "", "按负责人过滤")
	filterPriority := flag.String("priority", "", "按优先级过滤 (HIGH/MEDIUM/LOW)")
	filterDeadline := flag.String("deadline", "", "按截止日期过滤 (YYYY-MM-DD)，只显示早于该日期的")
	flag.Parse()

	if *srcDir == "" {
		fmt.Fprintln(os.Stderr, "错误: 必须指定 --src 参数")
		flag.Usage()
		os.Exit(1)
	}

	absSrcDir, err := filepath.Abs(*srcDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: 无法获取绝对路径: %v\n", err)
		os.Exit(1)
	}

	excludeList := parseExcludeDirs(*excludeDirs)

	today := time.Now().Truncate(24 * time.Hour)

	var allItems []TodoItem

	err = filepath.WalkDir(absSrcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			dirName := filepath.Base(path)
			for _, excl := range excludeList {
				if dirName == excl {
					return fs.SkipDir
				}
			}
			return nil
		}

		if !isCodeFile(path) {
			return nil
		}

		items, err := parseFile(path, absSrcDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "警告: 解析文件 %s 失败: %v\n", path, err)
			return nil
		}

		allItems = append(allItems, items...)
		return nil
	})

	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: 遍历目录失败: %v\n", err)
		os.Exit(1)
	}

	allItems = filterItems(allItems, *filterAssignee, *filterPriority, *filterDeadline, today)

	for i := range allItems {
		allItems[i] = checkExpired(allItems[i], today)
	}

	report := buildReport(allItems, today)

	if *format == "json" {
		outputJSON(report)
	} else {
		outputText(report)
	}
}

func parseExcludeDirs(excludeStr string) []string {
	if excludeStr == "" {
		return []string{".git", "node_modules", "vendor", "dist", "build"}
	}
	parts := strings.Split(excludeStr, ",")
	result := []string{".git", "node_modules", "vendor", "dist", "build"}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func isCodeFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	codeExts := map[string]bool{
		".go": true, ".js": true, ".ts": true, ".jsx": true, ".tsx": true,
		".py": true, ".java": true, ".c": true, ".cpp": true, ".h": true,
		".cs": true, ".rb": true, ".php": true, ".rs": true, ".swift": true,
		".kt": true, ".scala": true, ".sh": true, ".bash": true, ".zsh": true,
		".sql": true, ".html": true, ".css": true, ".scss": true, ".less": true,
		".vue": true, ".svelte": true, ".lua": true, ".pl": true, ".r": true,
		".m": true, ".mm": true, ".ex": true, ".exs": true, ".erl": true,
		".hs": true, ".clj": true, ".dart": true, ".groovy": true, ".xml": true,
		".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".md": true,
	}
	return codeExts[ext]
}

func parseFile(path, srcDir string) ([]TodoItem, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	relPath, err := filepath.Rel(srcDir, path)
	if err != nil {
		relPath = path
	}

	var items []TodoItem
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	inBlockComment := false
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		if inBlockComment {
			if strings.Contains(line, "*/") {
				inBlockComment = false
			}
			item := parseLine(line, relPath, lineNum, true)
			if item != nil {
				items = append(items, *item)
			}
			continue
		}

		if strings.Contains(line, "/*") && !strings.Contains(line, "*/") {
			inBlockComment = true
		}

		item := parseLine(line, relPath, lineNum, false)
		if item != nil {
			items = append(items, *item)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func parseLine(line, filePath string, lineNum int, inBlockComment bool) *TodoItem {
	line = strings.TrimSpace(line)

	isComment := inBlockComment
	if !isComment {
		for _, style := range commentStyles {
			if strings.HasPrefix(line, style) {
				isComment = true
				break
			}
			if strings.Contains(line, " "+style) || strings.Contains(line, "\t"+style) {
				isComment = true
				break
			}
		}
	}

	if inBlockComment {
		if idx := strings.Index(line, "*/"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimLeft(line, " \t*")
		line = strings.TrimSpace(line)
	}

	if style := strings.Index(line, "//"); style >= 0 {
		line = line[style:]
		isComment = true
	} else if style := strings.Index(line, "#"); style >= 0 {
		line = line[style:]
		isComment = true
	} else if style := strings.Index(line, "--"); style >= 0 {
		line = line[style:]
		isComment = true
	} else if style := strings.Index(line, "/*"); style >= 0 {
		line = line[style:]
		line = strings.TrimSuffix(line, "*/")
		isComment = true
	}

	if !isComment {
		return nil
	}

	typeLoc := typeRegex.FindStringIndex(line)
	if typeLoc == nil {
		return nil
	}

	typeMatch := typeRegex.FindStringSubmatch(line)
	todoType := strings.ToUpper(typeMatch[1])
	rawComment := line

	item := &TodoItem{
		Type:       todoType,
		File:       filePath,
		Line:       lineNum,
		Comment:    strings.TrimSpace(line),
		RawComment: rawComment,
	}

	afterType := line[typeLoc[1]:]

	if assigneeMatch := assigneeRegex.FindStringSubmatch(afterType); assigneeMatch != nil {
		item.Assignee = strings.TrimSpace(assigneeMatch[1])
		afterType = strings.Replace(afterType, assigneeMatch[0], "", 1)
	}

	if priorityMatch := priorityRegex.FindStringSubmatch(afterType); priorityMatch != nil {
		item.Priority = strings.ToUpper(priorityMatch[1])
		afterType = strings.Replace(afterType, priorityMatch[0], "", 1)
	}

	if deadlineMatch := deadlineRegex.FindStringSubmatch(afterType); deadlineMatch != nil {
		item.Deadline = deadlineMatch[1]
		afterType = strings.Replace(afterType, deadlineMatch[0], "", 1)
	}

	afterType = strings.TrimSpace(afterType)
	afterType = strings.TrimPrefix(afterType, ":")
	afterType = strings.TrimSpace(afterType)
	item.Message = afterType

	return item
}

func checkExpired(item TodoItem, today time.Time) TodoItem {
	if item.Deadline == "" {
		return item
	}
	deadline, err := time.Parse("2006-01-02", item.Deadline)
	if err != nil {
		return item
	}
	item.Expired = deadline.Before(today)
	return item
}

func filterItems(items []TodoItem, assignee, priority, deadline string, today time.Time) []TodoItem {
	var result []TodoItem

	var filterDeadlineTime time.Time
	var hasDeadlineFilter bool
	if deadline != "" {
		t, err := time.Parse("2006-01-02", deadline)
		if err == nil {
			filterDeadlineTime = t
			hasDeadlineFilter = true
		}
	}

	for _, item := range items {
		if assignee != "" && item.Assignee != assignee {
			continue
		}
		if priority != "" && !strings.EqualFold(item.Priority, priority) {
			continue
		}
		if hasDeadlineFilter {
			if item.Deadline == "" {
				continue
			}
			d, err := time.Parse("2006-01-02", item.Deadline)
			if err != nil {
				continue
			}
			if !d.Before(filterDeadlineTime) && !d.Equal(filterDeadlineTime) {
				continue
			}
		}
		result = append(result, item)
	}

	return result
}

func buildReport(items []TodoItem, today time.Time) Report {
	stats := Statistics{
		Total:      len(items),
		ByType:     make(map[string]int),
		ByAssignee: make(map[string]int),
	}

	fileDist := make(map[string][]int)

	for _, item := range items {
		stats.ByType[item.Type]++
		if item.Assignee != "" {
			stats.ByAssignee[item.Assignee]++
		}
		if item.Expired {
			stats.Expired++
		}
		fileDist[item.File] = append(fileDist[item.File], item.Line)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].File != items[j].File {
			return items[i].File < items[j].File
		}
		return items[i].Line < items[j].Line
	})

	return Report{
		Items:    items,
		Stats:    stats,
		FileDist: fileDist,
		Today:    today.Format("2006-01-02"),
	}
}

func outputText(report Report) {
	fmt.Printf("%s=== TODO/FIXME 分析报告 ===%s\n", ANSIBlue, ANSIReset)
	fmt.Printf("统计日期: %s\n\n", report.Today)

	fmt.Printf("%s--- 统计信息 ---%s\n", ANSIGreen, ANSIReset)
	fmt.Printf("总计: %d\n", report.Stats.Total)
	fmt.Printf("已过期: ")
	if report.Stats.Expired > 0 {
		fmt.Printf("%s%d%s\n", ANSIRed, report.Stats.Expired, ANSIReset)
	} else {
		fmt.Printf("0\n")
	}

	fmt.Println("\n按类型:")
	types := make([]string, 0, len(report.Stats.ByType))
	for t := range report.Stats.ByType {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		fmt.Printf("  %s: %d\n", t, report.Stats.ByType[t])
	}

	if len(report.Stats.ByAssignee) > 0 {
		fmt.Println("\n按负责人:")
		assignees := make([]string, 0, len(report.Stats.ByAssignee))
		for a := range report.Stats.ByAssignee {
			assignees = append(assignees, a)
		}
		sort.Strings(assignees)
		for _, a := range assignees {
			fmt.Printf("  %s: %d\n", a, report.Stats.ByAssignee[a])
		}
	}

	fmt.Printf("\n%s--- 文件分布 ---%s\n", ANSIGreen, ANSIReset)
	files := make([]string, 0, len(report.FileDist))
	for f := range report.FileDist {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		lines := report.FileDist[f]
		sort.Ints(lines)
		fmt.Printf("  %s: %d 处 (行: %v)\n", f, len(lines), lines)
	}

	fmt.Printf("\n%s--- 详细列表 ---%s\n", ANSIGreen, ANSIReset)
	if len(report.Items) == 0 {
		fmt.Println("  没有找到匹配的 TODO/FIXME 项")
		return
	}

	currentFile := ""
	for _, item := range report.Items {
		if item.File != currentFile {
			currentFile = item.File
			fmt.Printf("\n%s%s%s\n", ANSIBlue, currentFile, ANSIReset)
		}

		fmt.Printf("  第%4d行 | %-6s", item.Line, item.Type)

		if item.Assignee != "" {
			fmt.Printf(" | @%s", item.Assignee)
		} else {
			fmt.Print(" |     ")
		}

		if item.Priority != "" {
			priorityColor := ANSIYellow
			if item.Priority == "HIGH" {
				priorityColor = ANSIRed
			} else if item.Priority == "LOW" {
				priorityColor = ANSIGreen
			}
			fmt.Printf(" | %s[%s]%s", priorityColor, item.Priority, ANSIReset)
		} else {
			fmt.Print(" |        ")
		}

		if item.Deadline != "" {
			if item.Expired {
				fmt.Printf(" | %s%s%s", ANSIRed, item.Deadline, ANSIReset)
			} else {
				fmt.Printf(" | %s", item.Deadline)
			}
		} else {
			fmt.Print(" |           ")
		}

		if item.Message != "" {
			fmt.Printf(" | %s", item.Message)
		}
		fmt.Println()
	}
}

func outputJSON(report Report) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: JSON 序列化失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}
