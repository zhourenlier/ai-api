package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	application, cleanup, err := wireApp()
	if err != nil {
		log.Fatalf("build admin application: %v", err)
	}
	defer cleanup()
	context, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := application.Run(context); err != nil {
		log.Printf("admin server stopped: %v", err)
	}
}
