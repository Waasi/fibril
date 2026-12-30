package authentication_test

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

func TestTheDocumentedRequestSignsIn(t *testing.T) {
	content, err := os.ReadFile("../../sign-in.sh")
	if err != nil {
		t.Fatal(err)
	}
	request := regexp.MustCompile(`^curl -X (POST) localhost:3000(/\S+) -H 'Accept: application/json' -H 'Content-Type: application/json' \\\n  -d '(.+)'\n$`).FindStringSubmatch(string(content))
	if request == nil {
		t.Fatalf("this test can't read %s", content)
	}
	site := openSite(t)
	site.signUpForTokens()
	tokensOf(t, site.SendJSON(request[1], request[2], json.RawMessage(request[3])).Expect(200).Shows(`"accessToken":`))
}
