package filestest_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/disk"
	"github.com/waasi/fibril/pkgs/storage/files"
	"github.com/waasi/fibril/pkgs/storage/files/filestest"
	"github.com/waasi/fibril/pkgs/storage/memory"
)

type everyKind struct {
	Poster models.StoredFile  `json:"poster" file:"image,public"`
	Image  models.StoredFile  `json:"image" file:"image"`
	Audio  models.StoredFile  `json:"audio" file:"audio"`
	Video  *models.StoredFile `json:"video" file:"video"`
	File   models.StoredFile  `json:"file" file:"file"`
	Rows   []struct {
		Scan models.StoredFile `json:"scan" file:"file,types=image/webp|application/pdf,max=1KB"`
	} `json:"rows"`
}

type lastSaved struct{ document everyKind }

func (store *lastSaved) Create(_ context.Context, document everyKind) (everyKind, error) {
	store.document = document
	return document, nil
}

func (store *lastSaved) FindByID(context.Context, models.ID) (everyKind, error) {
	return store.document, nil
}

func (store *lastSaved) UpdateByID(_ context.Context, _ models.ID, document everyKind) (everyKind, error) {
	return document, nil
}

func (store *lastSaved) DeleteByID(context.Context, models.ID) error { return nil }

func sample() everyKind {
	file := models.StoredFile{Key: "files/anything", Name: "sample"}
	document := everyKind{Poster: file, Image: file, Audio: file, Video: &file, File: file}
	document.Rows = append(document.Rows, struct {
		Scan models.StoredFile `json:"scan" file:"file,types=image/webp|application/pdf,max=1KB"`
	}{file})
	return document
}

func TestEveryTypeHasASampleThatIsAccepted(t *testing.T) {
	for _, field := range []string{"image", "audio", "video", "file"} {
		for mediaType := range strings.SplitSeq(files.Accepts[everyKind](field).Types, ",") {
			if strings.HasPrefix(mediaType, ".") {
				continue
			}
			store := memory.New()
			request, content := filestest.SampleOf(t, field, mediaType)
			link, err := files.New[everyKind](store).Link(t.Context(), request)
			if err != nil {
				t.Errorf("%s: %v", mediaType, err)
				continue
			}
			filestest.Send(t, store, link, content)
			document := everyKind{}
			sent := models.StoredFile{Key: link.Key, Name: request.Name}
			switch field {
			case "image":
				document.Image = sent
			case "audio":
				document.Audio = sent
			case "video":
				document.Video = &sent
			case "file":
				document.File = sent
			}
			if _, err := files.New[everyKind](store).Create(t.Context(), &lastSaved{}, document); err != nil {
				t.Errorf("%s: %v", mediaType, err)
			}
		}
	}
}

type recorder struct {
	testing.TB
	problems []string
}

func (recorder *recorder) Errorf(format string, values ...any) {
	recorder.problems = append(recorder.problems, fmt.Sprintf(format, values...))
}

func (recorder *recorder) Error(values ...any) {
	recorder.problems = append(recorder.problems, fmt.Sprint(values...))
}

func TestSavedSamplesAreInStorageUntilTheyAreDeleted(t *testing.T) {
	onDisk, err := disk.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, store := range map[string]storage.Storage{"memory": memory.New(), "disk": onDisk} {
		records := &lastSaved{}
		saved := filestest.Save(t, store, records, sample())
		if saved.Rows[0].Scan.Type != "image/webp" || saved.Video.Type != "video/mp4" {
			t.Errorf("%s: %+v, %+v", name, saved.Rows[0].Scan, saved.Video)
		}
		filestest.ExpectStored(t, store, saved)
		if problems := problemsOf(t, func(t testing.TB) { filestest.ExpectGone(t, store, saved) }); len(problems) != 6 {
			t.Errorf("%s: files that are still there: %q", name, problems)
		}
		if err := files.New[everyKind](store).Delete(t.Context(), records, "1"); err != nil {
			t.Fatal(err)
		}
		filestest.ExpectGone(t, store, saved)
		if problems := problemsOf(t, func(t testing.TB) { filestest.ExpectStored(t, store, saved) }); len(problems) != 6 || !strings.HasPrefix(problems[5], "rows[0].scan: ") {
			t.Errorf("%s: files that are gone: %q", name, problems)
		}
	}
}

func TestRecordsWithoutFilesProveNothing(t *testing.T) {
	for _, expect := range []func(testing.TB, storage.Storage, everyKind){filestest.ExpectStored[everyKind], filestest.ExpectGone[everyKind]} {
		if problems := problemsOf(t, func(t testing.TB) { expect(t, memory.New(), everyKind{}) }); len(problems) != 1 {
			t.Errorf("got %q", problems)
		}
	}
}

func problemsOf(t *testing.T, check func(t testing.TB)) []string {
	t.Helper()
	recorder := &recorder{TB: t}
	check(recorder)
	return recorder.problems
}

func TestLinksAreLeftOut(t *testing.T) {
	store := memory.New()
	saved := filestest.Save(t, store, &lastSaved{}, sample())
	shown, err := files.New[everyKind](store).Show(t.Context(), saved)
	if err != nil || reflect.DeepEqual(shown, saved) || !reflect.DeepEqual(filestest.WithoutLinks(shown), saved) {
		t.Errorf("%v: got %+v, want %+v", err, shown, saved)
	}
}

func TestSamplesFitTheField(t *testing.T) {
	request, content := filestest.Sample[everyKind](t, "rows[0].scan")
	if request.Field != "rows[0].scan" || request.Type != "image/webp" || request.Name != "sample.webp" || request.Size != int64(len(content)) {
		t.Errorf("got %+v", request)
	}
}

func TestUploadsKeepTheTypeAndNameOfTheRecord(t *testing.T) {
	store := memory.New()
	document := everyKind{Image: models.StoredFile{Key: "files/a", Name: "cover.png", Type: "image/png"}, File: models.StoredFile{Key: "files/b", Name: "photo.png", Type: "image/png"}}
	saved := filestest.Save(t, store, &lastSaved{}, document)
	if saved.Image.Name != "cover.png" || saved.Image.Type != "image/png" {
		t.Errorf("an accepted type: %+v", saved.Image)
	}
	if saved.File.Name != "sample.pdf" || saved.File.Type != "application/pdf" {
		t.Errorf("a type the field refuses: %+v", saved.File)
	}
}
