package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEvalCalc(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"2 + 3", 5},
		{"2 + 3 * 4", 14},
		{"(2 + 3) * 4", 20},
		{"10 / 4", 2.5},
		{"2 ^ 10", 1024},
		{"10 % 3", 1},
		{"-5 + 3", -2},
		{"2 * -3", -6},
		{"1.5 + 1.5", 3},
		{"((2))", 2},
		{"3 + 4 * 2 / (1 - 5) ^ 2", 3.5},
	}
	for _, c := range cases {
		got, err := evalCalc(c.in)
		if err != nil {
			t.Errorf("evalCalc(%q): unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("evalCalc(%q): got %v, want %v", c.in, got, c.want)
		}
	}
	bad := []string{"", "2 +", "2 / 0", "2 + * 3", "(2 + 3", "abc", "2..5", "10 % 0"}
	for _, in := range bad {
		if _, err := evalCalc(in); err == nil {
			t.Errorf("evalCalc(%q): expected error", in)
		}
	}
}

func TestParseDiceArg(t *testing.T) {
	cases := []struct {
		in           string
		count, sides int
		ok           bool
	}{
		{"", 1, 6, true},
		{"20", 1, 20, true},
		{"2d6", 2, 6, true},
		{"1d20", 1, 20, true},
		{"0d6", 0, 0, false},
		{"21d6", 0, 0, false},
		{"2d1", 0, 0, false},
		{"abc", 0, 0, false},
		{"d6", 0, 0, false},
		{"2d", 0, 0, false},
	}
	for _, c := range cases {
		count, sides, err := parseDiceArg(c.in)
		if c.ok && err != nil {
			t.Errorf("parseDiceArg(%q): unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("parseDiceArg(%q): expected error", c.in)
		}
		if c.ok && (count != c.count || sides != c.sides) {
			t.Errorf("parseDiceArg(%q): got %dd%d, want %dd%d", c.in, count, sides, c.count, c.sides)
		}
	}
}

func TestRollDiceRange(t *testing.T) {
	for i := 0; i < 100; i++ {
		for _, r := range rollDice(3, 6) {
			if r < 1 || r > 6 {
				t.Fatalf("roll out of range: %d", r)
			}
		}
	}
}

func TestConvertCurrencyHTTptest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("from") != "USD" || r.URL.Query().Get("to") != "EUR" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"result": 8.5}`)
	}))
	defer srv.Close()
	old := currencyAPIBase
	currencyAPIBase = srv.URL
	defer func() { currencyAPIBase = old }()

	got, err := convertCurrency(10, "USD", "EUR")
	if err != nil {
		t.Fatalf("convertCurrency: %v", err)
	}
	if got != 8.5 {
		t.Fatalf("got %v, want 8.5", got)
	}
}

func TestDefineWordHTTptest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/en/" || r.URL.Path == "/en" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"title":"No Definitions Found"}`)
			return
		}
		fmt.Fprint(w, `[{"word":"test","meanings":[{"partOfSpeech":"noun","definitions":[{"definition":"A trial.","example":""}]}]}]`)
	}))
	defer srv.Close()
	old := dictionaryAPIBase
	dictionaryAPIBase = srv.URL
	defer func() { dictionaryAPIBase = old }()

	e, err := defineWord("test")
	if err != nil {
		t.Fatalf("defineWord: %v", err)
	}
	if e.Word != "test" || len(e.Meanings) != 1 || e.Meanings[0].Definitions[0].Definition != "A trial." {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if _, err := defineWord(""); err == nil {
		t.Fatal("expected error for empty word path")
	}
}

func TestShortenURLHTTptest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"shorturl":"https://is.gd/abc123"}`)
	}))
	defer srv.Close()
	old := shortenerBase
	shortenerBase = srv.URL
	defer func() { shortenerBase = old }()

	got, err := shortenURL("https://example.com/some/long/path")
	if err != nil {
		t.Fatalf("shortenURL: %v", err)
	}
	if got != "https://is.gd/abc123" {
		t.Fatalf("got %q", got)
	}
	if _, err := shortenURL("ftp://example.com"); err == nil {
		t.Fatal("expected error for non-http URL")
	}
	if _, err := shortenURL("example.com"); err == nil {
		t.Fatal("expected error for scheme-less URL")
	}
}
