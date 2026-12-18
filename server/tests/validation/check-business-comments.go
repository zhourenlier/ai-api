// Command check-business-comments 校验全仓库手写 Go 包与函数的中文文档注释。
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
	"strings"
)

var chinese = regexp.MustCompile(`[\p{Han}]`)

var skippedDirs = map[string]bool{
	"ent":    true,
	"tests":  true,
	"vendor": true,
	"bin":    true,
	"build":  true,
	".git":   true,
}

func main() {
	var funcViolations []string
	pkgHasChineseDoc := map[string]bool{}
	pkgDirs := map[string]bool{}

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

		dir := filepath.ToSlash(filepath.Dir(path))
		pkgDirs[dir] = true

		fileSet := token.NewFileSet()
		file, parseErr := parser.ParseFile(fileSet, path, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		if file.Doc != nil && chinese.MatchString(file.Doc.Text()) {
			pkgHasChineseDoc[dir] = true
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
			if strings.TrimSpace(comment) == "" ||
				!chinese.MatchString(comment) ||
				strings.Contains(comment, "TODO") ||
				strings.Contains(comment, "处理逻辑") ||
				strings.Contains(comment, "业务逻辑") {
				position := fileSet.Position(function.Pos())
				funcViolations = append(funcViolations, fmt.Sprintf("%s:%d %s", filepath.ToSlash(path), position.Line, function.Name.Name))
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var pkgViolations []string
	for dir := range pkgDirs {
		if !pkgHasChineseDoc[dir] {
			pkgViolations = append(pkgViolations, dir)
		}
	}
	sort.Strings(pkgViolations)
	sort.Strings(funcViolations)

	if len(pkgViolations) > 0 || len(funcViolations) > 0 {
		if len(pkgViolations) > 0 {
			fmt.Fprintf(os.Stderr, "以下手写 Go 包缺少中文包级注释（// Package ...）:\n%s\n", strings.Join(pkgViolations, "\n"))
		}
		if len(funcViolations) > 0 {
			fmt.Fprintf(os.Stderr, "以下函数缺少有效中文职责注释:\n%s\n", strings.Join(funcViolations, "\n"))
		}
		os.Exit(1)
	}
	fmt.Println("全仓手写 Go 包与函数中文注释校验通过。")
}
