// Command check-business-comments verifies documentation on handwritten business functions.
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
	"strings"
)

var chinese = regexp.MustCompile(`[\p{Han}]`)

var roots = []string{
	"data/default",
	"data/default/operate",
	"services/admin/api",
	"services/admin/internal/biz",
	"services/admin/internal/repository",
	"services/admin/internal/server",
	"services/api/api",
	"services/api/internal/server",
}

func main() {
	var violations []string
	for _, root := range roots {
		if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "ent" {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".go" || filepath.Base(path) == "provider.go" {
				return nil
			}
			fileSet := token.NewFileSet()
			file, parseErr := parser.ParseFile(fileSet, path, nil, parser.ParseComments)
			if parseErr != nil {
				return parseErr
			}
			for _, declaration := range file.Decls {
				function, ok := declaration.(*ast.FuncDecl)
				if !ok {
					continue
				}
				comment := ""
				if function.Doc != nil {
					comment = function.Doc.Text()
				}
				if strings.TrimSpace(comment) == "" || !chinese.MatchString(comment) || strings.Contains(comment, "TODO") || strings.Contains(comment, "处理逻辑") || strings.Contains(comment, "业务逻辑") {
					position := fileSet.Position(function.Pos())
					violations = append(violations, fmt.Sprintf("%s:%d %s", path, position.Line, function.Name.Name))
				}
			}
			return nil
		}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if len(violations) > 0 {
		fmt.Fprintf(os.Stderr, "业务函数缺少有效中文职责注释:\n%s\n", strings.Join(violations, "\n"))
		os.Exit(1)
	}
	fmt.Println("业务函数注释校验通过。")
}
