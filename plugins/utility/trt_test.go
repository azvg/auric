package utility

import "testing"

func TestParseTranslateResponse(t *testing.T) {
	body := []byte(`[[["Hola","Hello",null,null,1]],null,"en"]`)
	got, err := parseTranslateResponse(body)
	if err != nil {
		t.Fatalf("parseTranslateResponse: %v", err)
	}
	if got != "Hola" {
		t.Errorf("got %q, want %q", got, "Hola")
	}
	if _, err := parseTranslateResponse([]byte(`not json`)); err == nil {
		t.Error("invalid json should fail")
	}
}
