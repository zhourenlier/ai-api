package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/permission"
)

type PermissionProvider struct{ data *Data }

// NewPermissionProvider 创建权限目录表的数据访问 Provider。
func NewPermissionProvider(data *Data) *PermissionProvider { return &PermissionProvider{data: data} }

type PermissionInput struct{ Code, Name, Module string }

// List 查询已发布的权限目录。
func (p *PermissionProvider) List(ctx context.Context) ([]*ent.Permission, error) {
	return p.data.client.Permission.Query().Order(ent.Asc(permission.FieldModule), ent.Asc(permission.FieldCode)).All(ctx)
}

// FindByCodes 查询指定权限码，用于组权限关联校验。
func (p *PermissionProvider) FindByCodes(ctx context.Context, codes []string) ([]*ent.Permission, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	return p.data.client.Permission.Query().Where(permission.CodeIn(codes...)).All(ctx)
}

// Upsert 同步代码声明的权限目录，保持权限码可追溯。
func (p *PermissionProvider) Upsert(ctx context.Context, values []PermissionInput) error {
	for _, value := range values {
		existing, err := p.data.client.Permission.Query().Where(permission.CodeEQ(value.Code)).Only(ctx)
		if ent.IsNotFound(err) {
			if _, err = p.data.client.Permission.Create().SetCode(value.Code).SetName(value.Name).SetModule(value.Module).Save(ctx); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if err = p.data.client.Permission.UpdateOne(existing).SetName(value.Name).SetModule(value.Module).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}
