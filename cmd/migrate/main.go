package main

import (
	"github.com/spf13/viper"
	"github.com/wimwenigerkind/odoopack-registry/internal/bootstrap"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/logger"
)

func main() {
	config.LoadConfig()
	if err := logger.Setup(viper.GetString("log.level")); err != nil {
		bootstrap.Fatal("config", err)
	}

	cipher, err := bootstrap.IntegrationCipher()
	if err != nil {
		bootstrap.Fatal("integration encryption", err)
	}

	db, err := database.Connect(viper.GetString("database.dsn"))
	if err != nil {
		bootstrap.Fatal("database connect", err)
	}
	if err := database.Migrate(db, cipher); err != nil {
		bootstrap.Fatal("database migrate", err)
	}
}
