package bitrix

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The server's own waits, on synctest's clock: tests elsewhere shorten them (Options.RetryWait, BriefWait).
func TestWaitsWhenBitrixIsDown(t *testing.T) {
	refused := func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") }
	hangs := func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	for _, x := range []struct {
		name  string
		ctx   func(context.Context) context.Context
		net   roundTrip
		tries int
		took  time.Duration
	}{
		{"four tries, 0.5, 1 and 2 seconds apart", func(c context.Context) context.Context { return c }, refused, 4, 3500 * time.Millisecond},
		{"Once tries once", Once, refused, 1, 0},
		{"Briefly gives up after 4 seconds", Briefly, hangs, 1, 4 * time.Second},
	} {
		t.Run(x.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tries := 0
				c := New(Options{WebhookURL: "https://portal.test/rest/1/key/", RatePerSec: 1000, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					tries++
					return x.net(r)
				})})
				start := time.Now()
				if err := c.Call(x.ctx(t.Context()), "crm.item.get", nil, nil); err == nil {
					t.Fatal("no error from a Bitrix24 that is down")
				}
				if took := time.Since(start).Round(100 * time.Millisecond); tries != x.tries || took != x.took {
					t.Errorf("%d tries in %s, want %d in %s", tries, took, x.tries, x.took)
				}
			})
		})
	}
}
