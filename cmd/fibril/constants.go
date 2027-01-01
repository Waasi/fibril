package main

const (
	templDirective   = "//go:generate go tool templ generate -path ../.."
	errorPagesFolder = "views/errorpages"
	errorTypesPath   = errorPagesFolder + "/types.go"
	errorFormatList  = "return []conventions.Format{\n"
	skipTestsHelp    = "don't create tests"

	passwordProvider    = "password"
	clerkProvider       = "clerk"
	pageLayout          = "views/components/page.templ"
	clerkComponent      = "@clerk()"
	headEnd             = "</head>"
	accountFile         = "pkgs/models/users/account.go"
	userTypesFile       = "pkgs/models/users/types.go"
	userStoreFile       = "pkgs/mongo/users.go"
	clerkIDDeclaration  = "ClerkID string `json:\"clerkId\" bson:\"clerkId\"`"
	onlyCompile         = "-framepointer"
	largestSource       = 1 << 20
	signInTypesFile     = "types/authentication.go"
	algorithmSetting    = "PASSWORD_ALGORITHM"
	emailPage           = "views/mailers/reset_password.templ"
	signInRoutesFile    = "routers/authentication/routes.go"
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

	storageGuide     = "https://gofibril.dev/guides/storage"
	diskAdapter      = "disk"
	s3Adapter        = "s3"
	gcsAdapter       = "gcs"
	diskSetting      = "STORAGE=" + diskAdapter
	diskFolder       = "/storage/"
	storageFunction  = "newStorage"
	generatedStorage = storageFunction + "()"
	storageFile      = "cmd/server/storage.go"
	filesPackage     = "github.com/waasi/fibril/pkgs/storage/files"
	memoryImport     = "github.com/waasi/fibril/pkgs/storage/memory"
	servedFiles      = "conventions.ServeFiles(storage.NewLinks(deps.Storage))"
	cleaningFunction = "CleanUp"
)
