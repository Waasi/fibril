package console

import "io"

func New(output io.Writer) Mailer {
	return Mailer{output}
}
