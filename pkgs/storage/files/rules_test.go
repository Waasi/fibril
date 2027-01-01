package files_test

import (
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage/files"
	"github.com/waasi/fibril/pkgs/storage/memory"
)

func startWith[T any]() (reason any) {
	defer func() { reason = recover() }()
	files.New[T](memory.New())
	return nil
}

type noTag struct {
	Cover models.StoredFile `json:"cover"`
}

type unknownKind struct {
	Cover models.StoredFile `json:"cover" file:"picture"`
}

type unknownRule struct {
	Cover models.StoredFile `json:"cover" file:"image,maximum=5MB"`
}

type wrongSize struct {
	Cover models.StoredFile `json:"cover" file:"image,max=5 potatoes"`
}

type tooLarge struct {
	Lines []struct {
		Cover *models.StoredFile `json:"cover" file:"video,max=6GB"`
	} `json:"lines"`
}

type noSize struct {
	Cover models.StoredFile `json:"cover" file:"image,max=0MB"`
}

type wrongType struct {
	Cover models.StoredFile `json:"cover" file:"image,types=png"`
}

type undetected struct {
	Cover models.StoredFile `json:"cover" file:"file,types=application/x-potato"`
}

type inMap struct {
	Covers map[string]models.StoredFile `json:"covers" file:"image"`
}

type inArray struct {
	Covers [2]models.StoredFile `json:"covers" file:"image"`
}

type inSlicePointer struct {
	Covers *[]models.StoredFile `json:"covers" file:"image"`
}

type inMapOfRows struct {
	Lines map[string]noFiles `json:"lines"`
}

type comment struct {
	Photo   models.StoredFile `json:"photo" file:"image"`
	Replies []comment         `json:"replies"`
}

type author struct {
	Photo models.StoredFile `json:"photo" file:"image"`
	Books []book            `json:"books"`
}

type book struct {
	Author *author `json:"author"`
}

type category struct {
	Name     string            `json:"name"`
	Names    map[string]string `json:"names"`
	Children []category        `json:"children"`
	Cover    models.StoredFile `json:"cover" file:"image"`
}

type tree struct {
	Children []tree            `json:"children"`
	Names    map[string]string `json:"names"`
}

type withTree struct {
	Cover models.StoredFile `json:"cover" file:"image"`
	Tree  tree              `json:"tree"`
}

type noFiles struct {
	Cover models.StoredFile `json:"cover" file:"image"`
	Title string            `json:"title"`
}

func TestWrongTagsStopTheApp(t *testing.T) {
	for want, reason := range map[string]any{
		`noTag.cover: add the tag file:"image"`:                                    startWith[noTag](),
		`unknownKind.cover: "picture" is not a kind of file`:                       startWith[unknownKind](),
		`unknownRule.cover: "maximum=5MB" is not a rule`:                           startWith[unknownRule](),
		`wrongSize.cover: "5 potatoes" is not a size`:                              startWith[wrongSize](),
		`tooLarge.lines.cover: "6GB" is not a size, from 1KB to 5GB, such as 10MB`: startWith[tooLarge](),
		`noSize.cover: "0MB" is not a size`:                                        startWith[noSize](),
		`wrongType.cover: "png" is not a type`:                                     startWith[wrongType](),
		`undetected.cover: "application/x-potato" is not a type`:                   startWith[undetected](),
		`inMap.covers: files can't be in a map`:                                    startWith[inMap](),
		`inArray.covers: files can't be in an array`:                               startWith[inArray](),
		`inSlicePointer.covers: files can't be in a pointer to a list`:             startWith[inSlicePointer](),
		`inMapOfRows.lines: files can't be in a map`:                               startWith[inMapOfRows](),
		`comment.replies: a model with files can't contain itself`:                 startWith[comment](),
		`author.books.author: a model with files can't contain itself`:             startWith[author](),
		`category.children: a model with files can't contain itself`:               startWith[category](),
	} {
		if err, isError := reason.(error); !isError || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %s", reason, want)
		}
	}
	if reason := startWith[noFiles](); reason != nil {
		t.Errorf("a valid model: %v", reason)
	}
	if reason := startWith[withTree](); reason != nil {
		t.Errorf("a model that contains itself without files: %v", reason)
	}
}

func TestInputsKnowWhatTheyAccept(t *testing.T) {
	want := files.Accepted{
		Types: "image/jpeg,image/png,image/webp,image/gif,image/avif,.jpg,.png,.webp,.gif,.avif", Maximum: 10 << 20,
		Hint: "Up to 10 MB: .jpg, .png, .webp, .gif, .avif",
	}
	if accepted := files.Accepts[noFiles]("cover"); accepted != want {
		t.Errorf("got %+v", accepted)
	}
	want = files.Accepted{Types: "image/png,.png", Maximum: 10 << 20, Hint: "Up to 10 MB: .png"}
	if accepted := files.Accepts[episode]("clips[*0]"); accepted != want {
		t.Errorf("a list: %+v", accepted)
	}
}
