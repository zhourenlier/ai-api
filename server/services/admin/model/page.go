package model

// Page 表示管理端列表接口通用的页码分页参数。
type Page struct{ Page, PageSize int }

// Offset 计算分页偏移量。
func (p Page) Offset() int { return (p.Page - 1) * p.PageSize }

// Normalize 限制页码和每页数量，防止无界列表查询。
func (p Page) Normalize() Page {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return p
}
