package models

import (
	"errors"
	"slices"
	"testing"
)

func mustResource(t *testing.T, name string) Resource {
	t.Helper()
	resource, err := ParseResource(name)
	if err != nil {
		t.Fatal(err)
	}
	return resource
}

func TestResourceNames(t *testing.T) {
	tests := []struct{ input, folder, typeName, collection string }{
		{"user", "user", "User", "users"},
		{"orders", "orders", "Orders", "orders"},
		{"order_item", "orderitem", "OrderItem", "order_items"},
		{"OrderItem", "orderitem", "OrderItem", "order_items"},
		{"order-item", "orderitem", "OrderItem", "order_items"},
		{"category", "category", "Category", "categories"},
		{"address", "address", "Address", "addresses"},
		{"status", "status", "Status", "statuses"},
		{"day", "day", "Day", "days"},
		{"HTTPLog", "httplog", "HttpLog", "http_logs"},
		{"person", "person", "Person", "persons"},
		{"data", "data", "Data", "datas"},
	}
	for _, test := range tests {
		resource := mustResource(t, test.input)
		if resource.Package() != test.folder || resource.Type() != test.typeName || resource.Collection() != test.collection {
			t.Errorf("%s: got %s %s %s", test.input, resource.Package(), resource.Type(), resource.Collection())
		}
	}
}

func TestModelResourcesUseNaturalPlurals(t *testing.T) {
	person, err := ParseModelResource("person")
	if err != nil {
		t.Fatal(err)
	}
	action, err := ParseAction(person, "list_people")
	if err != nil || action.Route() != (Route{"GET", "/people"}) {
		t.Errorf("got %v %v", action.Route(), err)
	}
}

func TestComponentsAreReservedOnlyInProjectsWithModels(t *testing.T) {
	if _, err := ParseResource("components"); err != nil {
		t.Errorf("without models: %v", err)
	}
	if _, err := ParseModelResource("components"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("with models: %v", err)
	}
}

func TestInvalidResources(t *testing.T) {
	for _, name := range []string{"", "9lives", "../user", "a b", "type", "string", "types", "handlers", "new", "go_to", "user_"} {
		if _, err := ParseResource(name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestActionConventions(t *testing.T) {
	tests := []struct{ resource, action, field, view, method, path string }{
		{"user", "list_users", "ListUsers", "Index", "GET", "/users"},
		{"user", "get_user", "GetUser", "Show", "GET", "/users/:id"},
		{"user", "create_user", "CreateUser", "Create", "POST", "/users"},
		{"user", "update_user", "UpdateUser", "Update", "PUT", "/users/:id"},
		{"user", "delete_user", "DeleteUser", "Delete", "DELETE", "/users/:id"},
		{"user", "archive", "Archive", "Archive", "POST", "/users/:id/archive"},
		{"user", "get_invoice", "GetInvoice", "GetInvoice", "POST", "/users/:id/get_invoice"},
		{"orders", "index", "Index", "Index", "GET", "/orders"},
		{"orders", "show", "Show", "Show", "GET", "/orders/:id"},
		{"orders", "get_order", "GetOrder", "Show", "GET", "/orders/:id"},
		{"person", "list_persons", "ListPersons", "Index", "GET", "/persons"},
		{"order_item", "ListOrderItems", "ListOrderItems", "Index", "GET", "/order_items"},
	}
	for _, test := range tests {
		action, err := ParseAction(mustResource(t, test.resource), test.action)
		if err != nil {
			t.Fatal(err)
		}
		if action.Field() != test.field || action.View() != test.view || action.Route() != (Route{test.method, test.path}) {
			t.Errorf("%s %s: got %s %s %v", test.resource, test.action, action.Field(), action.View(), action.Route())
		}
	}
}

func TestInvalidActions(t *testing.T) {
	for _, name := range []string{"new", "types", "select", "open_windows", "run_test", "a/b", ""} {
		if _, err := ParseAction(mustResource(t, "user"), name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestParseRoute(t *testing.T) {
	route, err := ParseRoute("PATCH /users/:id/email")
	if err != nil || route != (Route{"PATCH", "/users/:id/email"}) || !route.HasID() {
		t.Errorf("got %v, %v", route, err)
	}
	for _, text := range []string{"", "GET", "get /users", "GET users", "GET /a b", "FETCH /a", "GET /\"a"} {
		if _, err := ParseRoute(text); !errors.Is(err, ErrInvalidRoute) {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

func TestParseFormats(t *testing.T) {
	formats, err := ParseFormats([]string{"xml", " HTML", "xml"})
	if err != nil || !slices.Equal(formats, []Format{HTML, XML}) {
		t.Errorf("got %v, %v", formats, err)
	}
	for _, names := range [][]string{nil, {"yaml"}, {""}} {
		if _, err := ParseFormats(names); !errors.Is(err, ErrUnknownFormat) {
			t.Errorf("%v: got %v", names, err)
		}
	}
}

func TestEmailNames(t *testing.T) {
	email, err := ParseEmail("PasswordReset")
	if err != nil || email.Name() != "password_reset" || email.Type() != "PasswordReset" || email.Function() != "SendPasswordReset" || email.View() != "passwordResetHTML" {
		t.Errorf("got %+v, %v", email, err)
	}
	if want := []string{"views/mailers/password_reset.go", "views/mailers/password_reset.templ", "views/mailers/password_reset_templ.go", "views/mailers/password_reset_test.go"}; !slices.Equal(email.Paths(), want) {
		t.Errorf("got %v", email.Paths())
	}
	for _, name := range []string{"", "9lives", "a/b", "../up", "layout", "Layout", "welcome_test", "welcome_templ", "WelcomeTempl", "release-windows", "type", "é"} {
		if _, err := ParseEmail(name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: got %v", name, err)
		}
	}
	if _, err := ParseResource("mailers"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("a resource could write into the emails: %v", err)
	}
}
