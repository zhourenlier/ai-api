//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"strings"
)

type listedPackage struct {
	ImportPath string
	Imports    []string
}

func main() {
	violations := checkImports()
	violations = append(violations, checkOperateTransactions()...)
	violations = append(violations, checkTransactionFactory()...)
	if len(violations) > 0 {
		for _, violation := range violations {
			fmt.Fprintln(os.Stderr, violation)
		}
		os.Exit(1)
	}
	fmt.Println("Go 导入图与 Operate 事务边界校验通过。")
}

func checkImports() []string {
	command := exec.Command("go", "list", "-json", "./...")
	output, err := command.StdoutPipe()
	if err != nil {
		return []string{err.Error()}
	}
	command.Stderr = os.Stderr
	if err = command.Start(); err != nil {
		return []string{err.Error()}
	}
	decoder := json.NewDecoder(output)
	violations := []string{}
	for decoder.More() {
		var pkg listedPackage
		if err = decoder.Decode(&pkg); err != nil {
			violations = append(violations, fmt.Sprintf("解析 go list: %v", err))
			break
		}
		for _, imported := range pkg.Imports {
			if forbiddenImport(pkg.ImportPath, imported) {
				violations = append(violations, fmt.Sprintf("非法依赖: %s -> %s", pkg.ImportPath, imported))
			}
		}
	}
	if err = command.Wait(); err != nil {
		violations = append(violations, fmt.Sprintf("go list 失败: %v", err))
	}
	return violations
}

func forbiddenImport(pkg, imported string) bool {
	if pkg == "project.com/tests" || strings.HasPrefix(pkg, "project.com/tests/") || strings.HasSuffix(pkg, "/tests") || strings.Contains(pkg, "/tests/") {
		return false
	}
	if strings.HasPrefix(imported, "github.com/redis/go-redis") && pkg != "project.com/pkg/redisx" {
		return true
	}
	switch {
	case pkg == "project.com/model":
		return strings.HasPrefix(imported, "project.com/") || strings.Contains(imported, ".")
	case strings.HasPrefix(pkg, "project.com/services/worker/consumer/handlers"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.Contains(imported, "/ent") || (strings.HasPrefix(imported, "project.com/services/") && imported != "project.com/services/worker/consumer") || imported == "net/http" || imported == "github.com/gin-gonic/gin"
	case strings.HasPrefix(pkg, "project.com/services/worker/consumer"), strings.HasPrefix(pkg, "project.com/services/worker/relay"), strings.HasPrefix(pkg, "project.com/services/worker/purge"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.Contains(imported, "/ent") || strings.HasPrefix(imported, "project.com/services/") || imported == "net/http" || imported == "github.com/gin-gonic/gin"
	case strings.HasPrefix(pkg, "project.com/services/worker/"):
		return strings.Contains(imported, "/ent") || strings.HasPrefix(imported, "project.com/services/admin") || strings.HasPrefix(imported, "project.com/services/api") || strings.HasPrefix(imported, "project.com/services/common") || imported == "net/http" || imported == "github.com/gin-gonic/gin"
	case strings.HasPrefix(pkg, "project.com/services/admin/api/v1"), strings.HasPrefix(pkg, "project.com/services/api/api/v1"), strings.HasPrefix(pkg, "project.com/services/common/api/v1"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.Contains(imported, "/ent") || strings.Contains(imported, "/internal/repository")
	case strings.HasPrefix(pkg, "project.com/services/admin/internal/biz"), strings.HasPrefix(pkg, "project.com/services/api/internal/biz"), strings.HasPrefix(pkg, "project.com/services/common/internal/biz"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.Contains(imported, "/ent") || imported == "github.com/gin-gonic/gin" || imported == "net/http"
	case strings.HasPrefix(pkg, "project.com/services/admin/internal/server"), strings.HasPrefix(pkg, "project.com/services/api/internal/server"), strings.HasPrefix(pkg, "project.com/services/common/internal/server"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.Contains(imported, "/ent") || strings.Contains(imported, "/internal/repository")
	case strings.HasPrefix(pkg, "project.com/pkg/"):
		return strings.HasPrefix(imported, "project.com/data/") || strings.HasPrefix(imported, "project.com/services/")
	default:
		return false
	}
}

func checkOperateTransactions() []string {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "data/default/operate/admin.go", nil, 0)
	if err != nil {
		return []string{fmt.Sprintf("解析 Operate: %v", err)}
	}
	required := map[string]bool{"CreateGroup": false, "UpdateGroup": false, "EnsureRootGroup": false, "BootstrapRoot": false, "PurgeLogs": false}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}
		if _, tracked := required[function.Name.Name]; !tracked {
			continue
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok && selector.Sel.Name == "WithTransactionProviders" {
				if receiver, ok := selector.X.(*ast.SelectorExpr); ok && receiver.Sel.Name == "data" {
					if owner, ok := receiver.X.(*ast.Ident); ok && owner.Name == "p" {
						required[function.Name.Name] = true
					}
				}
			}
			return true
		})
	}
	violations := []string{}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "WithTransactionProviders" {
			return true
		}
		if len(call.Args) != 2 {
			violations = append(violations, "事务集合必须在回调内使用")
			return true
		}
		callback, ok := call.Args[1].(*ast.FuncLit)
		if !ok {
			violations = append(violations, "事务必须提供显式作用域回调")
			return true
		}
		ast.Inspect(callback.Body, func(inner ast.Node) bool {
			access, ok := inner.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if owner, ok := access.X.(*ast.Ident); ok && (owner.Name == "p" || owner.Name == "data") {
				violations = append(violations, "事务回调不得引用外部 Provider 或重新构造 Provider")
			}
			return true
		})
		return true
	})
	for name, found := range required {
		if !found {
			violations = append(violations, fmt.Sprintf("Operate.%s 必须显式调用 Data.WithTransactionProviders", name))
		}
	}
	return violations
}

// checkTransactionFactory enforces the single construction path for transaction providers.
func checkTransactionFactory() []string {
	file, err := parser.ParseFile(token.NewFileSet(), "data/default/transaction.go", nil, 0)
	if err != nil {
		return []string{err.Error()}
	}
	violations := []string{}
	bound := false
	constructors := map[string]bool{"NewAdminProvider": false, "NewAdminGroupProvider": false, "NewPermissionProvider": false, "NewAdminOperationLogProvider": false, "NewAdminLoginLogProvider": false}
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "WithTransactionProviders" {
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "WithTx" || len(call.Args) != 2 {
					return true
				}
				owner, ok := selector.X.(*ast.Ident)
				if !ok || owner.Name != "d" {
					return true
				}
				callback, ok := call.Args[1].(*ast.FuncLit)
				if !ok || len(callback.Type.Params.List) != 1 || len(callback.Type.Params.List[0].Names) != 1 {
					return true
				}
				parameter := callback.Type.Params.List[0].Names[0].Name
				ast.Inspect(callback.Body, func(inner ast.Node) bool {
					create, ok := inner.(*ast.CallExpr)
					if !ok {
						return true
					}
					name, ok := create.Fun.(*ast.Ident)
					if !ok || name.Name != "newTransactionProviders" {
						return true
					}
					if len(create.Args) == 1 {
						arg, ok := create.Args[0].(*ast.Ident)
						if ok && arg.Name == parameter {
							bound = true
						} else {
							violations = append(violations, "事务 Provider 必须绑定 WithTx 回调参数")
						}
					}
					return true
				})
				return true
			})
		}
		if fn.Name.Name == "newTransactionProviders" {
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, ok := call.Fun.(*ast.Ident)
				if !ok {
					return true
				}
				if _, tracked := constructors[name.Name]; tracked && len(call.Args) == 1 {
					arg, ok := call.Args[0].(*ast.Ident)
					constructors[name.Name] = ok && arg.Name == "dataLayer"
				}
				return true
			})
		}
	}
	if !bound {
		violations = append(violations, "事务 Provider 集合缺少 WithTx 绑定")
	}
	for name, valid := range constructors {
		if !valid {
			violations = append(violations, "事务 Provider 未绑定同一 Data: "+name)
		}
	}
	return violations
}
