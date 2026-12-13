package search

import "testing"

func TestParseImgArgs(t *testing.T) {
	q, lim := parseImgArgs("cats 3")
	if q != "cats" || lim != 3 {
		t.Fatalf("parseImgArgs cats 3 = %q, %d", q, lim)
	}
	q, lim = parseImgArgs("sunset")
	if q != "sunset" || lim != 3 {
		t.Fatalf("parseImgArgs sunset = %q, %d", q, lim)
	}
	q, lim = parseImgArgs("dogs 9")
	if lim != 3 {
		t.Fatalf("parseImgArgs dogs 9 should cap at default, got %d", lim)
	}
}
