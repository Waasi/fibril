package main

import (
	"log"

	"github.com/waasi/fibril/pkgs/conventions"

	"demo/pkgs/heartbeat"
	"demo/pkgs/utils"
	"demo/routers"
	"demo/types"
)

func main() {
	deps := types.Deps{Pinger: heartbeat.New()}
	if err := conventions.Serve(routers.NewApp(deps), utils.EnvOr("ADDRESS", ":3000")); err != nil {
		log.Fatal(err)
	}
}
