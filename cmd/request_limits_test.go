package main

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestOptinThrottle(t *testing.T) {
	var l rollingLimit
	now := time.Now()
	var wg sync.WaitGroup
	var sent atomic.Int32
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.allowOptin(" Alice@Example.com ", 0, now) {
				sent.Add(1)
			}
		}()
	}
	wg.Wait()
	if sent.Load() != 1 {
		t.Fatalf("concurrent reservations=%d", sent.Load())
	}
	for _, tc := range []struct {
		minutes int
		want    bool
	}{
		{29, false}, {30, true}, {60, true}, {90, false}, {1439, false}, {1440, true},
	} {
		if l.allowOptin("alice@example.com", 0, now.Add(time.Duration(tc.minutes)*time.Minute)) != tc.want {
			t.Errorf("unexpected result at %d minutes", tc.minutes)
		}
	}
	if !l.allowOptin("bob@example.com", 5, now) || !l.allowOptin("bob@example.com", 5, now.Add(5*time.Minute)) {
		t.Fatal("independent mailbox or custom cooldown failed")
	}
}

func TestRequestLimitResponses(t *testing.T) {
	a := newSetupTestApp(t)
	request := func(limit *rollingLimit, path, addr string) *httptest.ResponseRecorder {
		e := &pbcore.RequestEvent{}
		e.Request = httptest.NewRequest("POST", path, nil)
		e.Request.RemoteAddr = addr
		e.Request.Header.Set("X-Forwarded-For", "198.51.100.2")
		e.Set(appContextKey, a)
		rr := httptest.NewRecorder()
		e.Response = rr
		if err := a.limitRequests(limit)(e); err != nil {
			t.Fatal(err)
		}
		return rr
	}
	for range 10 {
		if request(&a.authLimit, "/mailapi/auth/login", "192.0.2.1:31").Code != 200 {
			t.Fatal("blocked too early")
		}
	}
	for _, path := range []string{"/mailapi/auth/twofa", "/mailapi/auth/forgot", "/mailapi/auth/reset", "/mailapi/auth/confirm-email"} {
		out := request(&a.authLimit, path, "192.0.2.1:32")
		if out.Code != 429 || out.Header().Get("Retry-After") == "" {
			t.Fatalf("%s: %d %s", path, out.Code, out.Body)
		}
	}
	if request(&a.authLimit, "/mailapi/auth/login", "192.0.2.2:31").Code != 200 {
		t.Fatal("other IP blocked")
	}
	for range 10 {
		if request(&a.publicSubLimit, "/mailapi/public/subscription", "192.0.2.1:31").Code != 200 {
			t.Fatal("subscription budget shared with auth")
		}
	}
	out := request(&a.publicSubLimit, "/subscription/form", "192.0.2.1:31")
	if out.Code != 429 || !strings.HasPrefix(out.Header().Get("Content-Type"), "text/html") {
		t.Fatal("missing HTML rate limit response")
	}
}

func TestResetMailboxLimit(t *testing.T) {
	a, pb, _, capture := newProfileTestApp(t)
	var first any
	for i := range 3 {
		e := &pbcore.RequestEvent{App: pb}
		e.Request = httptest.NewRequest("POST", "/mailapi/auth/forgot", strings.NewReader(`{"email":"Alice@example.com"}`))
		e.Request.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		e.Response = rr
		if err := a.AuthForgotPassword(e); err != nil {
			t.Fatal(err)
		}
		a.waitBackgroundMail()
		var response any
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = response
		}
		if rr.Code != 200 || !reflect.DeepEqual(response, first) {
			t.Fatalf("response %d: %v instead of %v", rr.Code, response, first)
		}
	}
	if len(capture.messages) != 1 {
		t.Fatalf("sent %d reset messages", len(capture.messages))
	}
}

func TestSharedAuthLimitRouter(t *testing.T) {
	a, pb, rec, _ := newProfileTestApp(t)
	a.pb = pb
	a.bindPasswordLimit()
	routes, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	registerHandlers(routes, a)
	mux, err := routes.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	request := func(path, body string) int {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		return rr.Code
	}
	for range 10 {
		if code := request("/mailapi/auth/twofa", "{}"); code != 400 {
			t.Fatalf("unexpected twofa response: %d", code)
		}
	}
	for _, path := range []string{"/mailapi/auth/login", "/mailapi/auth/forgot", "/api/collections/users/auth-with-password", "/api/collections/" + rec.Collection().Id + "/auth-with-password"} {
		if code := request(path, `{"identity":"alice@example.com","password":"test-password"}`); code != 429 {
			t.Fatalf("%s: %d", path, code)
		}
	}
}
