package main

import (
	"context"
	"log"
	"os"
)

func main() {
	username, password := os.Getenv("BOOTSTRAP_ADMIN_USERNAME"), os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
	if username == "" || password == "" {
		log.Fatal("BOOTSTRAP_ADMIN_USERNAME and BOOTSTRAP_ADMIN_PASSWORD are required")
	}
	service, cleanup, err := wireBootstrap()
	if err != nil {
		log.Fatalf("assemble bootstrap: %v", err)
	}
	defer cleanup()
	displayName := os.Getenv("BOOTSTRAP_ADMIN_DISPLAY_NAME")
	if displayName == "" {
		displayName = "Root Administrator"
	}
	if err := service.BootstrapRoot(context.Background(), username, displayName, password); err != nil {
		log.Fatalf("bootstrap root: %v", err)
	}
	log.Print("root administrator created")
}
