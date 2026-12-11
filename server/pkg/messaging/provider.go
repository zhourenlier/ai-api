// Package messaging owns the RabbitMQ transport lifecycle and confirmed publishing.
package messaging

import "github.com/google/wire"

var ProviderSet = wire.NewSet(New)
