package gcs_test

import (
	"cmp"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type google struct {
	mutex         sync.Mutex
	key           *rsa.PublicKey
	objects       map[string]object
	uploads       map[string]*upload
	generation    int64
	failure       int
	missingBucket string
}

type object struct {
	content     []byte
	mediaType   string
	disposition string
	generation  int64
	created     time.Time
}

type upload struct {
	path      string
	mediaType string
	started   time.Time
	parts     map[int][]byte
}

func newGoogle(t *testing.T, key *rsa.PublicKey) (*google, string) {
	t.Helper()
	fake := &google{key: key, objects: map[string]object{}, uploads: map[string]*upload{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server.URL
}

func (fake *google) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	content, err := io.ReadAll(request.Body)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	isSigned := request.URL.Query().Has("X-Goog-Signature")
	switch {
	case request.URL.Path == "/token":
		answerJSON(writer, map[string]any{"access_token": "secret", "token_type": "Bearer", "expires_in": 3600})
	case fake.failure != 0:
		http.Error(writer, "AccessDenied", fake.failure)
	case isSigned && !fake.isSignatureValid(request):
		http.Error(writer, "SignatureDoesNotMatch", http.StatusForbidden)
	case !isSigned && !strings.HasPrefix(request.Header.Get("Authorization"), "Bearer "):
		http.Error(writer, "AuthenticationRequired", http.StatusUnauthorized)
	case strings.HasPrefix(request.URL.Path, "/storage/v1/"):
		fake.serveJSON(writer, request, content)
	default:
		fake.serveXML(writer, request, content)
	}
}

func (fake *google) isSignatureValid(request *http.Request) bool {
	query := request.URL.Query()
	signature, err := hex.DecodeString(query.Get("X-Goog-Signature"))
	if err != nil {
		return false
	}
	signedAt, err := time.Parse("20060102T150405Z", query.Get("X-Goog-Date"))
	seconds, secondsErr := strconv.Atoi(query.Get("X-Goog-Expires"))
	if err != nil || secondsErr != nil || time.Now().After(signedAt.Add(time.Duration(seconds)*time.Second)) {
		return false
	}
	query.Del("X-Goog-Signature")
	var headers strings.Builder
	for name := range strings.SplitSeq(query.Get("X-Goog-SignedHeaders"), ";") {
		value := request.Header.Get(name)
		switch name {
		case "host":
			value, _, _ = strings.Cut(request.Host, ":")
		case "content-length":
			value = strconv.FormatInt(request.ContentLength, 10)
		}
		headers.WriteString(name + ":" + value + "\n")
	}
	canonical := strings.Join([]string{
		request.Method, request.URL.EscapedPath(), strings.ReplaceAll(query.Encode(), "+", "%20"), headers.String(), query.Get("X-Goog-SignedHeaders"), "UNSIGNED-PAYLOAD",
	}, "\n")
	_, scope, _ := strings.Cut(query.Get("X-Goog-Credential"), "/")
	hashed := sha256.Sum256([]byte(canonical))
	text := strings.Join([]string{"GOOG4-RSA-SHA256", query.Get("X-Goog-Date"), scope, hex.EncodeToString(hashed[:])}, "\n")
	digest := sha256.Sum256([]byte(text))
	return rsa.VerifyPKCS1v15(fake.key, crypto.SHA256, digest[:], signature) == nil
}

func (fake *google) store(path string, saved object) object {
	fake.generation++
	saved.generation, saved.created = fake.generation, time.Now()
	fake.objects[path] = saved
	return saved
}

func (fake *google) serveXML(writer http.ResponseWriter, request *http.Request, content []byte) {
	path, query := request.URL.Path, request.URL.Query()
	if id := query.Get("uploadId"); id != "" {
		fake.servePart(writer, request, fake.uploads[id], content)
		return
	}
	switch {
	case request.Method == http.MethodGet && query.Has("uploads"):
		fake.listUploads(writer, path, query)
	case request.Method == http.MethodPost && query.Has("uploads"):
		id := "upload+" + strconv.Itoa(len(fake.uploads)+1)
		fake.uploads[id] = &upload{path: path, mediaType: request.Header.Get("Content-Type"), started: time.Now(), parts: map[int][]byte{}}
		answerXML(writer, "<InitiateMultipartUploadResult><UploadId>"+id+"</UploadId></InitiateMultipartUploadResult>")
	case request.Method == http.MethodPut:
		fake.store(path, object{content: content, mediaType: request.Header.Get("Content-Type")})
	case request.Method == http.MethodGet:
		found, isStored := fake.objects[path]
		if !isStored {
			http.Error(writer, "NoSuchKey", http.StatusNotFound)
			return
		}
		writer.Header().Set("Content-Type", found.mediaType)
		writer.Header().Set("Content-Disposition", found.disposition)
		writer.Header().Set("X-Goog-Generation", strconv.FormatInt(found.generation, 10))
		http.ServeContent(writer, request, "", time.Time{}, strings.NewReader(string(found.content)))
	default:
		http.Error(writer, "MethodNotAllowed", http.StatusMethodNotAllowed)
	}
}

func (fake *google) servePart(writer http.ResponseWriter, request *http.Request, found *upload, content []byte) {
	if found == nil || found.path != request.URL.Path {
		http.Error(writer, "NoSuchUpload", http.StatusNotFound)
		return
	}
	id := request.URL.Query().Get("uploadId")
	switch request.Method {
	case http.MethodPut:
		number, err := strconv.Atoi(request.URL.Query().Get("partNumber"))
		if err != nil {
			http.Error(writer, "InvalidArgument", http.StatusBadRequest)
			return
		}
		found.parts[number] = content
	case http.MethodGet:
		var parts strings.Builder
		for _, number := range numbersOf(found) {
			fmt.Fprintf(&parts, "<Part><PartNumber>%d</PartNumber><ETag>&quot;%d&quot;</ETag><Size>%d</Size></Part>", number, number, len(found.parts[number]))
		}
		answerXML(writer, "<ListPartsResult>"+parts.String()+"</ListPartsResult>")
	case http.MethodPost:
		var wanted struct {
			Parts []struct {
				PartNumber int
				ETag       string
			} `xml:"Part"`
		}
		if err := xml.Unmarshal(content, &wanted); err != nil {
			http.Error(writer, "MalformedXML", http.StatusBadRequest)
			return
		}
		var whole []byte
		for _, part := range wanted.Parts {
			if part.ETag != fmt.Sprintf("%q", strconv.Itoa(part.PartNumber)) {
				http.Error(writer, "InvalidPart", http.StatusBadRequest)
				return
			}
			whole = append(whole, found.parts[part.PartNumber]...)
		}
		fake.store(found.path, object{content: whole, mediaType: found.mediaType})
		delete(fake.uploads, id)
	case http.MethodDelete:
		delete(fake.uploads, id)
		writer.WriteHeader(http.StatusNoContent)
	}
}

func numbersOf(found *upload) []int {
	var numbers []int
	for number := range found.parts {
		numbers = append(numbers, number)
	}
	slices.Sort(numbers)
	return numbers
}

func (fake *google) listUploads(writer http.ResponseWriter, bucket string, query url.Values) {
	var ids []string
	for id, found := range fake.uploads {
		if strings.HasPrefix(found.path, bucket+"/"+query.Get("prefix")) && id > query.Get("upload-id-marker") {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, cmp.Compare)
	if len(ids) == 0 {
		answerXML(writer, "<ListMultipartUploadsResult></ListMultipartUploadsResult>")
		return
	}
	first := fake.uploads[ids[0]]
	key := strings.TrimPrefix(first.path, bucket+"/")
	answerXML(writer, fmt.Sprintf("<ListMultipartUploadsResult><IsTruncated>%t</IsTruncated><NextKeyMarker>%s</NextKeyMarker><NextUploadIdMarker>%s</NextUploadIdMarker><Upload><Key>%s</Key><UploadId>%s</UploadId><Initiated>%s</Initiated></Upload></ListMultipartUploadsResult>",
		len(ids) > 1, key, ids[0], key, ids[0], first.started.UTC().Format(time.RFC3339Nano)))
}

func (fake *google) serveJSON(writer http.ResponseWriter, request *http.Request, content []byte) {
	steps := strings.Split(strings.TrimPrefix(request.URL.EscapedPath(), "/storage/v1/b/"), "/")
	for index, step := range steps {
		steps[index], _ = url.PathUnescape(step)
	}
	if len(steps) == 2 {
		items := []map[string]any{}
		for path, found := range fake.objects {
			if name := strings.TrimPrefix(path, "/"+steps[0]+"/"); name != path && strings.HasPrefix(name, request.URL.Query().Get("prefix")) {
				items = append(items, describe(steps[0], name, found))
			}
		}
		answerJSON(writer, map[string]any{"kind": "storage#objects", "items": items})
		return
	}
	path := "/" + steps[0] + "/" + steps[2]
	found, isStored := fake.objects[path]
	isBucketMissing := len(steps) > 5 && steps[5] == fake.missingBucket
	if generation := request.URL.Query().Get("sourceGeneration"); !isStored || isBucketMissing || generation != "" && generation != strconv.FormatInt(found.generation, 10) {
		writer.WriteHeader(http.StatusNotFound)
		answerJSON(writer, map[string]any{"error": map[string]any{"code": http.StatusNotFound, "message": "No such object"}})
		return
	}
	if request.Method == http.MethodDelete {
		delete(fake.objects, path)
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	var wanted struct {
		ContentType        string
		ContentDisposition string
	}
	_ = json.Unmarshal(content, &wanted)
	copied := fake.store("/"+steps[5]+"/"+steps[7], object{content: found.content, mediaType: wanted.ContentType, disposition: wanted.ContentDisposition})
	answerJSON(writer, map[string]any{"kind": "storage#rewriteResponse", "done": true, "resource": describe(steps[5], steps[7], copied)})
}

func describe(bucket, name string, found object) map[string]any {
	return map[string]any{
		"kind": "storage#object", "bucket": bucket, "name": name, "generation": strconv.FormatInt(found.generation, 10),
		"size": strconv.Itoa(len(found.content)), "contentType": found.mediaType, "timeCreated": found.created.UTC().Format(time.RFC3339Nano),
	}
}

func answerJSON(writer http.ResponseWriter, answer any) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(answer)
}

func answerXML(writer http.ResponseWriter, answer string) {
	writer.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(writer, `<?xml version="1.0" encoding="UTF-8"?>`+answer)
}
