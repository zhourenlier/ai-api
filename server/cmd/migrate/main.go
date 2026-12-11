package main

import (
	"context"
	"log"

	"project.com/conf"
	data "project.com/data/default"
)

func main() {
	loaded := conf.NewConfig()
	client, cleanup, err := data.NewData(loaded)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer cleanup()
	if err := client.Migrate(context.Background()); err != nil {
		log.Fatalf("run migration: %v", err)
	}
	log.Println("migration complete")
}
