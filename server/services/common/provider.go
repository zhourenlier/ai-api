package common

import "github.com/google/wire"

// ProviderSet exposes only process-shared HTTP capabilities.
var ProviderSet = wire.NewSet(NewHealth, NewMiddleware)
