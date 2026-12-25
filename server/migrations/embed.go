// Package migrations 内嵌主库与产品子库的 Atlas 版本化 SQL 迁移文件与 atlas.sum 校验和。
package migrations

import "embed"

// MasterFS 内嵌主库（master）全部 Atlas 迁移 SQL 与 atlas.sum。
//
//go:embed master/*.sql master/atlas.sum
var MasterFS embed.FS

// ProductFS 内嵌产品子库（product）全部 Atlas 迁移 SQL 与 atlas.sum。
//
//go:embed product/*.sql product/atlas.sum
var ProductFS embed.FS
