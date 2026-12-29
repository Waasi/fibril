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
