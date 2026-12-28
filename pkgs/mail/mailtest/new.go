package mailtest

func New() Mailer {
	return Mailer{&outbox{}}
}
