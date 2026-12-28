package inflect

import (
	"strings"
	"testing"
)

func TestForms(t *testing.T) {
	for _, test := range []struct{ name, pascal, camel, snake, joined string }{
		{"company_id", "CompanyID", "companyId", "company_id", "companyid"},
		{"InvoiceItem", "InvoiceItem", "invoiceItem", "invoice_item", "invoiceitem"},
		{"HTTPServerID", "HTTPServerID", "httpServerId", "http_server_id", "httpserverid"},
		{"due-at", "DueAt", "dueAt", "due_at", "dueat"},
		{"watcher_ids", "WatcherIDs", "watcherIds", "watcher_ids", "watcherids"},
		{"APIURL", "APIURL", "apiUrl", "api_url", "apiurl"},
		{"HTTPSSHKey", "HTTPSSHKey", "httpSshKey", "http_ssh_key", "httpsshkey"},
		{"watcherIDs", "WatcherIDs", "watcherIds", "watcher_ids", "watcherids"},
		{"line2", "Line2", "line2", "line2", "line2"},
	} {
		if Pascal(test.name) != test.pascal || Camel(test.name) != test.camel || Snake(test.name) != test.snake || Joined(test.name) != test.joined {
			t.Errorf("%s: %s %s %s %s", test.name, Pascal(test.name), Camel(test.name), Snake(test.name), Joined(test.name))
		}
	}
}

func TestCanonicalNamesSurviveBecomingTypes(t *testing.T) {
	parts := []string{"a", "b", "s", "id", "ids", "api", "url", "urls", "https", "ssh", "test", "x2", "status", "company", "movies"}
	for _, first := range parts {
		for _, second := range parts {
			for _, third := range append(parts, "") {
				name := strings.Trim(first+"_"+second+"_"+third, "_")
				canonical := Canonical(name)
				if again := Canonical(canonical); again != canonical || Snake(Pascal(canonical)) != canonical {
					t.Errorf("%s: %s, then %s", name, canonical, again)
				}
			}
		}
	}
}

func TestNumbers(t *testing.T) {
	for singular, plural := range map[string]string{
		"order": "orders", "company": "companies", "day": "days", "address": "addresses", "status": "statuses",
		"box": "boxes", "branch": "branches", "person": "people", "news": "news", "invoice_item": "invoice_items",
		"pie": "pies", "house": "houses", "expense": "expenses", "quiz": "quizzes",
		"movie": "movies", "cookie": "cookies", "calorie": "calories", "cache": "caches", "alias": "aliases", "canvas": "canvases",
		"analysis": "analyses", "hero": "heroes", "menu": "menus", "use": "uses", "sms": "sms", "api": "apis", "sku": "skus",
		"schema": "schemas", "photo": "photos", "database": "databases", "license": "licenses", "bus": "buses", "category": "categories",
	} {
		if got := Singular(plural); got != singular {
			t.Errorf("Singular(%s) = %s, want %s", plural, got, singular)
		}
		if got := Plural(singular); got != plural {
			t.Errorf("Plural(%s) = %s, want %s", singular, got, plural)
		}
		if got := Plural(plural); got != plural {
			t.Errorf("Plural(%s) = %s, want no change", plural, got)
		}
		if got := Singular(singular); got != singular {
			t.Errorf("Singular(%s) = %s, want no change", singular, got)
		}
	}
	for plural, singular := range map[string]string{"orders": "order", "companies": "company", "addresses": "address", "people": "person", "boxes": "box", "pies": "pie", "houses": "house", "sizes": "size", "statuses": "status"} {
		if got := Singular(plural); got != singular {
			t.Errorf("Singular(%s) = %s, want %s", plural, got, singular)
		}
	}
}

func TestLabels(t *testing.T) {
	for field, want := range map[string]string{"title": "Title", "dueAt": "Due at", "companyId": "Company", "companyIds": "Companies", "watcherIds": "Watchers", "tags[2]": "Tags", "Id": "Id"} {
		if got := Label(field); got != want {
			t.Errorf("%s: got %q, want %q", field, got, want)
		}
	}
}

func TestMentionsMatchesWholeWords(t *testing.T) {
	for name, want := range map[string]bool{
		"TestGetUser": true, "TestGetUserAsJSON": true, "TestGetUser_missing": true, "TestGetUsers": false, "TestGetUsersThenGetUser": true, "TestShow": false, "": false,
	} {
		if got := Mentions(name, "GetUser"); got != want {
			t.Errorf("%s: got %t", name, got)
		}
	}
}
