package main

import (
	"log"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("fibrilroots: ")
	if err := regenerate(); err != nil {
		log.Fatal(err)
	}
}

func regenerate() error {
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	files, err := roots.Files(found.Root, found.Module, found.Config.Database)
	if err != nil {
		return err
	}
	_, err = engine.Write(found.Root, files, engine.Options{})
	return err
}
