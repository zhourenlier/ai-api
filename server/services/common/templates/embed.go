// Package templates 内嵌并解析公共网关服务直出的轻量 HTML 模板资源。
package templates

import (
	"embed"
	"html/template"
)

//go:embed checkout.html
var files embed.FS

// ParseCheckoutTemplate 解析并返回公共收银台轻量 HTML 模板实例。
func ParseCheckoutTemplate() (*template.Template, error) {
	return template.ParseFS(files, "checkout.html")
}
