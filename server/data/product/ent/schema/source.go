package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// Source 定义单个产品子库中的推广渠道表模型；仅允许后台新增，未命中渠道均归入名称为 default 的默认渠道。
type Source struct{ ent.Schema }

// Fields 定义 sources 表字段，name 在单产品子库内唯一且不可变。
func (Source) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty().MaxLen(40).Unique().Immutable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}
