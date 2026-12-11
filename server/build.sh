#!/usr/bin/env sh
set -eu
mkdir -p bin
go build -o bin/api-server ./services/api/cmd/server
go build -o bin/admin-server ./services/admin/cmd/server
go build -o bin/worker ./services/worker/cmd/worker
