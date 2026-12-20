package main

import (
	"fmt"
	"log"
	"os"

	"github.com/Pepijn98/kyra/config"
	"github.com/Pepijn98/kyra/database"
	"github.com/Pepijn98/kyra/routes"
)

func main() {
	cfg, err := config.Parse()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.OwnerEmail != "" {
		if err := database.Initialize(cfg.DataDir, cfg.OwnerEmail, os.Getenv("KYRA_OWNER_PASSWORD")); err != nil {
			log.Fatal(err)
		}
		log.Print("Owner created")
		return
	}
	db, err := database.Open(cfg.DataDir, cfg.InviteTTL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := os.MkdirAll(cfg.UploadDir, 0755); err != nil {
		log.Fatal(err)
	}
	app := routes.CreateApp(db, cfg)
	if err := app.Listen(fmt.Sprintf("127.0.0.1:%d", cfg.Port)); err != nil {
		log.Fatal(err)
	}
}
