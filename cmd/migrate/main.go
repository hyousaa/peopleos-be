package main

import (
	"context"
	"log"
	"os"

	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/migrations"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: migrate up|down|status")
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	pool, err := database.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	switch os.Args[1] {
	case "up":
		err = migrations.Up(pool)
	case "down":
		err = migrations.Down(pool)
	case "status":
		err = migrations.Status(pool)
	default:
		log.Fatal("usage: migrate up|down|status")
	}
	if err != nil {
		log.Fatal(err)
	}
}
