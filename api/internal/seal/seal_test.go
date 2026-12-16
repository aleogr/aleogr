package seal

import (
	"strings"
	"testing"
)

type access struct {
	Token string `json:"t"`
}

func TestWhatIsSealedOpensAgain(t *testing.T) {
	s := New([]byte("a key of the service"))
	sealed, err := s.Seal("github", access{Token: "borrowed-token"})
	if err != nil {
		t.Fatal(err)
	}
	var got access
	if err := s.Open("github", sealed, &got); err != nil || got.Token != "borrowed-token" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestWhatIsSealedCannotBeRead(t *testing.T) {
	s := New([]byte("a key of the service"))
	sealed, _ := s.Seal("github", access{Token: "borrowed-token"})
	if strings.Contains(sealed, "borrowed-token") || strings.Contains(sealed, "Ym9ycm93ZWQtdG9rZW4") {
		t.Fatal("the token shows in what goes to the browser")
	}
}

func TestSealingTwiceGivesDifferentText(t *testing.T) {
	s := New([]byte("a key of the service"))
	a, _ := s.Seal("github", access{Token: "x"})
	b, _ := s.Seal("github", access{Token: "x"})
	if a == b {
		t.Fatal("the same text twice tells the browser the content did not change")
	}
}

func TestOnlyTheSameKeyAndNameOpen(t *testing.T) {
	s := New([]byte("a key of the service"))
	sealed, _ := s.Seal("github", access{Token: "x"})
	var got access
	if New([]byte("another key")).Open("github", sealed, &got) == nil {
		t.Fatal("another key opened it")
	}
	if s.Open("cloud", sealed, &got) == nil {
		t.Fatal("it opened under another name")
	}
	// One character is swapped for another. It is the first one, whose bits
	// all count: the last characters may carry bits that are thrown away, so
	// a change there can leave the sealed bytes the same.
	other := "A"
	if sealed[0] == 'A' {
		other = "B"
	}
	changed := other + sealed[1:]
	if s.Open("github", changed, &got) == nil {
		t.Fatal("a changed text opened")
	}
	for _, bad := range []string{"", "x", "!!!", strings.Repeat("A", 10)} {
		if s.Open("github", bad, &got) == nil {
			t.Fatalf("%q opened", bad)
		}
	}
}
