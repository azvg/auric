package utility

import "testing"

func TestParseIsonNumbers(t *testing.T) {
	got := parseIsonNumbers("+92 300 1234567, 923001234568 and 123")
	want := []string{"923001234567", "923001234568"}
	if len(got) != len(want) {
		t.Fatalf("parseIsonNumbers: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseIsonNumbers[%d]: got %q, want %q", i, got[i], want[i])
		}
	}
	if got := parseIsonNumbers("+92 300 1234567 +92 300 1234567"); len(got) != 1 {
		t.Errorf("duplicates should be removed: got %v", got)
	}
}
