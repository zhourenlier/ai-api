package data

import "context"

// TransactionProviders groups table providers that share one Data client.
// It keeps cross-table operations bound to the same transaction-scoped Ent client.
type TransactionProviders struct {
	Admins        *AdminProvider
	Groups        *AdminGroupProvider
	Permissions   *PermissionProvider
	OperationLogs *AdminOperationLogProvider
	LoginLogs     *AdminLoginLogProvider
}

// newTransactionProviders 将表级 Provider 绑定到同一事务，禁止使用事务外 Data。
func newTransactionProviders(dataLayer *Data) *TransactionProviders {
	return &TransactionProviders{
		Admins:        NewAdminProvider(dataLayer),
		Groups:        NewAdminGroupProvider(dataLayer),
		Permissions:   NewPermissionProvider(dataLayer),
		OperationLogs: NewAdminOperationLogProvider(dataLayer),
		LoginLogs:     NewAdminLoginLogProvider(dataLayer),
	}
}

// WithTransactionProviders 在 WithTx 内构造 Provider；回调失败回滚，成功后提交。
func (d *Data) WithTransactionProviders(ctx context.Context, fn func(*TransactionProviders) error) error {
	return d.WithTx(ctx, func(txData *Data) error { return fn(newTransactionProviders(txData)) })
}
