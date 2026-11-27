package main

import (
	"github.com/wimwenigerkind/odoopack-registry/internal/bootstrap"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		bootstrap.Fatal("config", err)
	}
	if err := logger.Setup(cfg.Log.Level); err != nil {
		bootstrap.Fatal("config", err)
	}

	cipher, err := bootstrap.IntegrationCipher(cfg)
	if err != nil {
		bootstrap.Fatal("integration encryption", err)
	}

	db, err := database.Connect(cfg.Database.DSN)
	if err != nil {
		bootstrap.Fatal("database connect", err)
	}
	if err := database.Migrate(db, cipher); err != nil {
		bootstrap.Fatal("database migrate", err)
	}
}
