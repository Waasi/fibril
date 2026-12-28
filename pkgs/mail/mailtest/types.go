package mailtest

import (
	"sync"

	"github.com/waasi/fibril/pkgs/mail"
)

type Mailer struct {
	outbox *outbox
}

type outbox struct {
	mutex sync.Mutex
	sent  []mail.Message
}
