package main

import (
	"log"
	"os"

	"github.com/waasi/fibril/pkgs/mail"
	"github.com/waasi/fibril/pkgs/mail/console"
)

func newMailer() mail.Mailer {
	switch adapter := os.Getenv("MAILER"); adapter {
	case "":
		log.Print("MAILER is not set: emails are printed here, not sent")
		return console.New(os.Stdout)
	case "console":
		return console.New(os.Stdout)
	default:
		log.Fatalf("MAILER is %q, which newMailer in cmd/server/mailer.go doesn't know", adapter)
		return nil
	}
}
