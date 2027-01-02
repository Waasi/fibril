package files_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/files"
	"github.com/waasi/fibril/pkgs/storage/memory"
	"github.com/waasi/fibril/pkgs/storage/storagetest"
)

const (
	png  = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	jpeg = "\xff\xd8\xff\xe0\x00\x10JFIF"
	mp3  = "ID3\x03\x00\x00\x00\x00\x00\x0a"
)

type chapter struct {
	Title string            `json:"title"`
	Audio models.StoredFile `json:"audio" file:"audio"`
}

type base struct {
	Badge *models.StoredFile `json:"badge" file:"image"`
}

type episode struct {
	base
	ID       models.ID           `json:"id"`
	Title    string              `json:"title"`
	Cover    *models.StoredFile  `json:"cover" file:"image,max=1KB"`
	Avatar   *models.StoredFile  `json:"avatar" file:"image,public"`
	Notes    models.StoredFile   `json:"notes" file:"file"`
	Clips    []models.StoredFile `json:"clips" file:"image,types=image/png"`
	Chapters []chapter           `json:"chapters"`
	Bonus    *chapter            `json:"bonus"`
}

type episodes struct {
	saved   map[models.ID]episode
	failure error
	onSave  func()
}

func (store *episodes) write(document episode) (episode, error) {
	if store.onSave != nil {
		store.onSave()
	}
	if store.failure != nil {
		return episode{}, store.failure
	}
	store.saved[document.ID] = document
	return document, nil
}

func (store *episodes) Create(_ context.Context, document episode) (episode, error) {
	document.ID = models.ID(fmt.Sprint(len(store.saved) + 1))
	return store.write(document)
}

func (store *episodes) UpdateByID(_ context.Context, id models.ID, document episode) (episode, error) {
	document.ID = id
	return store.write(document)
}

func (store *episodes) FindByID(_ context.Context, id models.ID) (episode, error) {
	document, isKnown := store.saved[id]
	if !isKnown {
		return episode{}, models.ErrNotFound
	}
	return document, nil
}

func (store *episodes) DeleteByID(_ context.Context, id models.ID) error {
	if store.failure != nil {
		return store.failure
	}
	if _, isKnown := store.saved[id]; !isKnown {
		return models.ErrNotFound
	}
	delete(store.saved, id)
	return nil
}

type fixture struct {
	storage *memory.Storage
	files   files.Files[episode]
	store   *episodes
}

func newFixture() fixture {
	store := memory.New()
	return fixture{storage: store, files: files.New[episode](store), store: &episodes{saved: map[models.ID]episode{}}}
}

func (fixture fixture) upload(t *testing.T, field, name, mediaType, content string) *models.StoredFile {
	t.Helper()
	link, err := fixture.files.Link(t.Context(), files.Request{Field: field, Name: name, Type: mediaType, Size: int64(len(content))})
	if err != nil {
		t.Fatal(err)
	}
	if err := storagetest.Send(t.Context(), fixture.storage.Client(), link, []byte(content)); err != nil {
		t.Fatal(err)
	}
	return &models.StoredFile{Key: link.Key, Name: name}
}

func (fixture fixture) create(t *testing.T, document episode) episode {
	t.Helper()
	created, err := fixture.files.Create(t.Context(), fixture.store, document)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func (fixture fixture) holds(t *testing.T, want ...string) {
	t.Helper()
	if got := fixture.storage.Keys(); !reflect.DeepEqual(maps.Collect(keysOf(got)), maps.Collect(keysOf(want))) {
		t.Errorf("storage holds %v, want %v", got, want)
	}
}

func keysOf(keys []string) func(func(string, bool) bool) {
	return func(yield func(string, bool) bool) {
		for _, key := range keys {
			if !yield(key, true) {
				return
			}
		}
	}
}

func problemsOf(err error) map[string]string {
	var refused interface{ FieldErrors() map[string]string }
	if errors.As(err, &refused) {
		return refused.FieldErrors()
	}
	return nil
}

func TestSavedRecordsKeepTheDetailsOfTheirFiles(t *testing.T) {
	fixture := newFixture()
	cover := fixture.upload(t, "cover", "my cover.png", "image/png", png)
	intro := fixture.upload(t, "chapters.audio", "intro.mp3", "audio/mpeg", mp3)
	badge := fixture.upload(t, "badge", "badge.jpg", "image/jpeg", jpeg)
	cover.Size, cover.Type, cover.URL = 1, "text/html", "https://elsewhere.example"
	sent := episode{base: base{Badge: badge}, Title: "One", Cover: cover, Chapters: []chapter{{Title: "Intro", Audio: *intro}, {Title: "Silent"}}, Bonus: &chapter{Audio: *intro}}
	created := fixture.create(t, sent)
	for name, file := range map[string]models.StoredFile{"cover": *created.Cover, "badge": *created.Badge, "intro": created.Chapters[0].Audio, "bonus": created.Bonus.Audio} {
		if !strings.HasPrefix(file.Key, "files/") || file.URL != "" || time.Since(file.UploadedAt) > time.Minute || file.UploadedAt.Location() != time.UTC || !file.UploadedAt.Equal(file.UploadedAt.Truncate(time.Millisecond)) {
			t.Errorf("%s: %+v", name, file)
		}
	}
	if created.Cover.Name != "my cover.png" || created.Cover.Size != int64(len(png)) || created.Cover.Type != "image/png" || created.Badge.Type != "image/jpeg" {
		t.Errorf("cover %+v, badge %+v", created.Cover, created.Badge)
	}
	if !created.Chapters[1].Audio.IsZero() || created.Title != "One" {
		t.Errorf("got %+v", created)
	}
	if created.Chapters[0].Audio.Key == created.Bonus.Audio.Key {
		t.Error("two fields share one file")
	}
	if cover.Size != 1 || !strings.HasPrefix(sent.Chapters[0].Audio.Key, "uploads/") {
		t.Error("the document that was sent changed")
	}
	fixture.holds(t, created.Cover.Key, created.Badge.Key, created.Chapters[0].Audio.Key, created.Bonus.Audio.Key)
}

func TestPublicFilesAreKeptApart(t *testing.T) {
	fixture := newFixture()
	created := fixture.create(t, episode{Avatar: fixture.upload(t, "avatar", "me.png", "image/png", png), Cover: fixture.upload(t, "cover", "a.png", "image/png", png)})
	shown, err := fixture.files.Show(t.Context(), created)
	if err != nil {
		t.Fatal(err)
	}
	if shown.Avatar.URL != "/storage/"+created.Avatar.Key || !storage.IsPublic(created.Avatar.Key) {
		t.Errorf("avatar %+v", shown.Avatar)
	}
	if !strings.HasPrefix(shown.Cover.URL, "https://storage.test/"+created.Cover.Key+"?") || created.Cover.URL != "" || shown.Title != created.Title {
		t.Errorf("cover %+v, before %+v", shown.Cover, created.Cover)
	}
}

func TestPublicFilesUseTheirOwnAddress(t *testing.T) {
	t.Setenv("STORAGE_PUBLIC_URL", "https://media.example.com")
	fixture := newFixture()
	created := fixture.create(t, episode{Avatar: fixture.upload(t, "avatar", "me.png", "image/png", png)})
	shown, err := fixture.files.ShowAll(t.Context(), []episode{created, {}})
	if err != nil || len(shown) != 2 || shown[0].Avatar.URL != "https://media.example.com/"+created.Avatar.Key {
		t.Errorf("got %+v, %v", shown, err)
	}
}

func TestDownloadsUseTheOriginalName(t *testing.T) {
	fixture := newFixture()
	name := "añ\"o\r\nSet-Cookie: a=b/../2026.txt"
	created := fixture.create(t, episode{Notes: *fixture.upload(t, "notes", name, "text/plain", "hello"), Cover: fixture.upload(t, "cover", "a.png", "image/png", png)})
	if created.Notes.Name != "2026.txt" {
		t.Errorf("the name is %q", created.Notes.Name)
	}
	for want, key := range map[string]string{`attachment; filename=2026.txt`: created.Notes.Key, "inline; filename=a.png": created.Cover.Key} {
		address, err := fixture.storage.Download(t.Context(), key, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		response, err := fixture.storage.Client().Get(address)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if got := response.Header.Get("Content-Disposition"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestNamesAreSafeInHeaders(t *testing.T) {
	fixture := newFixture()
	for name, want := range map[string][2]string{
		`my "best" file.txt`:         {`my "best" file.txt`, `attachment; filename="my \"best\" file.txt"`},
		"año.txt":                    {"año.txt", "attachment; filename*=utf-8''a%C3%B1o.txt"},
		"a\x00\r\nb.txt":             {"ab.txt", "attachment; filename=ab.txt"},
		`C:\Users\Ada\notes.txt`:     {"notes.txt", "attachment; filename=notes.txt"},
		"..":                         {"file.txt", "attachment; filename=file.txt"},
		"":                           {"file.txt", "attachment; filename=file.txt"},
		strings.Repeat("ñ", 300):     {strings.Repeat("ñ", 200), "attachment; filename*=utf-8''" + strings.Repeat("%C3%B1", 200)},
		"bad \xff text\u202Etxt.txt": {"bad  texttxt.txt", `attachment; filename="bad  texttxt.txt"`},
	} {
		created := fixture.create(t, episode{Notes: *fixture.upload(t, "notes", name, "text/plain", "hello")})
		if created.Notes.Name != want[0] {
			t.Errorf("%q is saved as %q", name, created.Notes.Name)
		}
		address, err := fixture.storage.Download(t.Context(), created.Notes.Key, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		response, err := fixture.storage.Client().Get(address)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if got := response.Header.Get("Content-Disposition"); got != want[1] {
			t.Errorf("%q is sent as %s", name, got)
		}
	}
}

func TestLinksCheckTheLimitsOfTheField(t *testing.T) {
	fixture := newFixture()
	for name, test := range map[string]struct {
		request files.Request
		want    string
	}{
		"too large":        {files.Request{Field: "cover", Name: "a.png", Type: "image/png", Size: 1025}, "Cover must be at most 1 KB."},
		"empty":            {files.Request{Field: "cover", Name: "a.png", Type: "image/png"}, "Cover is empty."},
		"negative size":    {files.Request{Field: "cover", Name: "a.png", Type: "image/png", Size: -1}, "Cover is empty."},
		"another type":     {files.Request{Field: "clips", Name: "a.jpg", Type: "image/jpeg", Size: 5}, "Clips must be a .png file."},
		"a web page":       {files.Request{Field: "notes", Name: "a.html", Type: "text/html", Size: 5}, "Notes must be one of: .pdf, "},
		"an unknown field": {files.Request{Field: "title", Name: "a.png", Type: "image/png", Size: 5}, "There is no field for files called title."},
		"no field":         {files.Request{Name: "a.png", Type: "image/png", Size: 5}, "There is no field for files called"},
	} {
		link, err := fixture.files.Link(t.Context(), test.request)
		if message := problemsOf(err)[test.request.Field]; !strings.HasPrefix(message, test.want) || len(link.Parts) != 0 {
			t.Errorf("%s: %q, %v", name, message, err)
		}
	}
	for _, field := range []string{"chapters[0].audio", "chapters[3].audio", "chapters.audio", "bonus.audio"} {
		if _, err := fixture.files.Link(t.Context(), files.Request{Field: field, Name: "a.mp3", Type: "audio/mp3", Size: 5}); err != nil {
			t.Errorf("%s: %v", field, err)
		}
	}
	fixture.holds(t)
}

func TestFilesThatDoNotMatchAreNotKept(t *testing.T) {
	for name, test := range map[string]struct {
		field, name, mediaType, content, want string
	}{
		"a page called an image": {"cover", "a.png", "image/png", "<html><script>alert(1)</script></html>", "Cover is called a .png file, but its content is something else."},
		"a program":              {"notes", "a.pdf", "application/pdf", "\x7fELF\x02\x01\x01", "Notes is called a .pdf file, but its content is something else."},
		"another image":          {"clips", "a.png", "image/png", jpeg, "Clips is called a .png file, but its content is something else."},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newFixture()
			sent := fixture.upload(t, test.field, test.name, test.mediaType, test.content)
			document, path := episode{}, test.field
			switch test.field {
			case "cover":
				document.Cover = sent
			case "notes":
				document.Notes = *sent
			case "clips":
				document.Clips, path = []models.StoredFile{*sent}, "clips[0]"
			}
			_, err := fixture.files.Create(t.Context(), fixture.store, document)
			if problems := problemsOf(err); len(problems) != 1 || !strings.HasPrefix(problems[path], test.want) {
				t.Errorf("got %v, %v", problems, err)
			}
			if len(fixture.store.saved) != 0 {
				t.Error("the record was saved")
			}
			fixture.holds(t)
		})
	}
}

func TestLinksOfOneFieldDoNotOpenAnother(t *testing.T) {
	fixture := newFixture()
	notes := fixture.upload(t, "notes", "a.txt", "text/plain", "hello")
	_, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: notes})
	if message := problemsOf(err)["cover"]; !strings.HasPrefix(message, "Cover must be one of: .jpg") {
		t.Errorf("got %q, %v", message, err)
	}
	fixture.holds(t)
}

func TestLimitsAreCheckedAgainWhenTheRecordIsSaved(t *testing.T) {
	fixture := newFixture()
	large := fixture.upload(t, "avatar", "a.png", "image/png", png+strings.Repeat("x", 1024))
	good := fixture.upload(t, "avatar", "b.png", "image/png", png)
	_, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: large, Avatar: good})
	if message := problemsOf(err)["cover"]; message != "Cover must be at most 1 KB." {
		t.Errorf("got %q, %v", message, err)
	}
	fixture.holds(t, good.Key)
	if _, err := fixture.files.Create(t.Context(), fixture.store, episode{Avatar: good}); err != nil {
		t.Errorf("the other file can't be sent again: %v", err)
	}
}

func TestOnlyUploadsCanBeAttached(t *testing.T) {
	fixture := newFixture()
	first := fixture.create(t, episode{Cover: fixture.upload(t, "cover", "a.png", "image/png", png), Avatar: fixture.upload(t, "avatar", "b.png", "image/png", png)})
	for name, key := range map[string]string{
		"another record's file": first.Cover.Key, "no file": storage.NewUploadKey(5), "nonsense": "../../etc/passwd", "a file never uploaded": storage.NewKey(false),
	} {
		_, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: &models.StoredFile{Key: key, Name: "a.png"}})
		if message := problemsOf(err)["cover"]; message != "Cover has to be uploaded again." {
			t.Errorf("%s: %q, %v", name, message, err)
		}
	}
	changed := first
	changed.Cover = first.Avatar
	if _, err := fixture.files.Update(t.Context(), fixture.store, first.ID, first, changed); problemsOf(err)["cover"] == "" {
		t.Errorf("a file moved to another field: %v", err)
	}
	fixture.holds(t, first.Cover.Key, first.Avatar.Key)
}

func TestReplacedAndRemovedFilesAreDeleted(t *testing.T) {
	fixture := newFixture()
	first, second := fixture.upload(t, "clips", "1.png", "image/png", png), fixture.upload(t, "clips", "2.png", "image/png", png)
	created := fixture.create(t, episode{
		Cover: fixture.upload(t, "cover", "a.png", "image/png", png), Avatar: fixture.upload(t, "avatar", "b.png", "image/png", png),
		Clips: []models.StoredFile{*first, *second},
	})
	changed := created
	changed.Cover, changed.Avatar = fixture.upload(t, "cover", "new.jpg", "image/jpeg", jpeg), nil
	changed.Clips = []models.StoredFile{{Key: created.Clips[1].Key, Name: "forged", Size: 1}}
	updated, err := fixture.files.Update(t.Context(), fixture.store, created.ID, created, changed)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Cover.Name != "new.jpg" || updated.Clips[0] != created.Clips[1] {
		t.Errorf("got %+v", updated)
	}
	fixture.holds(t, updated.Cover.Key, created.Clips[1].Key)
}

func TestFilesSomeoneElseStillUsesAreKept(t *testing.T) {
	fixture := newFixture()
	created := fixture.create(t, episode{Cover: fixture.upload(t, "cover", "a.png", "image/png", png)})
	changed := created
	changed.Cover = nil
	store := &rewritten{episodes: fixture.store, by: created}
	if _, err := fixture.files.Update(t.Context(), store, created.ID, created, changed); err != nil {
		t.Fatal(err)
	}
	fixture.holds(t, created.Cover.Key)
}

type rewritten struct {
	*episodes
	by episode
}

func (store *rewritten) FindByID(context.Context, models.ID) (episode, error) {
	return store.by, nil
}

func TestRecordsThatAreNotSavedLeaveNoFiles(t *testing.T) {
	for name, failure := range map[string]error{
		"duplicate": models.ErrDuplicate, "deleted meanwhile": models.ErrNotFound, "invalid": fmt.Errorf("too many digits: %w", models.ErrRefused),
	} {
		fixture := newFixture()
		cover := fixture.upload(t, "cover", "a.png", "image/png", png)
		fixture.store.failure = failure
		if _, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: cover}); !errors.Is(err, failure) {
			t.Errorf("%s: %v", name, err)
		}
		fixture.holds(t, cover.Key)
	}
}

func TestFilesStayWhenTheRecordMayHaveBeenSaved(t *testing.T) {
	fixture := newFixture()
	cover := fixture.upload(t, "cover", "a.png", "image/png", png)
	fixture.store.failure = context.DeadlineExceeded
	if _, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: cover}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if keys := fixture.storage.Keys(); len(keys) != 2 {
		t.Errorf("storage holds %v", keys)
	}
}

func TestDeletedRecordsTakeTheirFiles(t *testing.T) {
	fixture := newFixture()
	created := fixture.create(t, episode{Cover: fixture.upload(t, "cover", "a.png", "image/png", png), Avatar: fixture.upload(t, "avatar", "b.png", "image/png", png)})
	fixture.store.failure = context.DeadlineExceeded
	if err := fixture.files.Delete(t.Context(), fixture.store, created.ID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	fixture.holds(t, created.Cover.Key, created.Avatar.Key)
	fixture.store.failure = nil
	if err := fixture.files.Delete(t.Context(), fixture.store, created.ID); err != nil {
		t.Fatal(err)
	}
	fixture.holds(t)
	if err := fixture.files.Delete(t.Context(), fixture.store, created.ID); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("a record that is gone: %v", err)
	}
}

type slowToSign struct {
	*memory.Storage
	arrived chan struct{}
	open    chan struct{}
}

func (store slowToSign) Download(ctx context.Context, key string, _ time.Duration) (string, error) {
	store.arrived <- struct{}{}
	select {
	case <-store.open:
		return "https://storage.test/" + key, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestLinksOfAListAreMadeAtTheSameTime(t *testing.T) {
	store := slowToSign{memory.New(), make(chan struct{}), make(chan struct{})}
	var documents []episode
	for _, key := range []string{"files/one", "files/two", "files/three"} {
		documents = append(documents, episode{Cover: &models.StoredFile{Key: key}})
	}
	go func() {
		for range documents {
			<-store.arrived
		}
		close(store.open)
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	shown, err := files.New[episode](store).ShowAll(ctx, documents)
	if err != nil || len(shown) != len(documents) {
		t.Fatalf("got %+v, %v", shown, err)
	}
	for index, document := range shown {
		if document.Cover.URL != "https://storage.test/"+documents[index].Cover.Key {
			t.Errorf("%d is %+v", index, document.Cover)
		}
	}
}

type stuck struct {
	*memory.Storage
	failure error
}

func (store stuck) Delete(context.Context, string) error { return store.failure }

func TestRecordsAreSavedEvenIfOldFilesStay(t *testing.T) {
	fixture := newFixture()
	fixture.files = files.New[episode](stuck{fixture.storage, errors.New("storage is down")})
	created := fixture.create(t, episode{Cover: fixture.upload(t, "cover", "a.png", "image/png", png)})
	if err := fixture.files.Delete(t.Context(), fixture.store, created.ID); err != nil {
		t.Errorf("deleting: %v", err)
	}
	if len(fixture.store.saved) != 0 {
		t.Error("the record is still there")
	}
}

type unreachable struct {
	*memory.Storage
}

func (unreachable) Check(context.Context, string) (storage.Stored, error) {
	return storage.Stored{}, context.DeadlineExceeded
}

func TestStorageProblemsAreNotTheUsersFault(t *testing.T) {
	fixture := newFixture()
	fixture.files = files.New[episode](unreachable{fixture.storage})
	cover := fixture.upload(t, "cover", "a.png", "image/png", png)
	_, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: cover})
	if !errors.Is(err, context.DeadlineExceeded) || problemsOf(err) != nil {
		t.Errorf("got %v", err)
	}
	fixture.holds(t)
}

type fullAfterOne struct {
	*memory.Storage
	failure error
	copies  *int
}

func (store fullAfterOne) Keep(ctx context.Context, stored storage.Stored, kept storage.Kept) error {
	if *store.copies++; *store.copies > 1 {
		return store.failure
	}
	return store.Storage.Keep(ctx, stored, kept)
}

func TestFilesAlreadyCopiedAreRemovedWhenTheNextOneFails(t *testing.T) {
	for name, test := range map[string]struct {
		failure error
		problem string
	}{
		"changed meanwhile": {storage.ErrChanged, "Clips has to be uploaded again."},
		"storage is slow":   {context.DeadlineExceeded, ""},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newFixture()
			copies := 0
			fixture.files = files.New[episode](fullAfterOne{fixture.storage, test.failure, &copies})
			first, second := fixture.upload(t, "clips", "1.png", "image/png", png), fixture.upload(t, "clips", "2.png", "image/png", png)
			_, err := fixture.files.Create(t.Context(), fixture.store, episode{Clips: []models.StoredFile{*first, *second}})
			if err == nil || problemsOf(err)["clips[1]"] != test.problem || test.problem == "" && !errors.Is(err, test.failure) {
				t.Errorf("got %v", err)
			}
			if copies != 2 || len(fixture.store.saved) != 0 {
				t.Errorf("%d copies, saved %v", copies, fixture.store.saved)
			}
			fixture.holds(t, first.Key, second.Key)
		})
	}
}

func TestUploadsThatChangedAreLogged(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	fixture := newFixture()
	copies := 1
	fixture.files = files.New[episode](fullAfterOne{fixture.storage, fmt.Errorf("%w: version 2", storage.ErrChanged), &copies})
	cover := fixture.upload(t, "cover", "a.png", "image/png", png)
	if _, err := fixture.files.Create(t.Context(), fixture.store, episode{Cover: cover}); problemsOf(err)["cover"] == "" {
		t.Errorf("got %v", err)
	}
	if !strings.Contains(logged.String(), cover.Key) || !strings.Contains(logged.String(), "version 2") {
		t.Errorf("logged %q", logged.String())
	}
}

type unreadable struct {
	*episodes
}

func (unreadable) FindByID(context.Context, models.ID) (episode, error) {
	return episode{}, context.DeadlineExceeded
}

func TestReplacedFilesStayWhenTheRecordCannotBeReadAgain(t *testing.T) {
	fixture := newFixture()
	created := fixture.create(t, episode{Cover: fixture.upload(t, "cover", "a.png", "image/png", png)})
	changed := created
	changed.Cover = nil
	updated, err := fixture.files.Update(t.Context(), unreadable{fixture.store}, created.ID, created, changed)
	if err != nil || updated.Cover != nil {
		t.Errorf("got %+v, %v", updated, err)
	}
	fixture.holds(t, created.Cover.Key)
}
