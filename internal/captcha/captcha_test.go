package captcha

import (
	"encoding/base64"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/altcha-org/altcha-lib-go"
)

func newAltcha(t *testing.T) *Captcha {
	t.Helper()
	var o Opt
	o.Altcha.Enabled = true
	o.Altcha.Complexity = 1000
	return New(o)
}

// solve brute-forces a challenge the way the browser widget does and returns
// the base64 payload the form submits.
func solve(t *testing.T, challengeJSON string) string {
	t.Helper()
	var ch altcha.Challenge
	if err := json.Unmarshal([]byte(challengeJSON), &ch); err != nil {
		t.Fatalf("unmarshal challenge: %v", err)
	}
	sol, err := altcha.SolveChallenge(ch.Challenge, ch.Salt, altcha.Algorithm(ch.Algorithm), int(ch.MaxNumber), 0, nil)
	if err != nil || sol == nil {
		t.Fatalf("solve challenge: %v", err)
	}
	b, _ := json.Marshal(altcha.Payload{
		Algorithm: ch.Algorithm,
		Challenge: ch.Challenge,
		Number:    int64(sol.Number),
		Salt:      ch.Salt,
		Signature: ch.Signature,
	})
	return base64.StdEncoding.EncodeToString(b)
}

func TestAltchaSolutionIsSingleUse(t *testing.T) {
	c := newAltcha(t)
	ch, err := c.GenerateChallenge()
	if err != nil {
		t.Fatal(err)
	}
	payload := solve(t, ch)

	if err, ok := c.Verify(payload); !ok {
		t.Fatalf("first use rejected: %v", err)
	}
	if _, ok := c.Verify(payload); ok {
		t.Fatal("replayed solution was accepted")
	}
}

func TestAltchaConcurrentReplay(t *testing.T) {
	c := newAltcha(t)
	ch, _ := c.GenerateChallenge()
	payload := solve(t, ch)

	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := c.Verify(payload); ok {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()

	if n := accepted.Load(); n != 1 {
		t.Fatalf("accepted %d times, want 1", n)
	}
}

func TestAltchaExpiredChallenge(t *testing.T) {
	c := newAltcha(t)
	past := time.Now().Add(-time.Minute)
	ch, err := altcha.CreateChallenge(altcha.ChallengeOptions{
		Algorithm: altcha.SHA256,
		MaxNumber: 1000,
		HMACKey:   c.altcha.HMACKey,
		Expires:   &past,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(ch)
	if _, ok := c.Verify(solve(t, string(b))); ok {
		t.Fatal("expired challenge was accepted")
	}
}
