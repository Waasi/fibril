package main

import (
	"context"
	"log"

	"github.com/waasi/fibril/pkgs/data/mongo"

	"shop/pkgs/models/users"
	stores "shop/pkgs/mongo"
)

var hashes = map[string]string{
	"ada@example.com": "$2a$12$EixZaYVK1fsbw1ZfbX3OXePaWxn96p36WQoeG6Lruj3vjPGga31lW",
}

func main() {
	ctx := context.Background()
	database, err := mongo.Open()
	if err != nil {
		log.Fatal(err)
	}
	for email, hash := range hashes {
		// #region import
		user, err := stores.NewUserStore(database).Create(ctx, users.User{Email: email})
		if err != nil {
			log.Fatal(err)
		}
		if err := mongo.NewPasswords(database).Save(ctx, user.ID, hash); err != nil {
			log.Fatal(err)
		}
		// #endregion import
	}
}
