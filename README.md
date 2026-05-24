# TODO/FIXME 注释分析工具

一个使用 Go 标准库编写的命令行工具，用于扫描和分析项目中的 TODO/FIXME/HACK/NOTE 注释。

## 功能特性

- 支持多种注释格式：`//`、`#`、`/* */`、`--`
- 智能提取注释中的信息：
  - **类型**：TODO、FIXME、HACK、NOTE
  - **负责人**：如 `TODO(张三):` 中的「张三」
  - **优先级**：`[HIGH]`、`[MEDIUM]`、`[LOW]` 标记
  - **截止日期**：`[2024-03-01]` 格式
- 支持按负责人、优先级、截止日期过滤
- 按文件显示 TODO 分布
- 已过期的截止日期标记为红色（ANSI 颜色）
- 统计功能：各类型数量、各负责人数量、已过期数量
- 支持 JSON 格式输出
- 支持排除指定目录

## 关于负责人名称的重要说明

**负责人名称区分大小写且不做归一化处理。**

例如：
- `TODO(zhangsan):` 和 `TODO(ZhangSan):` 会被识别为两个不同的负责人
- `TODO(张三):` 和 `TODO(張三):` 会被识别为两个不同的负责人
- `TODO(lisi):` 和 `TODO(li_si):` 会被识别为两个不同的负责人

### 建议

为了确保统计的准确性，建议团队统一使用固定格式的负责人名称，例如：

- 使用英文小写用户名：`TODO(zhangsan):`、`TODO(lisi):`
- 避免使用中文全称或多种拼写变体
- 在团队内约定统一的命名规范

### 过滤时的注意事项

使用 `--assignee` 参数过滤时，也需要区分大小写：

```bash
# 正确：匹配 TODO(zhangsan):
go run main.go --src ./myproject --assignee zhangsan

# 错误：无法匹配 TODO(zhangsan):
go run main.go --src ./myproject --assignee ZhangSan
```

## 使用方法

### 基本用法

```bash
go run main.go --src ./myproject
```

### JSON 格式输出

```bash
go run main.go --src ./myproject --format json
```

### 按负责人过滤

```bash
go run main.go --src ./myproject --assignee zhangsan
```

### 按优先级过滤

```bash
go run main.go --src ./myproject --priority HIGH
```

### 按截止日期过滤

显示截止日期早于或等于指定日期的项：

```bash
go run main.go --src ./myproject --deadline 2025-12-31
```

### 排除目录

```bash
go run main.go --src ./myproject --exclude subdir,test,docs
```

默认排除的目录：`.git`、`node_modules`、`vendor`、`dist`、`build`

### 组合使用

```bash
go run main.go --src ./myproject --assignee zhangsan --priority HIGH --format json
```

## 支持的注释格式示例

### Go/Java/C++ 风格

```go
// TODO(zhangsan): 修复这个bug [HIGH] [2024-03-01]
// FIXME(lisi): 优化性能问题 [MEDIUM] [2026-12-31]
// HACK(wangwu): 临时绕过认证 [LOW]
// NOTE: 重要的设计决策

/*
 * TODO(qianqi): 重构这个函数
 * FIXME: 修复内存泄漏 [2023-01-01]
 */
```

### Python/Ruby/Shell 风格

```python
# TODO(zhangsan): 实现这个函数 [MEDIUM] [2026-01-15]
# FIXME: 修复溢出问题 [HIGH] [2025-11-20]
```

### SQL 风格

```sql
-- TODO(wangwu): 添加索引优化查询 [HIGH] [2026-06-01]
-- FIXME: 修复外键约束 [MEDIUM]
```

## 过期判断规则

- 使用当前日期的零点作为判断基准：`time.Now().Truncate(24 * time.Hour)`
- 只有截止日期**早于**当天零点的才标记为过期
- 当天截止的不算过期
- 例如：今天是 2026-05-24，截止日期为 2026-05-24 的项不算过期，2026-05-23 的才算过期

## 统计信息

报告包含以下统计数据：

- 总计 TODO/FIXME/HACK/NOTE 数量
- 按类型统计的数量
- 按负责人统计的数量
- 已过期的数量
- 每个文件的 TODO 分布及行号

## 命令行参数

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `--src` | 要扫描的源目录 | `.` |
| `--format` | 输出格式：`text` 或 `json` | `text` |
| `--exclude` | 要排除的目录，多个用逗号分隔 | `.git,node_modules,vendor,dist,build` |
| `--assignee` | 按负责人过滤（区分大小写） | - |
| `--priority` | 按优先级过滤：`HIGH`/`MEDIUM`/`LOW` | - |
| `--deadline` | 按截止日期过滤（YYYY-MM-DD），只显示早于或等于该日期的 | - |

## 示例输出

### 文本格式

```
=== TODO/FIXME 分析报告 ===
统计日期: 2026-05-24

--- 统计信息 ---
总计: 15
已过期: 5

按类型:
  FIXME: 4
  HACK: 2
  NOTE: 3
  TODO: 6

按负责人:
  zhangsan: 2
  lisi: 2
  wangwu: 2

--- 文件分布 ---
  main.go: 8 处 (行: [5 6 7 8 10 11 14 15])

--- 详细列表 ---

main.go
  第   5行 | TODO   | @zhangsan | [HIGH] | 2024-03-01 | 修复这个bug
  第   6行 | FIXME  | @lisi     | [MEDIUM] | 2026-12-31 | 优化性能问题
```

过期的日期会显示为红色。

### JSON 格式

```json
{
  "items": [
    {
      "type": "TODO",
      "assignee": "zhangsan",
      "priority": "HIGH",
      "deadline": "2024-03-01",
      "expired": true,
      "message": "修复这个bug",
      "file": "main.go",
      "line": 5,
      "comment": "// TODO(zhangsan): 修复这个bug [HIGH] [2024-03-01]"
    }
  ],
  "statistics": {
    "total": 15,
    "by_type": {
      "FIXME": 4,
      "TODO": 6
    },
    "by_assignee": {
      "zhangsan": 2
    },
    "expired": 5
  },
  "file_distribution": {
    "main.go": [5, 6, 7, 8, 10, 11, 14, 15]
  },
  "today": "2026-05-24"
}
```

## 仅使用标准库

本工具不依赖任何第三方包，仅使用 Go 标准库：

- `bufio` - 缓冲读取
- `encoding/json` - JSON 序列化
- `flag` - 命令行参数解析
- `fmt` - 格式化输出
- `io/fs` - 文件系统操作
- `os` - 系统操作
- `path/filepath` - 文件路径操作
- `regexp` - 正则表达式
- `sort` - 排序
- `strings` - 字符串操作
- `time` - 时间处理
