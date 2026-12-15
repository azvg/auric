package misc

import "testing"

func TestPickLyricAudioMatchesDuration(t *testing.T) {
	candidates := []lyricAudioCandidate{
		{ID: "remix", Title: "Summertime Sadness - Lana Del Rey (Remix)", Duration: 214},
		{ID: "original", Title: "Summertime Sadness", Channel: "Lana Del Rey - Topic", Duration: 265},
		{ID: "live", Title: "Summertime Sadness (Live)", Duration: 266},
	}
	if got := pickLyricAudio(candidates, 265); got != "original" {
		t.Fatalf("pickLyricAudio = %q, want original", got)
	}
}
