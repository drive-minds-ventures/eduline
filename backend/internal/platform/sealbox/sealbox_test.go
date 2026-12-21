package sealbox

import (
	"encoding/base64"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	a, err := New(key, "one")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := New(key, "two")
	s := a.Seal([]byte("УБ99112233"), []byte("3/1/x"))
	if got, err := a.Open(s, []byte("3/1/x")); err != nil || string(got) != "УБ99112233" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := a.Open(s, []byte("3/2/x")); err == nil {
		t.Fatal("opened with another row's key")
	}
	if _, err := b.Open(s, []byte("3/1/x")); err == nil {
		t.Fatal("opened for another purpose")
	}
	if box, err := New("", "one"); box != nil || err != nil {
		t.Fatal("no key: no box")
	}
	if _, err := New("short", "one"); err == nil {
		t.Fatal("a short key was taken")
	}
}
