package authn

import (
	"testing"
	"time"
)

func TestSignupCodeLimits(t *testing.T) {
	var c signupCodes
	const email = "test@example.com"
	now := time.Now()
	next := func(code string) {
		ch := c.reserve(email, now)
		if ch == nil {
			t.Fatal("request blocked")
		}
		c.activate(email, ch, code, now)
	}
	next("000001")
	if c.reserve(email, now.Add(59*time.Second)) != nil {
		t.Fatal("cooldown")
	}
	now = now.Add(time.Minute)
	next("000002")
	if c.consume(email, "000001", now) {
		t.Fatal("superseded code")
	}
	for i := 1; i < maxCodeTry; i++ {
		if c.consume(email, "000000", now) {
			t.Fatal("wrong code")
		}
	}
	if c.consume(email, "000002", now) {
		t.Fatal("attempt limit")
	}
	for i := 0; i < 3; i++ {
		now = now.Add(time.Minute)
		next("000003")
	}
	if c.reserve(email, now.Add(time.Minute)) != nil {
		t.Fatal("hourly limit")
	}
	if c.consume(email, "000003", now.Add(10*time.Minute)) {
		t.Fatal("expired code")
	}
	now = now.Add(time.Hour)
	next("000004")
	if !c.consume(email, "000004", now) || c.consume(email, "000004", now) {
		t.Fatal("single use")
	}
}
