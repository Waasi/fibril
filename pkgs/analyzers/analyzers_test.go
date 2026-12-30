package analyzers

import (
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/analyzers/fiberimports"
	"github.com/waasi/fibril/pkgs/analyzers/handlershape"
	"github.com/waasi/fibril/pkgs/analyzers/layout"
	"github.com/waasi/fibril/pkgs/analyzers/lintertest"
	"github.com/waasi/fibril/pkgs/analyzers/puremodels"
	"github.com/waasi/fibril/pkgs/analyzers/pureviews"
	"github.com/waasi/fibril/pkgs/analyzers/routed"
	"github.com/waasi/fibril/pkgs/analyzers/routershape"
	"github.com/waasi/fibril/pkgs/analyzers/storageimports"
	"github.com/waasi/fibril/pkgs/analyzers/tested"
	"github.com/waasi/fibril/pkgs/analyzers/values"
	"github.com/waasi/fibril/pkgs/analyzers/viewformats"
)

func TestAnalyzers(t *testing.T) {
	const handlerNew = "package user\n\nimport \"demo/types\"\n\n"
	const fiberImport = "import \"github.com/gofiber/fiber/v3\"\n\n"
	const routedRouter = "package user // want package:`user.GetUser`\n\nimport \"demo/handlers\"\n\ntype UserRouter struct{ handlers handlers.Handlers }\n\nfunc (router UserRouter) handler() any { return router.handlers.User.GetUser }\n"
	const routedRoots = "package routers\n\nimport (\n\t\"demo/handlers\"\n\t\"demo/routers/user\"\n)\n\ntype Routers struct{ User user.UserRouter }\n\nvar _ handlers.Handlers\n"
	tests := []struct {
		name     string
		analyzer *analysis.Analyzer
		changes  map[string]string
	}{
		{"fiberimports allows the layout", fiberimports.Analyzer, nil},
		{"fiberimports flags business logic", fiberimports.Analyzer, map[string]string{
			"pkgs/store/store.go": "package store\n\nimport \"github.com/gofiber/fiber/v3\" // want `Only handlers/.*fiber.Ctx.*plain values`\n\ntype Store struct{ ctx fiber.Ctx }\n",
		}},
		{"handlershape allows the layout", handlershape.Analyzer, nil},
		{"handlershape flags a missing struct", handlershape.Analyzer, map[string]string{
			"handlers/order/order.go": "package order // want `must define the struct <Resource>Handler for handlers/order`\n",
		}},
		{"handlershape flags other fields", handlershape.Analyzer, map[string]string{
			"handlers/user/types.go": "package user\n\n" + fiberImport + "type UserHandler struct {\n\tGetUser fiber.Handler\n\tName string // want `UserHandler.Name must be a fiber.Handler`\n}\n",
			"handlers/user/new.go":   handlerNew + "func New(deps types.Deps) UserHandler {\n\treturn UserHandler{getUser(deps), \"\"}\n}\n",
		}},
		{"handlershape flags unset fields", handlershape.Analyzer, map[string]string{
			"handlers/user/new.go": handlerNew + "func New(deps types.Deps) UserHandler {\n\t_ = getUser\n\treturn UserHandler{} // want `Missing: GetUser`\n}\n",
		}},
		{"handlershape flags pointers", handlershape.Analyzer, map[string]string{
			"handlers/user/new.go": handlerNew + "func New(deps types.Deps) *UserHandler { // want `New must return UserHandler as a value`\n\treturn &UserHandler{GetUser: getUser(deps)}\n}\n",
		}},
		{"handlershape flags a constructor without a literal", handlershape.Analyzer, map[string]string{
			"handlers/user/new.go": handlerNew + "func New(deps types.Deps) (handler UserHandler) { // want `with every field set`\n\thandler.GetUser = getUser(deps)\n\treturn handler\n}\n",
		}},
		{"handlershape flags middlewares without New", handlershape.Analyzer, map[string]string{
			"middlewares/logging/logging.go": "package logging // want `new.go must define New.*LoggingMiddleware`\n\n" + fiberImport + "type LoggingMiddleware struct{ LogRequest fiber.Handler }\n",
		}},
		{"layout allows the layout", layout.Analyzer, nil},
		{"layout flags packages in the wrong folder", layout.Analyzer, map[string]string{
			"services/billing.go":   "package services // want `Code goes under pkgs/. Only cmd/, types/, handlers/`\n",
			"tool/main.go":          "package main // want `main packages go in cmd/<name>`\n\nfunc main() {}\n",
			"cmd/tool/main.go":      "package main\n\nimport _ \"demo/pkgs/store\"\n\nfunc main() {}\n",
			"models/user.go":        "package models // want `Models go in pkgs/models`\n",
			"utils/text.go":         "package utils // want `Utils go in pkgs/utils`\n",
			"pkgs/types/types.go":   "package types // want `Global types go in types/`\n",
			"pkgs/handlers/user.go": "package handlers // want `go at the module root, not under pkgs/`\n",
		}},
		{"layout flags imports between layers", layout.Analyzer, map[string]string{
			"handlers/order/order.go":     "package order\n\nimport _ \"demo/pkgs/store\" // want `Depend on the interface in types/`\n",
			"handlers/order/x_test.go":    "package order_test\n\nimport _ \"demo/pkgs/store\" // want `Depend on the interface in types/`\n",
			"pkgs/mailer/mailer.go":       "package mailer\n\nimport _ \"demo/pkgs/store\" // want `Take it as an interface from types/`\n",
			"pkgs/search/search.go":       "package search\n\nimport _ \"demo/views/user\" // want `Implementations must not depend on handlers/`\n",
			"pkgs/store/internal/disk.go": "package internal\n\nimport _ \"demo/types\"\n",
			"types/extra.go":              "package types\n\nimport _ \"demo/pkgs/utils\" // want `types/ may only depend on pkgs/models`\n",
			"pkgs/utils/utils.go":         "package utils\n",
			"pkgs/utils/deep/deep.go":     "package deep\n\nimport _ \"demo/pkgs/models\" // want `pkgs/utils must not depend`\n",
			"pkgs/models/deep/deep.go":    "package deep\n\nimport _ \"demo/pkgs/store\" // want `pkgs/models may only depend on pkgs/utils`\n",
		}},
		{"routershape allows the layout", routershape.Analyzer, nil},
		{"routershape flags a missing struct", routershape.Analyzer, map[string]string{
			"routers/order/order.go": "package order // want `must define the struct <Resource>Router for routers/order`\n",
		}},
		{"routershape flags a missing New", routershape.Analyzer, map[string]string{
			"routers/order/order.go": "package order // want `new.go must define New.*OrderRouter`\n\ntype OrderRouter struct{}\n",
		}},
		{"routershape flags other inputs", routershape.Analyzer, map[string]string{
			"routers/order/order.go": "package order\n\nimport \"demo/handlers\"\n\ntype OrderRouter struct{}\n\nfunc New(handlers handlers.Handlers) OrderRouter { return OrderRouter{} } // want `New must take handlers.Handlers and middlewares.Middlewares`\n",
		}},
		{"values allows the layout", values.Analyzer, nil},
		{"values flags pointers", values.Analyzer, map[string]string{
			"types/types.go":          "package types\n\ntype Pinger interface{ Ping() error }\n\ntype Deps struct {\n\tPinger *Pinger // want `Deps.Pinger must be a value`\n}\n",
			"middlewares/roots.go":    "package middlewares\n\nimport \"demo/middlewares/logging\"\n\ntype Middlewares struct {\n\tAuthentication struct{ RequireUser any }\n\tLogging *logging.LoggingMiddleware // want `Middlewares.Logging must be a value`\n}\n",
			"routers/order/order.go":  "package order\n\ntype OrderRouter struct {\n\tname *string // want `OrderRouter.name must be a value`\n}\n",
			"handlers/order/order.go": "package order\n\ntype OrderHandler struct {\n\tName *string // want `OrderHandler.Name must be a value`\n}\n",
		}},
		{"routed allows the layout", routed.Analyzer, map[string]string{"routers/user/user.go": routedRouter, "routers/roots.go": routedRoots}},
		{"routed flags a handler without a route", routed.Analyzer, map[string]string{
			"routers/user/user.go":   routedRouter,
			"handlers/user/types.go": "package user\n\n" + fiberImport + "type UserHandler struct {\n\tGetUser fiber.Handler\n\tArchive fiber.Handler\n}\n",
			"routers/roots.go":       "package routers // want `UserHandler.Archive has no route. Add to routers/user/routes.go: app.Post\\(\"/users/:id/archive\", router.middlewares.Authentication.RequireUser, router.handlers.User.Archive\\)`\n\nimport (\n\t\"demo/handlers\"\n\t_ \"demo/middlewares\"\n\t\"demo/routers/user\"\n)\n\ntype Routers struct{ User user.UserRouter }\n\nvar _ handlers.Handlers\n",
		}},
		{"routed suggests the plurals of projects with models", routed.Analyzer, map[string]string{
			"types/models.go":          "package types\n\ntype Models interface{}\n",
			"handlers/person/types.go": "package person\n\n" + fiberImport + "type PersonHandler struct {\n\tArchive fiber.Handler\n}\n",
			"handlers/roots.go":        "package handlers\n\nimport (\n\t\"demo/handlers/person\"\n\t\"demo/handlers/user\"\n\t\"demo/types\"\n)\n\ntype Handlers struct {\n\tPerson person.PersonHandler\n\tUser user.UserHandler\n}\n\nfunc New(deps types.Deps) Handlers {\n\treturn Handlers{User: user.New(deps)}\n}\n",
			"routers/user/user.go":     routedRouter,
			"routers/roots.go":         "package routers // want `PersonHandler.Archive has no route.*app.Post\\(\"/people/:id/archive\", conventions.Public, router`\n\nimport (\n\t\"demo/handlers\"\n\t\"demo/routers/user\"\n)\n\ntype Routers struct{ User user.UserRouter }\n\nvar _ handlers.Handlers\n",
		}},
		{"puremodels allows plain data", puremodels.Analyzer, map[string]string{
			"pkgs/models/order/types.go":    "package order\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\ntype Order struct {\n\tID    data.ID\n\tTotal data.Decimal\n}\n",
			"pkgs/models/order/old_test.go": "package order\n\nimport _ \"database/sql\"\n",
			"pkgs/modelstore/store.go":      "package modelstore\n\nimport _ \"database/sql\"\n",
			"pkgs/mongo/orders.go":          "package mongo\n\nimport _ \"github.com/waasi/fibril/pkgs/data/mongo\"\n",
		}},
		{"puremodels flags databases", puremodels.Analyzer, map[string]string{
			"pkgs/models/order/order.go": "package order\n\nimport (\n\t_ \"database/sql\" // want `Models are plain data.*Models interface`\n\t_ \"github.com/waasi/fibril/pkgs/data/mongo\" // want `adapter, such as pkgs/mongo`\n\t_ \"go.mongodb.org/mongo-driver/v2/bson\" // want `Models are plain data`\n)\n",
			"pkgs/models/shared.go":      "package models\n\nimport _ \"database/sql/driver\" // want `Models are plain data`\n",
		}},
		{"pureviews allows the layout", pureviews.Analyzer, nil},
		{"pureviews flags impure imports and Deps", pureviews.Analyzer, map[string]string{
			"views/order/order.go": "package order\n\nimport (\n\t\"github.com/gofiber/fiber/v3\" // want `Views must not import Fiber`\n\n\t\"demo/pkgs/store\" // want `Views must not import implementations`\n\t\"demo/types\"\n)\n\nfunc Show(ctx fiber.Ctx, store store.Store, deps types.Deps) {} // want `Views must not use types.Deps`\n",
		}},
		{"storageimports allows adapters where they belong", storageimports.Analyzer, map[string]string{
			"pkgs/dropbox/dropbox.go":    "package dropbox\n\nimport _ \"github.com/aws/aws-sdk-go-v2/service/s3\"\n",
			"cmd/server/storage.go":      "package main\n\nimport _ \"github.com/waasi/fibril/pkgs/storage/disk\"\n\nfunc main() {}\n",
			"handlers/order/order.go":    "package order\n\nimport _ \"github.com/waasi/fibril/pkgs/storage/files\"\n",
			"handlers/order/old_test.go": "package order\n\nimport _ \"github.com/waasi/fibril/pkgs/storage/disk\"\n",
		}},
		{"storageimports flags providers", storageimports.Analyzer, map[string]string{
			"handlers/order/order.go": "package order\n\nimport (\n\t_ \"cloud.google.com/go/storage\" // want `Only cmd/ and pkgs/ may import a storage provider.*deps.Storage`\n\t_ \"github.com/aws/aws-sdk-go-v2/service/s3/types\" // want `storage provider`\n)\n",
			"views/order/order.go":    "package order\n\nimport _ \"github.com/waasi/fibril/pkgs/storage/disk\" // want `storage provider`\n",
		}},
		{"tested allows handlers with tests", tested.Analyzer, map[string]string{
			"handlers/user/types.go":     "package user\n\n" + fiberImport + "type UserHandler struct {\n\tGetUser fiber.Handler\n\tArchive fiber.Handler\n}\n",
			"handlers/user/user_test.go": "package user_test\n\nimport \"testing\"\n\nfunc TestGetUser(t *testing.T) {}\n\nfunc TestArchiveAsJSON(t *testing.T) {}\n",
		}},
		{"tested flags a package without tests", tested.Analyzer, map[string]string{
			"handlers/invoiceitem/types.go": "package invoiceitem // want `InvoiceItemHandler has no test for ListInvoiceItems, Archive. Run fibril g handler invoice_item list_invoice_items archive to generate a starting test, or add TestListInvoiceItems yourself with conventionstest`\n\n" + fiberImport + "type InvoiceItemHandler struct {\n\tListInvoiceItems fiber.Handler\n\tArchive fiber.Handler\n}\n",
			"handlers/user/user_test.go":    "package user\n\nimport \"testing\"\n\nfunc TestGetUser(t *testing.T) {}\n",
		}},
		{"tested prints commands only for names it can generate", tested.Analyzer, map[string]string{
			"handlers/report/types.go":   "package report // want `ReportHandler has no test for ExportCSV, Get_All. Run fibril g handler report export_csv to generate`\n\n" + fiberImport + "type ReportHandler struct {\n\tExportCSV fiber.Handler\n\tGet_All fiber.Handler\n}\n",
			"handlers/session/types.go":  "package session // want `SessionHandler has no test for Start_Now. Add TestStart_Now with conventionstest`\n\n" + fiberImport + "type SessionHandler struct {\n\tStart_Now fiber.Handler\n}\n",
			"handlers/user/user_test.go": "package user\n\nimport \"testing\"\n\nfunc TestGetUser(t *testing.T) {}\n",
		}},
		{"tested flags an action without a test", tested.Analyzer, map[string]string{
			"handlers/order/types.go":      "package order // want `OrderHandler has no test for Archive. Run fibril g handler order archive`\n\n" + fiberImport + "type OrderHandler struct {\n\tGetOrder fiber.Handler\n\tArchive fiber.Handler\n}\n",
			"handlers/order/order_test.go": "package order_test\n\nimport \"testing\"\n\nfunc TestGetOrder(t *testing.T) {}\n\nfunc TestArchived(t *testing.T) {}\n\nfunc helpArchive() {}\n",
			"handlers/user/user_test.go":   "package user\n\nimport \"testing\"\n\nfunc TestGetUser(t *testing.T) {}\n",
		}},
		{"viewformats allows the layout", viewformats.Analyzer, nil},
		{"viewformats flags formats without a view", viewformats.Analyzer, map[string]string{
			"handlers/user/get_user.go": "package user\n\nimport (\n\t\"github.com/gofiber/fiber/v3\"\n\t\"github.com/waasi/fibril/pkgs/conventions\"\n\n\t\"demo/types\"\n\tviews \"demo/views/user\"\n)\n\nfunc getUser(_ types.Deps) fiber.Handler {\n\treturn func(ctx fiber.Ctx) error {\n\t\treturn conventions.Render(ctx,\n\t\t\tconventions.HTML(views.ShowJSON(views.ShowData{})), // want `Render HTML from a view.*<View>HTML in views/user/html.templ`\n\t\t\tconventions.JSON(\"raw\"), // want `Render JSON from a view.*<View>JSON in views/user/json.go`\n\t\t)\n\t}\n}\n",
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			lintertest.Run(t, test.analyzer, test.changes)
		})
	}
}
