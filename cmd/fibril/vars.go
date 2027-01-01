package main

import (
	"regexp"

	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/password"
)

var (
	pingerDependency  = regexp.MustCompile(`(?m)^\s+Pinger\s+Pinger$`)
	mailerDependency  = wiring.Dependency{Name: "Mailer", Type: "Mailer", Import: "github.com/waasi/fibril/pkgs/mail"}
	storageDependency = wiring.Dependency{Name: "Storage", Type: "Storage", Import: "github.com/waasi/fibril/pkgs/storage"}
	authDependency    = wiring.Dependency{Name: "Auth", Type: "Authentication"}
	usersCollection   = regexp.MustCompile(`NewStore\[users\.User\b[^\]]*\]\(\s*\w+,\s*"([^"]+)",?\s*\)`)
	holdsUsers        = regexp.MustCompile(`NewStore\[users\.User\b`)
	uniqueEmail       = regexp.MustCompile(`EnsureUniqueIndexes\([^)]*"email"`)
	clerkLine         = regexp.MustCompile(`(?m)^[ \t]*@clerk\(\)[ \t]*\n`)
	serverModels      = regexp.MustCompile(`^\w+\.New\((\w+)\)$`)
	authFolders       = map[string][]string{
		passwordProvider: {"handlers/authentication", "routers/authentication", "views/authentication", "middlewares/authentication", "middlewares/ratelimit"},
		clerkProvider:    {"handlers/authentication", "routers/authentication", "views/authentication", "middlewares/authentication"},
	}
	providerFields = map[string]string{passwordProvider: "Passwords", clerkProvider: "Webhooks"}
	filledFields   = map[string][]string{passwordProvider: {"Email"}, clerkProvider: {"Email", "ClerkID"}}
	signUpData     = map[string]string{passwordProvider: "an email and a password", clerkProvider: "Clerk"}
	userChecks     = map[string]func([]wiring.Field) error{passwordProvider: checkPasswordUser, clerkProvider: checkClerkUser}
	authNames      = map[string]map[string][]string{
		passwordProvider: {
			accountFile:                         {"NewAccount"},
			"pkgs/utils/sessions.go":            {"SessionLifetime"},
			"types/authentication.go":           {"Authentication"},
			"types/typestest/authentication.go": {"withAuthentication", "NewSignedInDeps", "SignInAs"},
			"cmd/server/authentication.go":      {"newAuthentication", "newTokenKeys", "tokenDuration"},
			"cmd/migrate/authentication.go":     {"createAuthenticationIndexes"},
			"views/mailers/reset_password.go":   {"ResetPassword", "SendResetPassword"},
		},
		clerkProvider: {
			accountFile:                         {"NewAccount"},
			signInTypesFile:                     {"Authentication"},
			"types/typestest/authentication.go": {"withAuthentication", "WithClerk", "NewSignedInDeps", "SignInAs"},
			"cmd/server/authentication.go":      {"newAuthentication", "authorizedParties", "acceptsMissingParty"},
			"cmd/migrate/authentication.go":     {"createAuthenticationIndexes"},
			"views/components/clerk.templ":      {"clerk"},
		},
	}
	authSettings = map[string][]string{
		passwordProvider: {"APP_URL=http://localhost:3000", "TRUSTED_PROXIES=", algorithmSetting + "=" + password.Argon2id},
		clerkProvider: {
			"CLERK_ISSUER=", "CLERK_SECRET_KEY=", "CLERK_PUBLISHABLE_KEY=", "CLERK_WEBHOOK_SECRET=",
			"CLERK_AUTHORIZED_PARTIES=http://localhost:3000", "CLERK_ACCEPT_MISSING_PARTY=false",
		},
	}
	apiSettings = map[string][]string{
		passwordProvider: {"APP_URL=http://localhost:3000", "FRONTEND_URL=http://localhost:5173", "TRUSTED_PROXIES=", algorithmSetting + "=" + password.Argon2id},
		clerkProvider: {
			"CLERK_ISSUER=", "CLERK_SECRET_KEY=", "CLERK_WEBHOOK_SECRET=",
			"CLERK_AUTHORIZED_PARTIES=http://localhost:5173", "CLERK_ACCEPT_MISSING_PARTY=false",
		},
	}
	apiSteps = map[string]string{
		passwordProvider: "\nNext steps:\n  fibril db:migrate\n  fibril server\n\nThen sign up:\n  curl -H 'Content-Type: application/json' -d '{\"email\": \"ada@example.com\", \"password\": \"correct horse battery\"}' http://localhost:3000/sign-up\nSend the accessToken of the answer as Authorization: Bearer <token>. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nThe link in the email that resets a password opens /reset-password at FRONTEND_URL, the address of your app or site, which sends its token and the new password to POST /reset-password. Browsers can only call the API from its own address, such as through a proxy.\nIn production, set APP_URL to the address of the API, and TOKEN_KEY to a key of its own: openssl rand -base64 32",
		clerkProvider:    "\nNext steps:\n  Fill in the CLERK_ settings in .env, from Clerk's dashboard\n  fibril db:migrate\n  fibril server\n\nSend Clerk's session token as Authorization: Bearer <token>. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nIn Clerk's dashboard, add a webhook for user.created, user.updated and user.deleted that points to /webhooks/clerk, and put its signing secret in CLERK_WEBHOOK_SECRET.\nIn production, set CLERK_AUTHORIZED_PARTIES to the address of the site where people sign in, such as https://example.com. If they only sign in from a mobile app, whose tokens name no address, set CLERK_ACCEPT_MISSING_PARTY=true.",
	}
	switchNotes = map[string]string{
		clerkProvider:    "\nThis project now signs people in with Clerk instead of passwords. Run fibril db:migrate before you start the server. Everyone has to sign in again.\nAccounts stay. On their first sign-in, people get the account with the email that Clerk verified. Password sign-up never checked emails, so an account made with someone else's address goes to the owner of that address. People who verify their email only later start with a new account, and the server logs it.\nThe endpoints for passwords and tokens are gone: apps now send Clerk's session token.\nPasswords stay in the database, in case you switch back. To delete them, drop the collections passwords, password_resets and sessions. Your emails still work.",
		passwordProvider: "\nThis project now signs people in with a password instead of Clerk. Run fibril db:migrate before you start the server. Everyone has to sign in again.\nAccounts stay. People who signed in with Clerk have no password: they set one with \"forgot password\", which needs an email on their account. That includes people who had a password before they used Clerk.\nfibril db:migrate stops if two accounts have the same email: change one of them, then run it again.",
	}
	tokenSettings = []string{
		"TOKEN_ALGORITHM=hs256", "TOKEN_KEY_ID=", "TOKEN_PREVIOUS_KEY=", "TOKEN_PREVIOUS_KEY_ID=",
		"TOKEN_LIFETIME=15m", "TOKEN_GRACE=10s", "TOKEN_SESSION_CHECK=always",
	}
	adapterCalls = map[string]string{
		consoleAdapter: `console.New(os.Stdout), from "github.com/waasi/fibril/pkgs/mail/console"`,
		sesAdapter:     `ses.New(context.Background(), "shop@example.com"), from "` + sesImport + `"`,
	}
	sesSettings     = []string{"MAIL_FROM=shop@example.com", "AWS_REGION=us-east-1"}
	storageAdapters = map[string]storageAdapter{
		gcsAdapter: {
			source:   "github.com/waasi/fibril/pkgs/storage/gcs",
			body:     "return gcs.New(context.Background())",
			settings: []string{"STORAGE_BUCKET=my-bucket", "GOOGLE_APPLICATION_CREDENTIALS="},
			advice:   "GOOGLE_APPLICATION_CREDENTIALS is the path to the key file of a service account. On Google Cloud, leave it out and give the app's own service account the role Service Account Token Creator on itself.",
		},
		s3Adapter: {
			source: "github.com/waasi/fibril/pkgs/storage/s3",
			body:   "return s3.New(context.Background())",
			settings: []string{
				"STORAGE_BUCKET=my-bucket", "STORAGE_REGION=us-east-1", "STORAGE_ENDPOINT=", "STORAGE_ACCESS_KEY_ID=", "STORAGE_SECRET_ACCESS_KEY=",
			},
			advice: "For Cloudflare R2, Backblaze B2, MinIO and other providers, STORAGE_ENDPOINT is the address they give you. For AWS, leave it out. Without the two keys, credentials come from the usual places of AWS, such as AWS_PROFILE or the role of the machine.",
		},
	}
	supportEntries = map[string]string{
		"routers/app.go":              "NewApp",
		"types/typestest/deps.go":     "NewDeps",
		"views/errorpages/html.templ": "ShowHTML",
		"views/errorpages/json.go":    "ShowJSON",
		"views/errorpages/xml.go":     "ShowXML",
	}
)
