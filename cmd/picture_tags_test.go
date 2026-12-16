package main

import (
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPictureTags(t *testing.T) {
	a, _, _ := boardsTestApp(t)
	if _, err := a.pb.DB().NewQuery(`INSERT INTO pictures(id,file,original_name) VALUES ('aaaaa1234567890','logo_1234567890.png','Logo.png'),('bbbbb1234567890','logo_2222222222.png','Logo.png')`).Execute(); err != nil {
		t.Fatal(err)
	}
	request := func(q, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		re := &pbcore.RequestEvent{App: a.pb}
		re.Response = w
		re.Request = httptest.NewRequest("PUT", "/?"+q, strings.NewReader(body))
		re.Request.Header.Set("Content-Type", "application/json")
		re.Request.SetPathValue("id", "aaaaa1234567890")
		handler := a.listPictures
		if body != "" {
			handler = a.updatePictureTags
		}
		if err := handler(re); err != nil {
			t.Fatal(err)
		}
		return w.Body.String()
	}
	if got := request("", `{"tags":[" Brand ","brand",""]}`); !strings.Contains(got, `["Brand"]`) {
		t.Fatal(got)
	}
	for _, q := range []string{"query=rand", "query=logo&tag=brand", "tag=Brand"} {
		if got := request(q, ""); !strings.Contains(got, `"totalItems":1`) || !strings.Contains(got, `"tags":["Brand"]`) {
			t.Fatal(got)
		}
	}
	request("", `{"tags":[]}`)
	if got := request("tag=brand", ""); !strings.Contains(got, `"totalItems":0`) {
		t.Fatal(got)
	}
}
