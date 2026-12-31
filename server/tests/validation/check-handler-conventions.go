// Command check-handler-conventions 校验全仓 Go 上下文键常量化、Handler 参数/分页公共封装与路由信任边界约定。
//go:build ignore

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var skippedConventionDirs = map[string]bool{
	"ent":    true,
	"tests":  true,
	"vendor": true,
	"bin":    true,
	"build":  true,
	".git":   true,
}

var ginContextKeyMethods = map[string]bool{
	"Set":            true,
	"Get":            true,
	"MustGet":        true,
	"GetString":      true,
	"GetBool":        true,
	"GetInt":         true,
	"GetInt64":       true,
	"GetUint":        true,
	"GetUint64":      true,
	"GetFloat64":     true,
	"GetTime":        true,
	"GetDuration":    true,
	"GetStringSlice": true,
	"GetStringMap":   true,
}

var adminUnAuditedWriteWhitelist = map[string]bool{
	"/auth/login":  true,
	"/auth/logout": true,
	"/batch/query": true,
}

func main() {
	var violations []string

	err := filepath.WalkDir(".", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() != "." && skippedConventionDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		base := filepath.Base(path)
		if filepath.Ext(base) != ".go" || strings.HasSuffix(base, "_test.go") || base == "wire_gen.go" {
			return nil
		}

		slashPath := filepath.ToSlash(path)
		fileSet := token.NewFileSet()
		file, parseErr := parser.ParseFile(fileSet, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}

		violations = append(violations, inspectFileScopes(fileSet, file, slashPath, isHandlerV1File(slashPath))...)
		if isServiceRouterFile(slashPath, "services/admin/api") {
			violations = append(violations, inspectAdminRouterWriteAudit(fileSet, file, slashPath)...)
		}
		if isServiceRouterFile(slashPath, "services/api/api") {
			violations = append(violations, inspectAPIRouterAuthGrouping(fileSet, file, slashPath)...)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描文件失败: %v\n", err)
		os.Exit(1)
	}

	if len(violations) > 0 {
		sort.Strings(violations)
		fmt.Fprintf(os.Stderr, "Go 上下文常量化、Handler 公共封装与路由边界门禁未通过（共 %d 项）：\n", len(violations))
		for _, item := range violations {
			fmt.Fprintf(os.Stderr, "  - %s\n", item)
		}
		os.Exit(1)
	}
	fmt.Println("Go 上下文常量化、Handler 公共封装与路由边界校验通过。")
}

func isHandlerV1File(slashPath string) bool {
	return strings.HasPrefix(slashPath, "services/") && strings.Contains(slashPath, "/api/v1/")
}

// isServiceRouterFile 判断文件是否为指定服务 api 目录下的 router*.go 路由注册文件。
func isServiceRouterFile(slashPath, targetDir string) bool {
	clean := strings.TrimPrefix(filepath.ToSlash(slashPath), "./")
	base := filepath.Base(clean)
	return filepath.ToSlash(filepath.Dir(clean)) == targetDir &&
		strings.HasPrefix(base, "router") &&
		strings.HasSuffix(base, ".go")
}

func inspectFileScopes(fset *token.FileSet, file *ast.File, slashPath string, checkHandlerBind bool) []string {
	var violations []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		scope := applyFuncParams(nil, fn.Type)
		walkBlockWithGinScope(fset, fn.Body, scope, slashPath, checkHandlerBind, &violations)
	}
	return violations
}

func walkBlockWithGinScope(
	fset *token.FileSet,
	root ast.Node,
	ginVars map[string]bool,
	slashPath string,
	checkHandlerBind bool,
	violations *[]string,
) {
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if lit, isLit := n.(*ast.FuncLit); isLit {
			if lit.Body != nil {
				childScope := applyFuncParams(ginVars, lit.Type)
				walkBlockWithGinScope(fset, lit.Body, childScope, slashPath, checkHandlerBind, violations)
			}
			return false
		}

		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		sel, isSel := call.Fun.(*ast.SelectorExpr)
		if !isSel {
			return true
		}
		ident, isIdent := sel.X.(*ast.Ident)
		if !isIdent {
			return true
		}

		if ident.Name == "context" && sel.Sel.Name == "WithValue" && len(call.Args) >= 2 {
			if lit, isStr := stringLiteral(call.Args[1]); isStr {
				line := fset.Position(call.Pos()).Line
				*violations = append(*violations, fmt.Sprintf("%s:%d: 禁止在 context.WithValue 中使用裸字符串键 %s，请定义包私有结构体或自定义 key 类型（如 type xxxCtxKey struct{}）", slashPath, line, lit))
			}
		}

		if !ginVars[ident.Name] || len(call.Args) < 1 {
			return true
		}
		rawLit, isStr := stringLiteral(call.Args[0])
		if !isStr {
			return true
		}
		line := fset.Position(call.Pos()).Line

		if ginContextKeyMethods[sel.Sel.Name] {
			*violations = append(*violations, fmt.Sprintf("%s:%d: 禁止在 gin.Context.%s 中手写字符串上下文键 %s，请收敛为跨包唯一 const 常量", slashPath, line, sel.Sel.Name, rawLit))
		}

		if checkHandlerBind {
			unquoted := strings.Trim(rawLit, `"`)
			if sel.Sel.Name == "Param" && unquoted == "id" {
				*violations = append(*violations, fmt.Sprintf("%s:%d: Handler 禁止直接调用 %s.Param(\"id\")，请统一使用 httpx.ParsePathID 或 httpx.RequirePositivePathID", slashPath, line, ident.Name))
			}
			if (sel.Sel.Name == "Query" || sel.Sel.Name == "DefaultQuery") && (unquoted == "page" || unquoted == "pageSize") {
				*violations = append(*violations, fmt.Sprintf("%s:%d: Handler 禁止手写解析分页参数 %q，请统一使用 httpx.ParsePage（内置 pageSize<=100 截断）", slashPath, line, unquoted))
			}
		}
		return true
	})
}

func applyFuncParams(parent map[string]bool, ft *ast.FuncType) map[string]bool {
	next := make(map[string]bool, len(parent))
	for k, v := range parent {
		next[k] = v
	}
	if ft == nil || ft.Params == nil {
		return next
	}
	for _, field := range ft.Params.List {
		isGin := isGinContextStar(field.Type)
		for _, name := range field.Names {
			if isGin {
				next[name.Name] = true
			} else {
				delete(next, name.Name)
			}
		}
	}
	return next
}

func inspectAdminRouterWriteAudit(fset *token.FileSet, file *ast.File, slashPath string) []string {
	var violations []string
	writeMethods := map[string]bool{"POST": true, "PATCH": true, "DELETE": true, "PUT": true}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || strings.HasPrefix(fn.Name.Name, "registerPublic") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, isCall := n.(*ast.CallExpr)
			if !isCall {
				return true
			}
			sel, isSel := call.Fun.(*ast.SelectorExpr)
			if !isSel || !writeMethods[sel.Sel.Name] || len(call.Args) < 2 {
				return true
			}
			rawPath, isStr := stringLiteral(call.Args[0])
			if !isStr {
				return true
			}
			routePath := strings.Trim(rawPath, `"`)
			if adminUnAuditedWriteWhitelist[routePath] {
				return true
			}
			if !callUsesAuditAuth(call) {
				line := fset.Position(call.Pos()).Line
				violations = append(violations, fmt.Sprintf("%s:%d: 管理端写路由 %s %s 必须通过 middlewares.auditAuth(...) 统一声明权限码与操作审计", slashPath, line, sel.Sel.Name, routePath))
			}
			return true
		})
	}
	return violations
}

func inspectAPIRouterAuthGrouping(fset *token.FileSet, file *ast.File, slashPath string) []string {
	var violations []string
	httpMethods := map[string]bool{"GET": true, "POST": true, "PATCH": true, "DELETE": true, "PUT": true}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "register") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, isCall := n.(*ast.CallExpr)
			if !isCall {
				return true
			}
			sel, isSel := call.Fun.(*ast.SelectorExpr)
			if !isSel || !httpMethods[sel.Sel.Name] {
				return true
			}
			for _, arg := range call.Args[1:] {
				if exprMentionsRequireAuth(arg) {
					line := fset.Position(call.Pos()).Line
					violations = append(violations, fmt.Sprintf("%s:%d: API 路由禁止在单条路由上挂载 RequireUserAuth/requireAuth，请按信任边界放入 registerRequiredAuthRoutes 分组", slashPath, line))
				}
			}
			return true
		})
	}
	return violations
}

func callUsesAuditAuth(call *ast.CallExpr) bool {
	if call.Ellipsis == token.NoPos || len(call.Args) != 2 {
		return false
	}
	inner, ok := call.Args[1].(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := inner.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "auditAuth"
}

func exprMentionsRequireAuth(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			lower := strings.ToLower(ident.Name)
			if lower == "requireauth" || lower == "requireuserauth" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func isGinContextStar(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Context" {
		return false
	}
	pkgIdent, ok := sel.X.(*ast.Ident)
	return ok && pkgIdent.Name == "gin"
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	return lit.Value, true
}
