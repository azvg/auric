package search

import "testing"

func TestParseRSS(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>News</title><item><title>First story</title><link>https://example.com/1</link><pubDate>Mon, 01 Jan 2024 00:00:00 GMT</pubDate></item><item><title>Second story</title><link>https://example.com/2</link></item></channel></rss>`)
	items, err := parseRSS(data)
	if err != nil {
		t.Fatalf("parseRSS: %v", err)
	}
	if len(items) != 2 || items[0].Title != "First story" || items[1].Link != "https://example.com/2" {
		t.Fatalf("parseRSS = %+v", items)
	}
}
