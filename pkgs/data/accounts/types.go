package accounts

import (
	"sync"

	"github.com/waasi/fibril/pkgs/data"
)

type Model[User any] interface {
	data.Model[User]
	SignInEmail() string
	SetSignInEmail(email string)
}

type Accounts[User any, Pointer Model[User]] struct {
	users    data.Store[User]
	newUser  func() User
	creation *sync.Mutex
}
