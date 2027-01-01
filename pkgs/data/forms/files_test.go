package forms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

type chapter struct {
	Title string    `json:"title"`
	Audio data.File `json:"audio"`
}

type episode struct {
	data.Record
	Title    string      `json:"title"`
	Cover    *data.File  `json:"cover"`
	Audio    data.File   `json:"audio" validate:"required"`
	Clips    []data.File `json:"clips"`
	Chapters []chapter   `json:"chapters"`
}

func stored(key, name string) data.File {
	return data.File{Key: key, Name: name, Size: 12, Type: "image/png", UploadedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func savedEpisode() episode {
	cover := stored("files/cover", "cover.png")
	return episode{
		Title: "One", Cover: &cover, Audio: stored("files/audio", "audio.mp3"),
		Clips:    []data.File{stored("files/first", "first.mp4"), stored("files/second", "second.mp4")},
		Chapters: []chapter{{Title: "Intro", Audio: stored("files/intro", "intro.mp3")}},
	}
}

func parseEpisode(t *testing.T, mediaType, body string, current episode) (episode, State) {
	t.Helper()
	received, state, err := Parse(mediaType, []byte(body), current)
	if err != nil {
		t.Fatal(err)
	}
	return received, state
}

func TestFilesThatDidNotChangeKeepTheirDetails(t *testing.T) {
	current := savedEpisode()
	form := Fill(current).Form()
	for _, name := range []string{"cover.size", "cover.type", "cover.url", "clips[0].size"} {
		if form.Has(name) {
			t.Errorf("the form sends %s", name)
		}
		form.Set(name, "999")
	}
	content, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	for mediaType, body := range map[string]string{formMediaType: form.Encode(), jsonMediaType: string(content)} {
		if received, state := parseEpisode(t, mediaType, body, current); !state.IsValid() || !reflect.DeepEqual(received, current) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", mediaType, state.Errors(), received, current)
		}
	}
}

func TestOnlyTheKeyAndNameOfNewFilesAreRead(t *testing.T) {
	uploaded := data.File{Key: "uploads/new", Name: "new.png"}
	want := savedEpisode()
	want.Cover, want.Audio = &uploaded, uploaded
	want.Clips = []data.File{want.Clips[1], uploaded}
	want.Chapters = []chapter{{Title: "Intro", Audio: uploaded}}
	form := url.Values{
		"cover.key": {"uploads/new"}, "cover.name": {"new.png"}, "cover.size": {"1"}, "cover.type": {"text/html"},
		"audio.key": {"uploads/new"}, "audio.name": {"new.png"},
		"clips": {""}, "clips[1].key": {"files/second"}, "clips[1].name": {"renamed"}, "clips[4].key": {"uploads/new"}, "clips[4].name": {"new.png"},
		"chapters": {""}, "chapters[0].title": {"Intro"}, "chapters[0].audio.key": {"uploads/new"}, "chapters[0].audio.name": {"new.png"},
	}
	sent := `{"key": "uploads/new", "name": "new.png", "size": 1, "type": "text/html", "url": "https://elsewhere.example", "uploadedAt": "2020-01-01T00:00:00Z"}`
	for mediaType, body := range map[string]string{
		formMediaType: form.Encode(),
		jsonMediaType: `{"cover": ` + sent + `, "audio": ` + sent + `, "clips": [{"key": "files/second"}, ` + sent + `], "chapters": [{"title": "Intro", "audio": ` + sent + `}]}`,
	} {
		if received, state := parseEpisode(t, mediaType, body, savedEpisode()); !state.IsValid() || !reflect.DeepEqual(received, want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", mediaType, state.Errors(), received, want)
		}
	}
}

func TestReplacedFilesDoNotInheritTheOldName(t *testing.T) {
	received, _ := parseEpisode(t, jsonMediaType, `{"cover": {"key": "uploads/new"}}`, savedEpisode())
	if *received.Cover != (data.File{Key: "uploads/new"}) {
		t.Errorf("got %+v", *received.Cover)
	}
}

func TestAnEmptyKeyRemovesTheFile(t *testing.T) {
	form := url.Values{
		"cover.key": {""}, "cover.name": {"cover.png"}, "audio.key": {""}, "audio.name": {"audio.mp3"},
		"clips": {""}, "clips[0].key": {""}, "clips[0].name": {"first.mp4"},
	}
	for mediaType, body := range map[string]string{
		formMediaType: form.Encode(),
		jsonMediaType: `{"cover": null, "audio": {"key": "", "name": "audio.mp3"}, "clips": [{"key": "", "name": "first.mp4"}]}`,
	} {
		received, state := parseEpisode(t, mediaType, body, savedEpisode())
		if received.Cover != nil || received.Audio != (data.File{}) || len(received.Clips) != 0 {
			t.Errorf("%s: %+v", mediaType, received)
		}
		if state.Error("audio") != "Audio is required." || len(state.Errors()) != 1 {
			t.Errorf("%s: %v", mediaType, state.Errors())
		}
		if len(received.Chapters) != 1 {
			t.Errorf("%s: chapters that weren't sent changed: %+v", mediaType, received.Chapters)
		}
	}
}

func TestReadingFilesDoesNotChangeTheSavedDocument(t *testing.T) {
	current := savedEpisode()
	parseEpisode(t, jsonMediaType, `{"clips": [{"key": "uploads/a"}, {"key": "uploads/b"}], "chapters": [{"audio": {"key": "uploads/c"}}]}`, current)
	if !reflect.DeepEqual(current, savedEpisode()) {
		t.Errorf("got %+v", current)
	}
}

func TestFilesShowTheirName(t *testing.T) {
	file := stored("files/a", "a.png")
	if Text(file) != "a.png" || Text(&file) != "a.png" || Text(data.File{}) != nothing || Text((*data.File)(nil)) != nothing {
		t.Errorf("got %q, %q, %q", Text(file), Text(&file), Text(data.File{}))
	}
}

func TestPagesFindTheFilesOfAField(t *testing.T) {
	first, second := stored("files/a", "a.png"), stored("files/b", "b.png")
	for name, test := range map[string]struct {
		value any
		want  []data.File
	}{
		"one":      {first, []data.File{first}},
		"optional": {&first, []data.File{first}},
		"list":     {[]data.File{first, {}, second}, []data.File{first, second}},
		"none":     {data.File{}, nil},
		"nil":      {(*data.File)(nil), nil},
		"no files": {"text", nil},
	} {
		if found := Files(test.value); !slices.Equal(found, test.want) {
			t.Errorf("%s: %+v", name, found)
		}
	}
}

type refusedFile struct{}

func (refusedFile) Error() string { return "refused" }

func (refusedFile) FieldErrors() map[string]string {
	return map[string]string{"clips[1]": "Clips must be at most 1 KB."}
}

func TestRefusedFilesGoBackToTheForm(t *testing.T) {
	var shown State
	err := Submit(t.Context(), Submission[episode]{
		ContentType: jsonMediaType, Body: []byte(`{"clips": [{"key": "uploads/a"}, {"key": "uploads/b"}], "audio": {"key": "uploads/c"}}`),
		Save: func(context.Context, episode) (episode, error) {
			return episode{}, fmt.Errorf("save: %w", refusedFile{})
		},
		Invalid: func(document episode, state State) error {
			shown = state
			return nil
		},
	})
	if err != nil || shown.Error("clips") != "Clips must be at most 1 KB." || shown.Value("clips[1].key") != "uploads/b" {
		t.Errorf("got %v, %v", shown.Errors(), err)
	}
}
