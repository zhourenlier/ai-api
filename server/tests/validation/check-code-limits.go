// Command check-code-limits 校验全仓库手写 Go 代码的文件行数、函数行数、参数个数、控制流嵌套深度与模块内聚红线。
//go:build ignore

package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxGoFileLines   = 700
	maxGoFuncLines   = 120
	maxGoFuncParams  = 6
	maxGoCtorParams  = 12
	maxGoControlNest = 4
	maxGoFilesPerDir = 20
)

var skippedDirs = map[string]bool{
	"ent":    true,
	"tests":  true,
	"vendor": true,
	"bin":    true,
	"build":  true,
	".git":   true,
}

var forbiddenFileNames = map[string]bool{
	"utils.go":        true,
	"helpers.go":      true,
	"misc.go":         true,
	"common_utils.go": true,
}

func main() {
	var violations []string
	dirCounts := map[string]int{}

	err := filepath.WalkDir(".", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() != "." && skippedDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		base := filepath.Base(path)
		if filepath.Ext(base) != ".go" || strings.HasSuffix(base, "_test.go") || base == "wire_gen.go" {
			return nil
		}

		slashPath := filepath.ToSlash(path)
		dir := filepath.ToSlash(filepath.Dir(path))
		dirCounts[dir]++

		if forbiddenFileNames[strings.ToLower(base)] {
			violations = append(violations, fmt.Sprintf("%s: 禁止使用万能杂物桶文件名 %s，请按职责命名", slashPath, base))
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		lineCount := countLines(raw)
		if lineCount > maxGoFileLines {
			violations = append(violations, fmt.Sprintf("%s: 文件行数 %d 超过上限 %d", slashPath, lineCount, maxGoFileLines))
		}

		fileSet := token.NewFileSet()
		file, parseErr := parser.ParseFile(fileSet, path, raw, 0)
		if parseErr != nil {
			return parseErr
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			startLine := fileSet.Position(fn.Pos()).Line
			endLine := fileSet.Position(fn.End()).Line
			fnLines := endLine - startLine + 1
			if !isDeclarativeRouterFile(slashPath) && fnLines > maxGoFuncLines {
				violations = append(violations, fmt.Sprintf("%s:%d %s: 函数行数 %d 超过上限 %d", slashPath, startLine, fn.Name.Name, fnLines, maxGoFuncLines))
			}

			params := countParams(fn.Type.Params)
			limit := maxGoFuncParams
			if isConstructorOrProvider(fn.Name.Name) {
				limit = maxGoCtorParams
			}
			if params > limit {
				violations = append(violations, fmt.Sprintf("%s:%d %s: 参数个数 %d 超过上限 %d（请封装为 Input/Request 结构体）", slashPath, startLine, fn.Name.Name, params, limit))
			}

			if fn.Body != nil {
				depth := maxControlDepth(fn.Body, 0)
				if depth > maxGoControlNest {
					violations = append(violations, fmt.Sprintf("%s:%d %s: 控制流嵌套深度 %d 超过上限 %d（请用卫语句或子函数展平）", slashPath, startLine, fn.Name.Name, depth, maxGoControlNest))
				}
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for dir, count := range dirCounts {
		if shouldEnforceDirFileLimit(dir) && count > maxGoFilesPerDir {
			violations = append(violations, fmt.Sprintf("%s: 单目录手写 Go 文件数 %d 超过上限 %d", dir, count, maxGoFilesPerDir))
		}
	}

	sort.Strings(violations)
	if len(violations) > 0 {
		fmt.Fprintf(os.Stderr, "Go 代码规模与复杂度门禁未通过:\n%s\n", strings.Join(violations, "\n"))
		os.Exit(1)
	}
	fmt.Println("Go 代码规模与复杂度门禁校验通过。")
}

func countLines(content []byte) int {
	if len(content) == 0 {
		return 0
	}
	n := bytes.Count(content, []byte{'\n'})
	if content[len(content)-1] != '\n' {
		n++
	}
	return n
}

func countParams(list *ast.FieldList) int {
	if list == nil {
		return 0
	}
	total := 0
	for _, field := range list.List {
		if len(field.Names) == 0 {
			total++
		} else {
			total += len(field.Names)
		}
	}
	return total
}

func isConstructorOrProvider(name string) bool {
	return strings.HasPrefix(name, "New") || strings.HasPrefix(name, "provide")
}

// shouldEnforceDirFileLimit 判断给定相对 server/ 的目录是否强制执行单目录 20 个手写 Go 文件上限。
func shouldEnforceDirFileLimit(dir string) bool {
	clean := strings.TrimPrefix(filepath.ToSlash(dir), "./")
	if clean == "pkg" || strings.HasPrefix(clean, "pkg/") {
		return true
	}
	if strings.HasPrefix(clean, "data/default/") || strings.HasPrefix(clean, "data/product/") {
		return true
	}
	for _, service := range []string{"admin", "api", "common"} {
		prefixes := []string{
			"services/" + service + "/api/v1/",
			"services/" + service + "/internal/biz/",
			"services/" + service + "/internal/repository/",
			"services/" + service + "/internal/server/",
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(clean, prefix) {
				return true
			}
		}
	}
	return clean == "services/worker/consumer" ||
		clean == "services/worker/relay" ||
		clean == "services/worker/purge"
}

// isDeclarativeRouterFile 判断路径是否为 HTTP 服务声明式路由注册文件（router*.go），用于豁免单函数行数限制。
func isDeclarativeRouterFile(slashPath string) bool {
	clean := strings.TrimPrefix(filepath.ToSlash(slashPath), "./")
	dir := filepath.ToSlash(filepath.Dir(clean))
	base := filepath.Base(clean)
	if dir != "services/admin/api" && dir != "services/api/api" && dir != "services/common/api" {
		return false
	}
	return strings.HasPrefix(base, "router") && strings.HasSuffix(base, ".go")
}

func maxControlDepth(node ast.Node, current int) int {
	if node == nil {
		return current
	}
	maxDepth := current
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil || n == node {
			return true
		}
		switch stmt := n.(type) {
		case *ast.IfStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			// else if 链条与当前 if 保持同一嵌套层级，避免误报。
			if elseIf, ok := stmt.Else.(*ast.IfStmt); ok {
				if d := maxControlDepthElseIf(elseIf, next); d > maxDepth {
					maxDepth = d
				}
			} else if stmt.Else != nil {
				if d := maxControlDepth(stmt.Else, next); d > maxDepth {
					maxDepth = d
				}
			}
			return false
		case *ast.ForStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.RangeStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.SwitchStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.TypeSwitchStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.SelectStmt:
			next := current + 1
			if next > maxDepth {
				maxDepth = next
			}
			if d := maxControlDepth(stmt.Body, next); d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.FuncLit:
			// 匿名函数体从 0 重新计算局部控制流嵌套，避免回调导致虚假叠加。
			if d := maxControlDepth(stmt.Body, 0); d > maxDepth {
				maxDepth = d
			}
			return false
		}
		return true
	})
	return maxDepth
}

func maxControlDepthElseIf(stmt *ast.IfStmt, level int) int {
	maxDepth := level
	if d := maxControlDepth(stmt.Body, level); d > maxDepth {
		maxDepth = d
	}
	if nextElseIf, ok := stmt.Else.(*ast.IfStmt); ok {
		if d := maxControlDepthElseIf(nextElseIf, level); d > maxDepth {
			maxDepth = d
		}
	} else if stmt.Else != nil {
		if d := maxControlDepth(stmt.Else, level); d > maxDepth {
			maxDepth = d
		}
	}
	return maxDepth
}
