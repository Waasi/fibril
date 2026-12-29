package main

import (
	"regexp"

	"github.com/waasi/fibril/pkgs/generator/wiring"
)

var (
	pingerDependency = regexp.MustCompile(`(?m)^\s+Pinger\s+Pinger$`)
	mailerDependency = wiring.Dependency{Name: "Mailer", Type: "Mailer", Import: "github.com/waasi/fibril/pkgs/mail"}
	authDependency   = wiring.Dependency{Name: "Auth", Type: "Authentication"}
	serverModels     = regexp.MustCompile(`^\w+\.New\((\w+)\)$`)
	authFolders      = map[string][]string{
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
		passwordProvider: {"APP_URL=http://localhost:3000", "TRUSTED_PROXIES="},
		clerkProvider: {
			"CLERK_ISSUER=", "CLERK_SECRET_KEY=", "CLERK_PUBLISHABLE_KEY=", "CLERK_WEBHOOK_SECRET=",
			"CLERK_AUTHORIZED_PARTIES=http://localhost:3000", "CLERK_ACCEPT_MISSING_PARTY=false",
		},
	}
	apiSettings = map[string][]string{
		passwordProvider: {"APP_URL=http://localhost:3000", "FRONTEND_URL=http://localhost:5173", "TRUSTED_PROXIES="},
		clerkProvider: {
			"CLERK_ISSUER=", "CLERK_SECRET_KEY=", "CLERK_WEBHOOK_SECRET=",
			"CLERK_AUTHORIZED_PARTIES=http://localhost:5173", "CLERK_ACCEPT_MISSING_PARTY=false",
		},
	}
	apiSteps = map[string]string{
		passwordProvider: "\nNext steps:\n  fibril db:migrate\n  fibril server\n\nThen sign up:\n  curl -H 'Content-Type: application/json' -d '{\"email\": \"ada@example.com\", \"password\": \"correct horse battery\"}' http://localhost:3000/sign-up\nSend the accessToken of the answer as Authorization: Bearer <token>. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nThe link in the email that resets a password opens /reset-password at FRONTEND_URL, the address of your app or site, which sends its token and the new password to POST /reset-password. Browsers can only call the API from its own address, such as through a proxy.\nIn production, set APP_URL to the address of the API, and TOKEN_KEY to a key of its own: openssl rand -base64 32",
		clerkProvider:    "\nNext steps:\n  Fill in the CLERK_ settings in .env, from Clerk's dashboard\n  fibril db:migrate\n  fibril server\n\nSend Clerk's session token as Authorization: Bearer <token>. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nIn Clerk's dashboard, add a webhook for user.created, user.updated and user.deleted that points to /webhooks/clerk, and put its signing secret in CLERK_WEBHOOK_SECRET.\nIn production, set CLERK_AUTHORIZED_PARTIES to the address of the site where people sign in, such as https://example.com. If they only sign in from a mobile app, whose tokens name no address, set CLERK_ACCEPT_MISSING_PARTY=true.",
	}
	tokenSettings = []string{
		"TOKEN_ALGORITHM=hs256", "TOKEN_KEY_ID=", "TOKEN_PREVIOUS_KEY=", "TOKEN_PREVIOUS_KEY_ID=",
		"TOKEN_LIFETIME=15m", "TOKEN_GRACE=10s", "TOKEN_SESSION_CHECK=always",
	}
	adapterCalls = map[string]string{
		consoleAdapter: `console.New(os.Stdout), from "github.com/waasi/fibril/pkgs/mail/console"`,
		sesAdapter:     `ses.New(context.Background(), "shop@example.com"), from "` + sesImport + `"`,
	}
	sesSettings    = []string{"MAIL_FROM=shop@example.com", "AWS_REGION=us-east-1"}
	supportEntries = map[string]string{
		"routers/app.go":              "NewApp",
		"types/typestest/deps.go":     "NewDeps",
		"views/errorpages/html.templ": "ShowHTML",
		"views/errorpages/json.go":    "ShowJSON",
		"views/errorpages/xml.go":     "ShowXML",
	}
)
