package filestest

import "strings"

var samples = map[string]sample{
	"image/jpeg":      {".jpg", "\xff\xd8\xff\xe0\x00\x10JFIF"},
	"image/png":       {".png", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"},
	"image/webp":      {".webp", "RIFF\x24\x00\x00\x00WEBPVP8 "},
	"image/gif":       {".gif", "GIF89a\x01\x00\x01\x00"},
	"image/avif":      {".avif", box + "avif" + minor},
	"audio/mpeg":      {".mp3", "ID3\x03\x00\x00\x00\x00\x00\x0a"},
	"audio/mp4":       {".m4a", box + "M4A " + minor},
	"audio/aac":       {".aac", "\xff\xf1\x50\x80"},
	"audio/wav":       {".wav", "RIFF\x24\x00\x00\x00WAVEfmt "},
	"audio/ogg":       {".ogg", "OggS\x00\x02" + strings.Repeat("\x00", 20) + "\x01\x1e\x01vorbis"},
	"audio/flac":      {".flac", "fLaC\x00\x00\x00\x22"},
	"audio/webm":      {".webm", webm},
	"video/mp4":       {".mp4", box + "isom" + minor},
	"video/webm":      {".webm", webm},
	"video/quicktime": {".mov", box + "qt  " + minor},
	"application/pdf": {".pdf", "%PDF-1.7\n"},
	"application/zip": {".zip", zip},
	"text/plain":      {".txt", "A sample file.\n"},
	"text/csv":        {".csv", "name,total\nsample,1\n"},
	"text/markdown":   {".md", "# Sample\n\nA file.\n"},

	openxml + "wordprocessingml.document":   {".docx", zip},
	openxml + "spreadsheetml.sheet":         {".xlsx", zip},
	openxml + "presentationml.presentation": {".pptx", zip},
	"application/msword":                    {".doc", old + strings.Repeat("\x00", 600)},
	"application/vnd.ms-excel":              {".xls", old + strings.Repeat("\x00", 600)},
	"application/vnd.ms-powerpoint":         {".ppt", old + strings.Repeat("\x00", 600)},
	opened + "text":                         {".odt", odf("text")},
	opened + "spreadsheet":                  {".ods", odf("spreadsheet")},
	opened + "presentation":                 {".odp", odf("presentation")},
}

func odf(kind string) string {
	return "PK\x03\x04\x14\x00\x00\x00\x00\x00" + strings.Repeat("\x00", 16) + "\x08\x00\x00\x00mimetype" + opened + kind
}
