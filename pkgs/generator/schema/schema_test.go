package schema

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestModelNames(t *testing.T) {
	for _, test := range []struct{ input, name, folder, plural, collection string }{
		{"invoice", "Invoice", "invoices", "Invoices", "invoices"},
		{"InvoiceItems", "InvoiceItem", "invoiceitems", "InvoiceItems", "invoiceItems"},
		{"person", "Person", "people", "People", "people"},
		{"api_key", "APIKey", "apikeys", "APIKeys", "apiKeys"},
		{"api_url", "APIURL", "apiurls", "APIURLs", "apiUrls"},
		{"a_b_test", "AbTest", "abtests", "AbTests", "abTests"},
	} {
		model, err := NewModel(test.input, "", nil)
		if err != nil || model.Name != test.name || model.Package != test.folder || model.Plural != test.plural || model.Collection != test.collection {
			t.Errorf("%s: %+v, %v", test.input, model, err)
		}
	}
	if model, err := NewModel("invoice", "bills", nil); err != nil || model.Collection != "bills" {
		t.Errorf("got %+v, %v", model, err)
	}
	for _, name := range []string{"", "9lives", "a/b", "model", "type", "error", "data", "dep", "form", "view", "component", "convention", "é"} {
		if _, err := NewModel(name, "", nil); !errors.Is(err, ErrInvalidModel) {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestFields(t *testing.T) {
	for spec, want := range map[string]string{
		"title":             "Title string `json:\"title\" bson:\"title\"`",
		"title:string!":     "Title string `json:\"title\" bson:\"title\" validate:\"required\"`",
		"notes:text?":       "Notes *string `json:\"notes\" bson:\"notes,omitempty\"`",
		"total:int":         "Total int `json:\"total\" bson:\"total\"`",
		"rate:float":        "Rate float64 `json:\"rate\" bson:\"rate\"`",
		"price:decimal?":    "Price *data.Decimal `json:\"price\" bson:\"price,omitempty\"`",
		"due_at:time":       "DueAt time.Time `json:\"dueAt\" bson:\"dueAt\"`",
		"token:id":          "Token data.ID `json:\"token\" bson:\"token\"`",
		"extra:map?":        "Extra map[string]any `json:\"extra\" bson:\"extra,omitempty\"`",
		"payload:any?":      "Payload any `json:\"payload\" bson:\"payload,omitempty\"`",
		"company:ref":       "CompanyID data.ID `json:\"companyId\" bson:\"companyId\"`",
		"company_id:ref!":   "CompanyID data.ID `json:\"companyId\" bson:\"companyId\" validate:\"required\"`",
		"watchers:[]ref":    "WatcherIDs []data.ID `json:\"watcherIds\" bson:\"watcherIds,omitempty\"`",
		"tags:[]string!":    "Tags []string `json:\"tags\" bson:\"tags,omitempty\" validate:\"required,min=1\"`",
		"lines:[]{sku}":     "Lines []OrderLine `json:\"lines\" bson:\"lines,omitempty\" validate:\"omitempty,dive\"`",
		"lines:[]{sku}!":    "Lines []OrderLine `json:\"lines\" bson:\"lines,omitempty\" validate:\"required,min=1,dive\"`",
		"extra:map!":        "Extra map[string]any `json:\"extra\" bson:\"extra,omitempty\" validate:\"required,min=1\"`",
		"cover:image?":      "Cover *data.File `json:\"cover\" bson:\"cover,omitempty\" file:\"image\"`",
		"audio:audio!":      "Audio data.File `json:\"audio\" bson:\"audio\" file:\"audio\" validate:\"required\"`",
		"clips:[]video":     "Clips []data.File `json:\"clips\" bson:\"clips,omitempty\" file:\"video\"`",
		"papers:[]FILE!":    "Papers []data.File `json:\"papers\" bson:\"papers,omitempty\" file:\"file\" validate:\"required,min=1\"`",
		"address:{street}?": "Address *OrderAddress `json:\"address\" bson:\"address,omitempty\"`",
	} {
		model, err := NewModel("order", "", []string{spec})
		if err != nil {
			t.Errorf("%s: %v", spec, err)
			continue
		}
		field := model.Fields[0]
		if got := field.Name + " " + field.Type + " " + field.Tag(); got != want {
			t.Errorf("%s:\n got %s\nwant %s", spec, got, want)
		}
	}
}

func TestSubdocuments(t *testing.T) {
	model, err := NewModel("order", "", []string{
		"address:{street:string!,geo:{lat:float,at:time}}",
		"lines:[]{product:ref,price:decimal,options:[]{name,value}}!",
		"company:ref",
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, group := range model.Subdocuments() {
		names = append(names, group.Name)
	}
	if want := "OrderAddress OrderAddressGeo OrderLine OrderLineOption"; strings.Join(names, " ") != want {
		t.Errorf("types: got %v, want %s", names, want)
	}
	if want := []string{"lines.productId", "companyId"}; !reflect.DeepEqual(model.Indexes(), want) {
		t.Errorf("indexes: got %v, want %v", model.Indexes(), want)
	}
	if !model.Uses("time.") || !model.Uses("data.") {
		t.Error("types inside subdocuments are not imported")
	}
	if model.Fields[2].Target != "Company" {
		t.Errorf("company refers to %s", model.Fields[2].Target)
	}
}

func TestUserModels(t *testing.T) {
	for hasClerkID, want := range map[bool][]string{
		false: {"Email string `json:\"email\" bson:\"email\" validate:\"required,email\"`"},
		true: {
			"Email string `json:\"email\" bson:\"email\" validate:\"omitempty,email\"`",
			"ClerkID string `json:\"clerkId\" bson:\"clerkId\"`",
		},
	} {
		model, err := NewUserModel(hasClerkID)
		if err != nil || model.Name != "User" || model.Package != "users" || model.Collection != "users" {
			t.Fatalf("got %+v, %v", model, err)
		}
		var fields []string
		for _, field := range model.Fields {
			fields = append(fields, field.Name+" "+field.Type+" "+field.Tag())
		}
		if !reflect.DeepEqual(fields, want) {
			t.Errorf("got %v", fields)
		}
		if unique := map[bool]string{false: "email", true: "clerkId"}[hasClerkID]; !reflect.DeepEqual(model.UniqueIndexes(), []string{unique}) || model.Indexes() != nil {
			t.Errorf("unique: %v, others: %v", model.UniqueIndexes(), model.Indexes())
		}
	}
}

func TestInvalidFields(t *testing.T) {
	for _, specs := range [][]string{
		{"title:strin"}, {"id:string"}, {"created_at:time"}, {"base:int"}, {"title", "title:text"}, {"9lives:int"}, {"x:int?!"}, {"x:int!?"},
		{"a:{}"}, {"a:{city:string"}, {"a:{city:string}}"}, {"a:{city,,zip}"}, {"a:{city:strin}"}, {"a:{city,city}"}, {":int"}, {"a:[][]int"},
	} {
		if _, err := NewModel("order", "", specs); !errors.Is(err, ErrInvalidField) {
			t.Errorf("%q: got %v", specs, err)
		}
	}
	if _, err := NewModel("order", "", []string{"lines:[]{id:id,qty:int}"}); err != nil {
		t.Errorf("id inside a subdocument: %v", err)
	}
	if _, err := NewModel("order", "", []string{"line:{a}", "lines:[]{b}"}); !errors.Is(err, ErrInvalidModel) {
		t.Errorf("two types called OrderLine: %v", err)
	}
	if _, err := NewModel("order", "", []string{"address:city:string"}); err == nil || !strings.Contains(err.Error(), "quote the argument") {
		t.Errorf("expanded braces: %v", err)
	}
}

func TestFieldsFollowTheEmailRulesOfAKeptModel(t *testing.T) {
	const source = "package users\n\ntype Contact struct {\n\tPhone string `validate:\"email\"`\n}\n\ntype User struct {\n\tdata.Record `bson:\",inline\"`\n\tEmail string `json:\"email\" validate:\"required,email\"`\n\tOther string `validate:\"omitempty,email\"`\n\tPhone string `json:\"phone\" validate:\"required\"`\n\tEmails []string `validate:\"email\"`\n}\n"
	model, err := NewModel("user", "", []string{"email:string", "other:string!", "phone:string", "emails:[]string", "missing:string!"})
	if err != nil {
		t.Fatal(err)
	}
	kept := model.WithRulesOf([]byte(source))
	for index, want := range []struct {
		kind       Kind
		isRequired bool
	}{{Email, true}, {Email, false}, {String, false}, {String, false}, {String, true}} {
		if field := kept.Fields[index]; field.Kind != want.kind || field.Required != want.isRequired {
			t.Errorf("%s: kind %d, required %t", field.Name, field.Kind, field.Required)
		}
	}
	if model.Fields[0].Kind != String {
		t.Error("the model it started from changed")
	}
}

func TestFilesFollowTheRulesOfAKeptModel(t *testing.T) {
	const source = "package episodes\n\ntype Episode struct {\n\tCover *data.File `json:\"cover\" bson:\"cover,omitempty\" file:\"image,max=5MB,public\"`\n" +
		"\tSlides data.File `file:\"file,types=application/pdf\"`\n\tOther string `file:\"image\"`\n\tTracks []EpisodeTrack `json:\"tracks\"`\n}\n\n" +
		"type EpisodeTrack struct {\n\tAudio data.File `json:\"audio\" file:\"audio,max=1GB\"`\n\tIntro data.File\n}\n"
	model, err := NewModel("episode", "", []string{"cover:image?", "slides:image", "other:string", "tracks:[]{audio:audio,intro:audio}"})
	if err != nil {
		t.Fatal(err)
	}
	kept := model.WithRulesOf([]byte(source))
	tracks := kept.Fields[3].Group.Fields
	for index, field := range []Field{kept.Fields[0], kept.Fields[1], kept.Fields[2], tracks[0], tracks[1]} {
		if want := []string{"image,max=5MB,public", "file,types=application/pdf", "", "audio,max=1GB", "audio"}[index]; field.Files != want {
			t.Errorf("%s: %q, want %q", field.Name, field.Files, want)
		}
	}
	if model.Fields[3].Group.Fields[0].Files != "audio" {
		t.Error("the model it started from changed")
	}
}

func TestModelsKnowWhetherTheyHaveFiles(t *testing.T) {
	for spec, want := range map[string]bool{"title:string": false, "cover:image?": true, "clips:[]video": true, "rows:[]{at:time,scan:file}": true} {
		if model, err := NewModel("episode", "", []string{spec}); err != nil || model.HasFiles() != want {
			t.Errorf("%s: %t, %v", spec, model.HasFiles(), err)
		}
	}
}

func TestKeptModelsRememberFilesThatPagesDoNotShow(t *testing.T) {
	const imports = "package episodes\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\n"
	for source, want := range map[string]bool{
		imports + "type Episode struct {\n\tTitle string\n\tCover *data.File `file:\"image\"`\n}\n":                                               true,
		imports + "type Episode struct {\n\tTitle string\n}\n\ntype Scan struct {\n\tPages []data.File\n}\n":                                      true,
		"package episodes\n\nimport store \"github.com/waasi/fibril/pkgs/data\"\n\ntype Episode struct {\n\tCover store.File\n}\n":                true,
		"package episodes\n\nimport \"github.com/waasi/fibril/pkgs/models\"\n\ntype Episode struct {\n\tCover models.StoredFile\n}\n":             true,
		imports + "// Cover was a data.File\ntype Episode struct {\n\tTitle string `json:\"data.File\"`\n\tID data.ID\n\tKind data.FileKind\n}\n": false,
		"package episodes\n\nimport \"os\"\n\nfunc open(file *os.File) {}\n\ntype Episode struct {\n\tTitle string\n}\n":                          false,
		"": false,
	} {
		model, err := NewModel("episode", "", []string{"title:string"})
		if err != nil {
			t.Fatal(err)
		}
		if kept := model.WithRulesOf([]byte(source)); kept.HasFiles() != want || kept.ShowsFiles() {
			t.Errorf("has files: %t, shows files: %t\n%s", kept.HasFiles(), kept.ShowsFiles(), source)
		}
	}
}
