package email

import "testing"

func TestSenderRouting(t *testing.T) {
	no := false
	fallback := &Server{Name: "default"}
	domain := &Server{Name: "domain", FromAddresses: []string{"Team <other@example.com>"}, InDefaultPool: &no}
	exact := &Server{Name: "exact", FromAddresses: []string{"news@example.com"}, InDefaultPool: &no}
	e := Emailer{name: MessengerName, servers: []*Server{fallback, domain, exact}}
	e.indexSenders()
	for from, want := range map[string]*Server{"Team <NEWS@Example.com>": exact, "a@example.com": domain, "a@sub.example.com": fallback, "other@else.net": fallback, "": fallback} {
		if got := e.resolve(from); got != want {
			t.Errorf("%q: got %v want %v", from, got, want)
		}
	}
	solo := Emailer{name: MessengerName, servers: []*Server{exact}}
	solo.indexSenders()
	if solo.resolve("other@else.net") != nil {
		t.Fatal("excluded server used as fallback")
	}
	solo.name = "email-exact"
	if solo.resolve("other@else.net") != exact {
		t.Fatal("explicit route ignored")
	}
}
