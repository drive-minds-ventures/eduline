package content

import (
	"slices"
	"testing"
)

func TestBodyFileKeys(t *testing.T) {
	a := "posts/0b9f1c2e-1111-4222-8333-944455556666/1c9f1c2e-1111-4222-8333-944455556666.png"
	b := "posts/0b9f1c2e-1111-4222-8333-944455556666/2c9f1c2e-1111-4222-8333-944455556666.jpg"
	pdf := "posts/0b9f1c2e-1111-4222-8333-944455556666/3c9f1c2e-1111-4222-8333-944455556666.pdf"
	body := "## Хуваарь\n\n![Хуваарь](" + a + ")\n\nТекст ![](" + b + ") ба дахин ![](" + a + ")\n\n[Гарын авлага](" + pdf + ")\n\n" +
		"![гадны](https://example.com/x.png) ![хуурамч](posts/../secret.png) ![exe](posts/x/y.exe)"
	got := bodyFileRE.FindAllString(body, -1)
	if want := []string{a, b, a, pdf}; !slices.Equal(got, want) {
		t.Fatalf("keys: got %v, want %v", got, want)
	}
}
