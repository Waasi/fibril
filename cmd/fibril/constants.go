package main

const (
	templDirective   = "//go:generate go tool templ generate -path ../.."
	errorPagesFolder = "views/errorpages"
	errorTypesPath   = errorPagesFolder + "/types.go"
	errorFormatList  = "return []conventions.Format{\n"
	skipTestsHelp    = "don't create tests"

	passwordProvider    = "password"
	accountFile         = "pkgs/models/users/account.go"
	signInTypesFile     = "types/authentication.go"
	localSettings       = ".env"
	authenticationIndex = "createAuthenticationIndexes"

	consoleAdapter  = "console"
	sesAdapter      = "ses"
	generatedMailer = "newMailer()"
	adapterPath     = "cmd/server/mailer.go"
	tokenKeyLength  = 32
	exampleSettings = ".env.example"
	mailtestImport  = "github.com/waasi/fibril/pkgs/mail/mailtest"
	sesImport       = "github.com/waasi/fibril/pkgs/mail/ses"
	sesCase         = "mailer, err := ses.New(context.Background(), os.Getenv(\"MAIL_FROM\"))\nif err != nil {\n\tlog.Fatal(err)\n}\nreturn mailer"
)
