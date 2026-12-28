package console

import "io"

type Mailer struct {
	output io.Writer
}
