// Package atlasmigrate 封装基于官方 atlasexec SDK 的 PostgreSQL 版本化 SQL 迁移执行能力。
package atlasmigrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"ariga.io/atlas-go-sdk/atlasexec"
	"project.com/migrations"
)

var (
	// ErrAtlasBinaryNotFound 表示当前运行环境未找到 atlas CLI 二进制文件。
	ErrAtlasBinaryNotFound = errors.New("atlas CLI binary not found")
)

// ApplyResult 描述一次 Atlas 版本化迁移执行后的版本摘要信息。
type ApplyResult struct {
	Current string
	Target  string
	Applied int
}

// ResolveBinary 解析外部 atlas CLI 可执行文件路径，优先读取 ATLAS_BIN 环境变量，缺省在 PATH 中查找 atlas。
func ResolveBinary() (string, error) {
	candidate := strings.TrimSpace(os.Getenv("ATLAS_BIN"))
	if candidate == "" {
		candidate = "atlas"
	}
	resolved, err := exec.LookPath(candidate)
	if err != nil {
		return "", fmt.Errorf("%w (%q): 请先安装 Atlas CLI 并加入 PATH，或设置 ATLAS_BIN 环境变量: %w", ErrAtlasBinaryNotFound, candidate, err)
	}
	return resolved, nil
}

// ApplyMaster 对主库 DSN 执行内嵌的 migrations/master 版本化 SQL 迁移。
func ApplyMaster(ctx context.Context, dsn string) (*ApplyResult, error) {
	return ApplyEmbedded(ctx, dsn, migrations.MasterFS, "master")
}

// ApplyProduct 对单个产品子库 DSN 执行内嵌的 migrations/product 版本化 SQL 迁移。
func ApplyProduct(ctx context.Context, dsn string) (*ApplyResult, error) {
	return ApplyEmbedded(ctx, dsn, migrations.ProductFS, "product")
}

// ApplyEmbedded 将内嵌迁移目录释放到临时工作区并调用 atlas migrate apply 执行受控迁移。
func ApplyEmbedded(ctx context.Context, dsn string, migrationFS fs.FS, subDir string) (*ApplyResult, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("atlas migrate target DSN is required")
	}
	atlasBin, err := ResolveBinary()
	if err != nil {
		return nil, err
	}
	workDir, cleanup, err := materializeMigrationDir(migrationFS, subDir)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	client, err := atlasexec.NewClient(workDir, atlasBin)
	if err != nil {
		return nil, fmt.Errorf("create atlas client: %w", err)
	}
	res, err := client.MigrateApply(ctx, &atlasexec.MigrateApplyParams{
		URL:    dsn,
		DirURL: "file://" + filepath.ToSlash(workDir),
	})
	if err != nil {
		return nil, fmt.Errorf("atlas migrate apply (%s): %w", subDir, err)
	}
	if res == nil {
		return &ApplyResult{}, nil
	}
	return &ApplyResult{
		Current: res.Current,
		Target:  res.Target,
		Applied: len(res.Applied),
	}, nil
}

// materializeMigrationDir 将 embed.FS 中指定子目录的 .sql 与 atlas.sum 释放至临时目录供 atlas CLI 读取。
func materializeMigrationDir(migrationFS fs.FS, subDir string) (string, func(), error) {
	entries, err := fs.ReadDir(migrationFS, subDir)
	if err != nil {
		return "", nil, fmt.Errorf("read embedded migrations %q: %w", subDir, err)
	}
	tmpDir, err := os.MkdirTemp("", "atlas-migrations-"+subDir+"-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temp migration dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }

	var copied int
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") && name != "atlas.sum" {
			continue
		}
		raw, readErr := fs.ReadFile(migrationFS, path.Join(subDir, name))
		if readErr != nil {
			cleanup()
			return "", nil, fmt.Errorf("read embedded migration file %s: %w", name, readErr)
		}
		if writeErr := os.WriteFile(filepath.Join(tmpDir, name), raw, 0o600); writeErr != nil {
			cleanup()
			return "", nil, fmt.Errorf("write temp migration file %s: %w", name, writeErr)
		}
		copied++
	}
	if copied == 0 {
		cleanup()
		return "", nil, fmt.Errorf("embedded migration directory %q contains no migration files", subDir)
	}
	return tmpDir, cleanup, nil
}
