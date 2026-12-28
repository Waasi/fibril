package roots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootsFollowTheFolders(t *testing.T) {
	root := t.TempDir()
	seed := map[string]string{
		"handlers/orderitem/types.go":  "package orderitem\n\ntype OrderItemHandler struct{}\n",
		"handlers/user/types.go":       "package user\n\ntype UserHandler struct{}\n",
		"handlers/shared/helper.go":    "package shared\n",
		"middlewares/logging/types.go": "package logging\n\ntype LoggingMiddleware struct{}\n",
	}
	for path, content := range seed {
		target := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Files(root, "demo")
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
