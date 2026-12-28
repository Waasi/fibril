package roots

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
)

func seedFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		target := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRootsFollowTheFolders(t *testing.T) {
	root := t.TempDir()
	seed := map[string]string{
		"handlers/orderitem/types.go":  "package orderitem\n\ntype OrderItemHandler struct{}\n",
		"handlers/user/types.go":       "package user\n\ntype UserHandler struct{}\n",
		"handlers/shared/helper.go":    "package shared\n",
		"middlewares/logging/types.go": "package logging\n\ntype LoggingMiddleware struct{}\n",
	}
	seedFiles(t, root, seed)
	files, err := Files(root, "demo", models.NoDatabase)
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{}
	for _, file := range files {
		contents[file.Path] = string(file.Content)
		if !strings.HasPrefix(contents[file.Path], "// Code generated ") {
			t.Errorf("%s is not marked as generated", file.Path)
		}
	}
	wanted := map[string][]string{
		"handlers/types.go":    {"OrderItem orderitem.OrderItemHandler", "User      user.UserHandler"},
		"handlers/new.go":      {"orderitem.New(deps)", "user.New(deps)"},
		"middlewares/types.go": {"Logging logging.LoggingMiddleware"},
		"middlewares/new.go":   {"logging.New(deps)"},
		"routers/types.go":     {"type Routers struct {\n}"},
		"routers/new.go":       {"func (routers Routers) Register(app fiber.Router)"},
	}
	for path, texts := range wanted {
		for _, text := range texts {
			if !strings.Contains(contents[path], text) {
				t.Errorf("%s misses %q:\n%s", path, text, contents[path])
			}
		}
	}
	if strings.Contains(contents["handlers/types.go"], "shared") {
		t.Error("a folder without a handler struct was included")
	}
}

func TestDatabaseRootsFollowModelsAndMigrations(t *testing.T) {
	root := t.TempDir()
	seedFiles(t, root, map[string]string{
		"pkgs/models/orders/types.go":                       "package orders\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\ntype Order struct {\n\tdata.Record\n}\n\ntype OrderLine struct {\n\tdata.Record\n}\n",
		"pkgs/models/people/types.go":                       "package people\n\nimport plain \"github.com/waasi/fibril/pkgs/data\"\n\ntype Person struct {\n\tplain.Record\n}\n",
		"pkgs/models/people/store.go":                       "package people\n\ntype Store interface{}\n",
		"pkgs/models/money/types.go":                        "package money\n\ntype Money struct{}\n",
		"pkgs/mongo/orders.go":                              "package mongo\n\ntype OrderStore struct{}\n",
		"pkgs/mongo/people.go":                              "package mongo\n\ntype PersonStore struct{}\n",
		"pkgs/db/migrations/20260102150405_add_currency.go": "package migrations\n",
		"pkgs/db/migrations/migrations_test.go":             "package migrations\n",
	})
	contents := map[string]string{}
	files, err := Files(root, "demo", models.Mongo)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		contents[file.Path] = string(file.Content)
	}
	for _, path := range DatabasePaths(models.Mongo) {
		if !strings.HasPrefix(contents[path], "// Code generated ") {
			t.Errorf("%s is missing or not marked as generated", path)
		}
	}
	for path, texts := range map[string][]string{
		"types/models.go":           {"Orders() data.Store[orders.Order]", "People() people.Store"},
		"pkgs/mongo/models.go":      {"orders: NewOrderStore(database)", "models.people.CreateIndexes(ctx)"},
		"pkgs/db/migrations/all.go": {"\t\tmigration20260102150405,\n"},
	} {
		for _, text := range texts {
			if !strings.Contains(contents[path], text) {
				t.Errorf("%s misses %q:\n%s", path, text, contents[path])
			}
		}
		if strings.Contains(contents[path], "oney") || strings.Contains(contents[path], "OrderLine") {
			t.Errorf("%s lists a type that isn't a model:\n%s", path, contents[path])
		}
	}
	if err := os.Remove(filepath.Join(root, "pkgs/mongo/orders.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := Files(root, "demo", models.Mongo); !errors.Is(err, ErrMissingStore) || !strings.Contains(err.Error(), "fibril g model Order") {
		t.Errorf("a model without a store: %v", err)
	}
}

func TestEveryModelGetsATestForItsOwnFinders(t *testing.T) {
	root := t.TempDir()
	seed := map[string]string{"pkgs/mongo/shared_test.go": "package mongo_test\n\nfunc TestBillFindActive(t *testing.T) {}\n"}
	for folder, name := range map[string]string{"orders": "Order", "people": "Person", "bills": "Bill"} {
		seed["pkgs/models/"+folder+"/types.go"] = "package " + folder + "\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\ntype " + name + " struct {\n\tdata.Record\n}\n\ntype Store interface {\n\tdata.Store[" + name + "]\n\tFindActive()\n}\n"
		seed["pkgs/mongo/"+folder+".go"] = "package mongo\n\ntype " + name + "Store struct{}\n"
		seed["pkgs/mongo/"+folder+"_test.go"] = "package mongo_test\n"
	}
	seed["pkgs/mongo/people_test.go"] += "\nfunc TestFindActive(t *testing.T) {}\n"
	seedFiles(t, root, seed)
	files, err := Files(root, "demo", models.Mongo)
	if err != nil {
		t.Fatal(err)
	}
	var stubs []string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "_test.go") {
			stubs = append(stubs, file.Path)
		}
	}
	if len(stubs) != 1 || stubs[0] != "pkgs/mongo/orders_find_active_test.go" {
		t.Errorf("stubs %v", stubs)
	}
}
