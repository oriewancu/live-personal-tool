package main

import (
	"log"

	"live-personal-tool/web/api/internal/config"
	"live-personal-tool/web/api/internal/database"
	"live-personal-tool/web/api/internal/httpapi"
)

func main() {
	cfg := config.Load()
	if err := cfg.EnsureDirs(); err != nil {
		log.Fatalf("prepare application directories: %v", err)
	}
	db, err := database.Open(cfg.Database, cfg.Bootstrap)
	if err != nil {
		log.Fatalf("initialize application database: %v", err)
	}
	defer db.Close()

	router, err := httpapi.New(cfg, db)
	if err != nil {
		log.Fatalf("configure web server: %v", err)
	}
	if err := router.Run(cfg.Addr); err != nil {
		log.Fatalf("run web server: %v", err)
	}
}
