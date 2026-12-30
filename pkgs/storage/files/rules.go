package files

import (
	"fmt"
	"mime"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/gabriel-vasile/mimetype"

	"github.com/waasi/fibril/pkgs/storage"
)

func readRules(document reflect.Type, prefix string, rules map[string]rule) error {
	for _, field := range fieldsOf(document) {
		inner := field.declared.Type
		for inner.Kind() == reflect.Pointer || inner.Kind() == reflect.Slice {
			inner = inner.Elem()
		}
		name := joined(prefix, field.name)
		if inner != fileType {
			if inner.Kind() == reflect.Struct && inner != document {
				if err := readRules(inner, name, rules); err != nil {
					return err
				}
			}
			continue
		}
		tag := field.declared.Tag.Get(tagName)
		if tag == "" {
			return fmt.Errorf("%s: add the tag file:\"image\", or audio, video or file: %w", name, ErrTag)
		}
		parsed, err := parseRule(tag)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		rules[name] = parsed
	}
	return nil
}

func parseRule(tag string) (rule, error) {
	parts := strings.Split(tag, ",")
	parsed, isKnown := kinds[parts[0]]
	if !isKnown {
		return rule{}, fmt.Errorf("%q is not a kind of file, choose image, audio, video or file: %w", parts[0], ErrTag)
	}
	for _, part := range parts[1:] {
		name, value, _ := strings.Cut(part, "=")
		switch {
		case part == "public":
			parsed.isPublic = true
		case name == "max":
			size, err := parseSize(value)
			if err != nil {
				return rule{}, err
			}
			parsed.maximum = size
		case name == "types":
			parsed.types = strings.Split(value, "|")
			for _, mediaType := range parsed.types {
				if len(endingsOf(mediaType)) == 0 {
					return rule{}, fmt.Errorf("%q is not a type that can be recognized, such as image/png: %w", mediaType, ErrTag)
				}
			}
		default:
			return rule{}, fmt.Errorf("%q is not a rule, use max=5MB, types=image/png|image/jpeg or public: %w", part, ErrTag)
		}
	}
	return parsed, nil
}

func parseSize(text string) (int64, error) {
	parts := sizeText.FindStringSubmatch(text)
	invalid := fmt.Errorf("%q is not a size, from 1KB to 5GB, such as 10MB: %w", text, ErrTag)
	if parts == nil {
		return 0, invalid
	}
	count, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || count > storage.MaximumSize/units[parts[2]] {
		return 0, invalid
	}
	return count * units[parts[2]], nil
}

func (allowed rule) declared(mediaType, filename string) string {
	parsed, _, err := mime.ParseMediaType(mediaType)
	if known, isAlias := aliases[parsed]; isAlias {
		parsed = known
	}
	ending := strings.ToLower(path.Ext(filename))
	isSpreadsheetOfText := parsed == "application/vnd.ms-excel" && ending == ".csv"
	if err == nil && slices.Contains(allowed.types, parsed) && !isSpreadsheetOfText {
		return parsed
	}
	for _, candidate := range allowed.types {
		if slices.Contains(endingsOf(candidate), ending) {
			return candidate
		}
	}
	if ending == "" && (mediaType == "" || parsed == unknownType) {
		return unknownType
	}
	return ""
}

func (allowed rule) typeOf(declared string, start []byte) string {
	detected := mimetype.Detect(start)
	if declared != unknownType {
		if slices.Contains(allowed.types, declared) && matches(detected, declared) {
			return declared
		}
		return ""
	}
	for _, candidate := range allowed.types {
		if detected.Is(candidate) {
			return candidate
		}
	}
	for _, candidate := range allowed.types {
		if matches(detected, candidate) {
			return candidate
		}
	}
	return ""
}

func matches(detected *mimetype.MIME, wanted string) bool {
	return detected.Is(wanted) || slices.ContainsFunc(looksLike[wanted], detected.Is)
}

func endingsOf(mediaType string) []string {
	if known := endings[mediaType]; known != nil {
		return known
	}
	if known := mimetype.Lookup(mediaType); known != nil && known.Extension() != "" {
		return []string{known.Extension()}
	}
	return nil
}

func (allowed rule) description() string {
	if len(allowed.types) == 1 {
		return "a " + endingsOf(allowed.types[0])[0] + " file"
	}
	shown := make([]string, 0, len(allowed.types))
	for _, mediaType := range allowed.types {
		shown = append(shown, endingsOf(mediaType)[0])
	}
	return "one of: " + strings.Join(shown, ", ")
}

func (allowed rule) size() string {
	for _, unit := range []string{"GB", "MB"} {
		if allowed.maximum%units[unit] == 0 {
			return fmt.Sprintf("%d %s", allowed.maximum/units[unit], unit)
		}
	}
	return fmt.Sprintf("%d KB", allowed.maximum/units["KB"])
}
