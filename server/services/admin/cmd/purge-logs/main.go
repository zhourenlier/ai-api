package main

import (
	"context"
	"log"
)

func main() {
	service, cleanup, err := wireRetention()
	if err != nil {
		log.Fatalf("assemble retention: %v", err)
	}
	defer cleanup()
	operations, logins, err := service.PurgeLogs(context.Background())
	if err != nil {
		log.Fatalf("purge logs: %v", err)
	}
	log.Printf("purged operation_logs=%d login_logs=%d", operations, logins)
}
