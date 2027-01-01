package gcs

import (
	"encoding/xml"
	"net/http"
	"time"

	"cloud.google.com/go/storage"
)

type Storage struct {
	client       *storage.Client
	caller       *http.Client
	endpoint     string
	bucket       string
	publicBucket string
}

type startedUpload struct {
	ID string `xml:"UploadId"`
}

type sentParts struct {
	Parts []sentPart `xml:"Part"`
}

type sentPart struct {
	Number int    `xml:"PartNumber"`
	ETag   string `xml:"ETag"`
	Size   int64  `xml:"Size,omitempty"`
}

type completion struct {
	XMLName xml.Name   `xml:"CompleteMultipartUpload"`
	Parts   []sentPart `xml:"Part"`
}

type unfinishedUploads struct {
	Uploads     []unfinishedUpload `xml:"Upload"`
	IsTruncated bool               `xml:"IsTruncated"`
	NextKey     string             `xml:"NextKeyMarker"`
	NextID      string             `xml:"NextUploadIdMarker"`
}

type unfinishedUpload struct {
	Key     string    `xml:"Key"`
	ID      string    `xml:"UploadId"`
	Started time.Time `xml:"Initiated"`
}
