package main

import (
	"log"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data/mongo"

	stores "shop/pkgs/mongo"
	"shop/pkgs/utils"
	"shop/routers"
	"shop/types"
)

func main() {
	database, err := mongo.Open()
	if err != nil {
		log.Fatal(err)
	}
	deps := types.Deps{Pinger: database, Models: stores.New(database), Mailer: newMailer()}
	if err := conventions.Serve(routers.NewApp(deps), utils.EnvOr("ADDRESS", ":3000")); err != nil {
		log.Fatal(err)
	}
}
