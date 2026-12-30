package files

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func box(brand string) string {
	content := binary.BigEndian.AppendUint32(nil, 24)
	return string(content) + "ftyp" + brand + "\x00\x00\x02\x00" + brand + "mp41"
}

func TestDetectedTypes(t *testing.T) {
	zipped := "PK\x03\x04\x14\x00\x00\x00\x08\x00" + string(bytes.Repeat([]byte{0}, 16)) + "\x05\x00\x00\x00a.txt"
	for name, test := range map[string]struct {
		kind, declared, content, want string
	}{
		"mp4":                          {"video", "video/mp4", box("isom"), "video/mp4"},
		"mp4 of a camera":              {"video", "video/mp4", box("MSNV"), "video/mp4"},
		"mov":                          {"video", "video/quicktime", box("qt  "), "video/quicktime"},
		"mov declared as mp4":          {"video", "video/mp4", box("qt  "), "video/mp4"},
		"webm video":                   {"video", "video/webm", "\x1a\x45\xdf\xa3\x01\x00\x00\x00\x00\x00\x00\x1f\x42\x86\x81\x01\x42\xf7\x81\x01\x42\xf2\x81\x04\x42\xf3\x81\x08\x42\x82\x84webm", "video/webm"},
		"webm audio":                   {"audio", "audio/webm", "\x1a\x45\xdf\xa3\x01\x00\x00\x00\x00\x00\x00\x1f\x42\x86\x81\x01\x42\xf7\x81\x01\x42\xf2\x81\x04\x42\xf3\x81\x08\x42\x82\x84webm", "audio/webm"},
		"m4a":                          {"audio", "audio/mp4", box("M4A "), "audio/mp4"},
		"m4a with a video brand":       {"audio", "audio/mp4", box("mp42"), "audio/mp4"},
		"mp3 with a tag":               {"audio", "audio/mpeg", "ID3\x03\x00\x00\x00\x00\x00\x0a", "audio/mpeg"},
		"mp3 without a tag":            {"audio", "audio/mpeg", "\xff\xfb\x90\x64\x00\x00", "audio/mpeg"},
		"wav":                          {"audio", "audio/wav", "RIFF\x24\x00\x00\x00WAVEfmt ", "audio/wav"},
		"flac":                         {"audio", "audio/flac", "fLaC\x00\x00\x00\x22", "audio/flac"},
		"ogg":                          {"audio", "audio/ogg", "OggS\x00\x02" + string(make([]byte, 20)) + "\x01\x1e\x01vorbis", "audio/ogg"},
		"avif":                         {"image", "image/avif", box("avif"), "image/avif"},
		"webp":                         {"image", "image/webp", "RIFF\x24\x00\x00\x00WEBPVP8 ", "image/webp"},
		"gif":                          {"image", "image/gif", "GIF89a\x01\x00\x01\x00", "image/gif"},
		"no declared type":             {"image", unknownType, "GIF89a\x01\x00\x01\x00", "image/gif"},
		"animated png":                 {"image", "image/png", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x01\xe0\x00\x00\x01\x90\b\x06\x00\x00\x00v\xf6\xb3T\x00\x00\x00\bacTL", "image/png"},
		"jpeg declared as png":         {"image", "image/png", "\xff\xd8\xff\xe0", ""},
		"pdf":                          {"file", "application/pdf", "%PDF-1.7\n", "application/pdf"},
		"text":                         {"file", "text/plain", "hello", "text/plain"},
		"csv":                          {"file", "text/csv", "a,b\n1,2\n", "text/csv"},
		"csv with one column":          {"file", "text/csv", "a\n1\n", "text/csv"},
		"markdown":                     {"file", "text/markdown", "# Title\n\ntext", "text/markdown"},
		"zip":                          {"file", "application/zip", zipped, "application/zip"},
		"docx that looks like a zip":   {"file", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", zipped, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		"old Word file":                {"file", "application/msword", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" + string(make([]byte, 600)), "application/msword"},
		"a page declared as text":      {"file", "text/plain", "<!DOCTYPE html><html>", ""},
		"a drawing declared as png":    {"image", "image/png", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, ""},
		"a program declared as a file": {"file", "application/zip", "\x7fELF\x02\x01\x01", ""},
		"a video declared as an image": {"image", "image/avif", box("isom"), ""},
		"an image declared as a video": {"video", "video/mp4", box("avif"), ""},
		"heic":                         {"image", "image/png", box("heic"), ""},
		"text declared as pdf":         {"file", "application/pdf", "hello", ""},
		"nothing known":                {"file", "application/pdf", "\x00\x01\x02\x03", ""},
	} {
		parsed, err := parseRule(test.kind)
		if err != nil {
			t.Fatal(err)
		}
		if got := parsed.typeOf(test.declared, []byte(test.content)); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestDeclaredTypes(t *testing.T) {
	for name, test := range map[string]struct {
		kind, declared, filename, want string
	}{
		"exact":                   {"image", "image/png", "a.png", "image/png"},
		"upper case":              {"image", "IMAGE/PNG", "a.png", "image/png"},
		"with parameters":         {"file", "text/plain; charset=utf-8", "a.txt", "text/plain"},
		"another name":            {"audio", "audio/x-m4a", "a.m4a", "audio/mp4"},
		"mp3":                     {"audio", "audio/mp3", "a.mp3", "audio/mpeg"},
		"wav":                     {"audio", "audio/x-wav", "a.wav", "audio/wav"},
		"csv of a Windows PC":     {"file", "application/vnd.ms-excel", "a.csv", "text/csv"},
		"markdown without a type": {"file", "", "README.MD", "text/markdown"},
		"nothing known":           {"image", "", "a", unknownType},
		"only a wrong ending":     {"image", "", "a.exe", ""},
		"another kind":            {"image", "video/mp4", "a.mp4", ""},
		"a wrong type wins":       {"image", "text/html", "a", ""},
		"nonsense":                {"image", ";;;", "a", ""},
	} {
		parsed, err := parseRule(test.kind)
		if err != nil {
			t.Fatal(err)
		}
		if got := parsed.declared(test.declared, test.filename); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
