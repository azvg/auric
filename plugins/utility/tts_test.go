package utility

import (
	"strings"
	"testing"
)

func TestSplitTTSChunks(t *testing.T) {
	long := "hello world this is a fairly long sentence that should be split into smaller pieces for google tts"
	chunks := splitTTSChunks(long, 20)
	for _, c := range chunks {
		if len(c) > 20 {
			t.Errorf("chunk too long: %q", c)
		}
	}
	if got := strings.Join(chunks, " "); got != long {
		t.Errorf("chunks should rejoin to original: got %q", got)
	}
	if got := splitTTSChunks("", 200); len(got) != 0 {
		t.Errorf("empty input should give no chunks: %v", got)
	}
}
