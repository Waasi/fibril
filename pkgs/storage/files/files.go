package files

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"mime"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sync/errgroup"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
	"github.com/waasi/fibril/pkgs/storage/files/internal/walk"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func (files Files[T]) Link(ctx context.Context, request Request) (storage.Link, error) {
	allowed, isKnown := files.rules[rowNumber.ReplaceAllString(request.Field, "")]
	if !isKnown {
		return storage.Link{}, refusedFiles{request.Field: "There is no field for files called " + request.Field + "."}
	}
	label := labelOf(request.Field)
	if request.Size < 1 {
		return storage.Link{}, refusedFiles{request.Field: label + " is empty."}
	}
	if request.Size > allowed.maximum {
		return storage.Link{}, refusedFiles{request.Field: label + " must be at most " + allowed.size() + "."}
	}
	mediaType := allowed.declared(request.Type, request.Name)
	if mediaType == "" {
		return storage.Link{}, refusedFiles{request.Field: label + " must be " + allowed.description() + "."}
	}
	return files.storage.Upload(ctx, storage.Upload{
		Key: storage.NewUploadKey(request.Size), Type: mediaType, Lifetime: files.settings.UploadLifetimeOf(request.Size),
	})
}

func Accepts[T any](field string) Accepted {
	allowed := rulesOf[T]()[rowNumber.ReplaceAllString(field, "")]
	known := make([]string, 0, len(allowed.types))
	for _, mediaType := range allowed.types {
		known = append(known, endingsOf(mediaType)[0])
	}
	return Accepted{
		Types: strings.Join(append(slices.Clone(allowed.types), known...), ","), Maximum: allowed.maximum,
		Hint: "Up to " + allowed.size() + ": " + strings.Join(known, ", "),
	}
}

func (files Files[T]) Create(ctx context.Context, store Store[T], document T) (T, error) {
	var nothing T
	return files.save(ctx, nothing, document, func(settled T) (T, error) { return store.Create(ctx, settled) })
}

func (files Files[T]) Update(ctx context.Context, store Store[T], id models.ID, current, changed T) (T, error) {
	saved, err := files.save(ctx, current, changed, func(settled T) (T, error) { return store.UpdateByID(ctx, id, settled) })
	if err != nil {
		return saved, err
	}
	replaced := missingFrom(keysOf(current), keysOf(saved))
	if len(replaced) == 0 {
		return saved, nil
	}
	cleaning, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	latest, err := store.FindByID(cleaning, id)
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		logLeftovers(err, replaced)
		return saved, nil
	}
	files.remove(cleaning, missingFrom(replaced, keysOf(latest)))
	return saved, nil
}

func (files Files[T]) Delete(ctx context.Context, store Store[T], id models.ID) error {
	document, err := store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := store.DeleteByID(ctx, id); err != nil {
		return err
	}
	cleaning, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	files.remove(cleaning, keysOf(document))
	return nil
}

func (files Files[T]) Show(ctx context.Context, document T) (T, error) {
	var failure error
	shown := walk.Map(document, func(_ walk.Place, file models.StoredFile) models.StoredFile {
		if storage.IsPublic(file.Key) {
			file.URL = files.settings.PublicLink(file.Key)
			return file
		}
		address, err := files.storage.Download(ctx, file.Key, files.settings.ViewLifetime)
		if err != nil {
			failure = cmp.Or(failure, err)
		}
		file.URL = address
		return file
	})
	return shown, failure
}

func (files Files[T]) ShowAll(ctx context.Context, documents []T) ([]T, error) {
	shown := make([]T, len(documents))
	signing, ctx := errgroup.WithContext(ctx)
	signing.SetLimit(shownAtOnce)
	for index, document := range documents {
		signing.Go(func() error {
			linked, err := files.Show(ctx, document)
			shown[index] = linked
			return err
		})
	}
	if err := signing.Wait(); err != nil {
		return nil, err
	}
	return shown, nil
}

func (files Files[T]) save(ctx context.Context, current, changed T, write func(T) (T, error)) (T, error) {
	saved := map[savedFile]models.StoredFile{}
	walk.Map(current, func(at walk.Place, file models.StoredFile) models.StoredFile {
		saved[savedFile{at.Field, file.Key}] = file
		return file
	})
	result := changes{refused: refusedFiles{}}
	settled := walk.Map(changed, func(at walk.Place, file models.StoredFile) models.StoredFile {
		if known, isSaved := saved[savedFile{at.Field, file.Key}]; isSaved {
			return known
		}
		if result.failure != nil {
			return file
		}
		return files.keep(ctx, at, file, &result)
	})
	cleaning, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if result.failure != nil {
		files.remove(cleaning, result.kept)
		return changed, result.failure
	}
	if len(result.refused) > 0 {
		files.remove(cleaning, result.kept)
		return changed, result.refused
	}
	written, err := write(settled)
	switch {
	case errors.Is(err, models.ErrRefused) || errors.Is(err, models.ErrDuplicate) || errors.Is(err, models.ErrNotFound):
		files.remove(cleaning, result.kept)
	case err != nil && len(result.kept) > 0:
		logLeftovers(err, result.kept)
	case err == nil:
		files.remove(cleaning, result.uploads)
	}
	return written, err
}

func (files Files[T]) keep(ctx context.Context, at walk.Place, sent models.StoredFile, result *changes) models.StoredFile {
	label, allowed := labelOf(at.Path), files.rules[at.Field]
	stored, err := files.storage.Check(ctx, sent.Key)
	if errors.Is(err, storage.ErrInvalidKey) || errors.Is(err, storage.ErrNotUploaded) {
		result.refused[at.Path] = label + " has to be uploaded again."
		return sent
	}
	if err != nil {
		result.failure = err
		return sent
	}
	mediaType := allowed.typeOf(stored.Type, stored.Start)
	if stored.Size > allowed.maximum || mediaType == "" {
		result.refused[at.Path] = label + " " + allowed.problemWith(stored)
		if err := files.storage.Delete(ctx, sent.Key); err != nil {
			logLeftovers(err, []string{sent.Key})
		}
		return sent
	}
	kept := models.StoredFile{
		Key: storage.NewKey(allowed.isPublic), Name: safeName(sent.Name, mediaType), Size: stored.Size, Type: mediaType,
		UploadedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	err = files.storage.Keep(ctx, stored, storage.Kept{Key: kept.Key, Type: mediaType, Disposition: allowed.disposition(kept.Name)})
	if errors.Is(err, storage.ErrChanged) {
		slog.Warn("an upload was refused because it changed or is gone", "key", sent.Key, "error", err)
		result.refused[at.Path] = label + " has to be uploaded again."
		return sent
	}
	if err != nil {
		result.failure = err
		return sent
	}
	result.kept, result.uploads = append(result.kept, kept.Key), append(result.uploads, sent.Key)
	return kept
}

func (files Files[T]) remove(ctx context.Context, keys []string) {
	for _, key := range keys {
		if err := files.storage.Delete(ctx, key); err != nil {
			logLeftovers(err, []string{key})
		}
	}
}

func (allowed rule) problemWith(stored storage.Stored) string {
	switch {
	case stored.Size > allowed.maximum:
		return "must be at most " + allowed.size() + "."
	case !slices.Contains(allowed.types, stored.Type):
		return "must be " + allowed.description() + "."
	}
	return "is called a " + endingsOf(stored.Type)[0] + " file, but its content is something else."
}

func (allowed rule) disposition(name string) string {
	kind := "inline"
	if allowed.isDownload {
		kind = "attachment"
	}
	return mime.FormatMediaType(kind, map[string]string{"filename": name})
}

func safeName(sent, mediaType string) string {
	name := path.Base(strings.ReplaceAll(sent, `\`, "/"))
	name = strings.Map(func(char rune) rune {
		if !unicode.IsPrint(char) || char == unicode.ReplacementChar {
			return -1
		}
		return char
	}, name)
	if characters := []rune(name); len(characters) > longestName {
		name = string(characters[:longestName])
	}
	if strings.Trim(name, "./ ") == "" {
		return "file" + endingsOf(mediaType)[0]
	}
	return name
}

func keysOf[T any](document T) []string {
	var keys []string
	walk.Map(document, func(_ walk.Place, file models.StoredFile) models.StoredFile {
		keys = append(keys, file.Key)
		return file
	})
	return keys
}

func missingFrom(keys, others []string) []string {
	present := map[string]bool{}
	for _, key := range others {
		present[key] = true
	}
	var missing []string
	for _, key := range keys {
		if !present[key] {
			missing = append(missing, key)
		}
	}
	return missing
}

func labelOf(name string) string {
	name = rowNumber.ReplaceAllString(name, "")
	return inflect.Label(name[strings.LastIndex(name, ".")+1:])
}

func logLeftovers(err error, keys []string) {
	slog.Error("files that no record uses may stay in storage", "keys", keys, "error", err)
}
