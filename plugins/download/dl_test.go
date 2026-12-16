package download

import "testing"

func TestDlTarget(t *testing.T) {
	cases := []struct {
		input string
		want  string
		ok    bool
	}{
		{"https://www.youtube.com/watch?v=x", "https://www.youtube.com/watch?v=x", true},
		{"mp3 https://youtu.be/x", "https://youtu.be/x", true},
		{"some song title", "some song title", true},
		{"mp3 some song", "some song", true},
		{"mp3", "mp3", true},
		{"", "", false},
		{"   ", "", false},
		{"--exec id", "", false},
		{"--output /tmp/evil", "", false},
		{"--config-location /etc/passwd", "", false},
		{"-x", "", false},
		{"mp3 --exec id", "", false},
		{"mp3 -o /tmp/x https://example.com", "", false},
	}
	for _, tc := range cases {
		got, ok := dlTarget(tc.input)
		if ok != tc.ok || got != tc.want {
			t.Errorf("dlTarget(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDlErrorLine(t *testing.T) {
	cases := []struct {
		out  string
		want string
	}{
		{"yt-dlp: error: no such option: --remote-components\nType yt-dlp --help to see a list of all options.", "yt-dlp: error: no such option: --remote-components"},
		{"WARNING: x\nERROR: [youtube] abc: Requested format is not available", "ERROR: [youtube] abc: Requested format is not available"},
		{"something failed\n", "something failed"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := dlErrorLine(tc.out); got != tc.want {
			t.Errorf("dlErrorLine(%q) = %q, want %q", tc.out, got, tc.want)
		}
	}
}
