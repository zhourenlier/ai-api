package common

import "project.com/conf"

// Health exposes process-neutral health information to HTTP routes.
type Health struct{ service string }

func NewHealth(config *conf.Configs) *Health { return &Health{service: config.Server.Service} }

func (h *Health) Service() string { return h.service }
