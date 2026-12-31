//go:build ignore

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var ginPathParamPattern = regexp.MustCompile(`:([A-Za-z][A-Za-z0-9_]*)`)

type operation struct {
	OperationID string              `yaml:"operationId"`
	Permission  string              `yaml:"x-permission"`
	Security    []map[string]any    `yaml:"security"`
	Responses   map[string]response `yaml:"responses"`
}

type response struct {
	Ref     string               `yaml:"$ref"`
	Content map[string]mediaType `yaml:"content"`
}

type mediaType struct {
	Schema map[string]any `yaml:"schema"`
}

type pathItem struct {
	Get    *operation `yaml:"get"`
	Post   *operation `yaml:"post"`
	Patch  *operation `yaml:"patch"`
	Delete *operation `yaml:"delete"`
}

type document struct {
	Paths map[string]pathItem `yaml:"paths"`
}

type route struct {
	Method, Path, Permission string
	Protected                bool
}

func main() {
	routes, err := parseServiceRoutes("services/admin/api")
	if err != nil {
		fail(err)
	}
	userRoutes, err := parseServiceRoutes("services/api/api")
	if err != nil {
		fail(err)
	}
	routes = append(routes, userRoutes...)
	content, err := os.ReadFile("third_party/openapi/openapi.yaml")
	if err != nil {
		fail(err)
	}
	var contract document
	if err = yaml.Unmarshal(content, &contract); err != nil {
		fail(err)
	}
	violations := compare(routes, contract)
	if len(violations) > 0 {
		sort.Strings(violations)
		for _, violation := range violations {
			fmt.Fprintln(os.Stderr, violation)
		}
		os.Exit(1)
	}
	fmt.Println("Gin 路由、鉴权、权限码与 OpenAPI 结构校验通过。")
}

// parseServiceRoutes 按文件名排序扫描并合并服务 api 目录下全部 router*.go（排除 *_test.go）声明的路由。
func parseServiceRoutes(dir string) ([]route, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "router") && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, filepath.ToSlash(filepath.Join(dir, name)))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("%s 目录下未找到 router*.go 路由注册文件", dir)
	}
	var routes []route
	for _, filePath := range files {
		parsed, parseErr := parseRoutes(filePath)
		if parseErr != nil {
			return nil, parseErr
		}
		routes = append(routes, parsed...)
	}
	return routes, nil
}

func parseRoutes(path string) ([]route, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	servicePrefix := resolveServicePrefix(path)
	routes := []route{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		fnName := fn.Name.Name
		fnProtected := isProtectedRouteFunc(fnName)
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			receiver, ok := selector.X.(*ast.Ident)
			if !ok || !contains([]string{"GET", "POST", "PATCH", "DELETE"}, selector.Sel.Name) {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			pathValue, _ := strconv.Unquote(literal.Value)
			pathValue = normalizeRoutePath(receiver.Name, servicePrefix, pathValue)
			protected := fnProtected || receiver.Name == "authenticated" || receiver.Name == "productScoped"
			permission := ""
			hasInlineAuth := false
			for _, argument := range call.Args[1:] {
				if ident, ok := argument.(*ast.Ident); ok && ident.Name == "requireAuth" {
					protected = true
					hasInlineAuth = true
					continue
				}
				if perm := extractPermissionFromExpr(argument); perm != "" {
					permission = perm
					hasInlineAuth = true
				}
			}
			if !fnProtected && hasInlineAuth {
				err = fmt.Errorf("%s: 禁止在非必登函数 %s 中混挂鉴权/权限中间件 (%s %s)，请移入必登路由注册函数", path, fnName, selector.Sel.Name, pathValue)
				return false
			}
			routes = append(routes, route{Method: strings.ToLower(selector.Sel.Name), Path: pathValue, Permission: permission, Protected: protected})
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	return routes, nil
}

func resolveServicePrefix(path string) string {
	normalized := strings.ReplaceAll(path, "\\", "/")
	switch {
	case strings.Contains(normalized, "services/admin/"):
		return "/admin/v1"
	case strings.Contains(normalized, "services/api/"):
		return "/api/v1"
	default:
		return ""
	}
}

// normalizeRoutePath 标准化 Gin 路由路径，支持通用 :param 映射到 {param} 并兼容 /open/v1 前缀路由。
func normalizeRoutePath(receiverName, servicePrefix, rawPath string) string {
	pathValue := rawPath
	isOpenPath := pathValue == "/open/v1" || strings.HasPrefix(pathValue, "/open/v1/")
	if !isOpenPath {
		if receiverName == "open" || receiverName == "openV1" {
			pathValue = "/open/v1" + pathValue
		} else if receiverName != "router" && servicePrefix != "" && !strings.HasPrefix(pathValue, servicePrefix) {
			pathValue = servicePrefix + pathValue
		}
	}
	return ginPathParamPattern.ReplaceAllString(pathValue, "{$1}")
}

func isProtectedRouteFunc(name string) bool {
	return strings.HasPrefix(name, "registerRequiredAuth") ||
		strings.HasPrefix(name, "registerPlatformAuth") ||
		strings.HasPrefix(name, "registerProductScopedAuth")
}

func extractPermissionFromExpr(expr ast.Expr) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		if fn.Name != "authorize" && fn.Name != "auditAuth" {
			return ""
		}
	case *ast.SelectorExpr:
		if fn.Sel.Name != "authorize" && fn.Sel.Name != "Authorize" && fn.Sel.Name != "auditAuth" {
			return ""
		}
	default:
		return ""
	}
	value, ok := call.Args[0].(*ast.BasicLit)
	if !ok || value.Kind != token.STRING {
		return ""
	}
	perm, _ := strconv.Unquote(value.Value)
	return perm
}

func compare(routes []route, contract document) []string {
	violations := []string{}
	seen := make(map[string]bool)
	operationIDs := make(map[string]bool)
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if seen[key] {
			continue
		}
		item, exists := contract.Paths[route.Path]
		if !exists {
			violations = append(violations, "OpenAPI 缺少路由 "+route.Method+" "+route.Path)
			continue
		}
		operation := method(item, route.Method)
		if operation == nil {
			violations = append(violations, "OpenAPI 缺少方法 "+route.Method+" "+route.Path)
			continue
		}
		seen[key] = true
		if operation.OperationID == "" || operationIDs[operation.OperationID] {
			violations = append(violations, key+" operationId 缺失或重复")
		}
		operationIDs[operation.OperationID] = true
		if route.Permission != operation.Permission {
			violations = append(violations, key+" x-permission 与路由不一致")
		}
		if route.Protected != (len(operation.Security) > 0) {
			violations = append(violations, key+" security 与认证边界不一致")
		}
		hasSuccess := false
		for _, code := range []string{"200", "201", "202"} {
			if value, ok := operation.Responses[code]; ok && hasSchema(value) {
				hasSuccess = true
				break
			}
		}
		if !hasSuccess {
			violations = append(violations, key+" 缺少 200/201/202 成功响应 Schema")
		}
		if route.Protected {
			if value, ok := operation.Responses["401"]; !ok || !hasSchema(value) {
				violations = append(violations, key+" 缺少 401 响应 Schema")
			}
		}
		if route.Permission != "" {
			if value, ok := operation.Responses["403"]; !ok || !hasSchema(value) {
				violations = append(violations, key+" 缺少 403 响应 Schema")
			}
		}
		if value, ok := operation.Responses["500"]; !ok || !hasSchema(value) {
			violations = append(violations, key+" 缺少 500 响应 Schema")
		}
		allowedStatuses := map[string]bool{
			"200": true, "201": true, "202": true,
			"400": true, "401": true, "403": true, "404": true, "409": true, "429": true,
			"500": true, "503": true,
		}
		for statusCode, value := range operation.Responses {
			if !allowedStatuses[statusCode] {
				violations = append(violations, key+" 声明了不在允许白名单内的 HTTP 状态码 "+statusCode)
				continue
			}
			if statusCode == "429" && !hasSchema(value) {
				violations = append(violations, key+" 缺少 429 响应 Schema")
			}
		}
	}
	for path, item := range contract.Paths {
		for _, name := range []string{"get", "post", "patch", "delete"} {
			if method(item, name) != nil && !seen[name+" "+path] {
				violations = append(violations, "Gin 缺少 OpenAPI 路由 "+name+" "+path)
			}
		}
	}
	return violations
}

func hasSchema(value response) bool {
	if value.Ref != "" {
		return true
	}
	media, ok := value.Content["application/json"]
	return ok && len(media.Schema) > 0
}

func method(item pathItem, name string) *operation {
	switch name {
	case "get":
		return item.Get
	case "post":
		return item.Post
	case "patch":
		return item.Patch
	case "delete":
		return item.Delete
	default:
		return nil
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
