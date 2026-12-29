package accounts

import (
	"sync"

	"github.com/waasi/fibril/pkgs/data"
)

func New[User any, Pointer Model[User]](users data.Store[User], newUser func() User) Accounts[User, Pointer] {
	return Accounts[User, Pointer]{users: users, newUser: newUser, creation: &sync.Mutex{}}
}
