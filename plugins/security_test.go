package plugins

import "testing"

func TestValidPluginName(t *testing.T) {
	valid := []string{"myplugin", "foo-bar_1", "ext2", "A", "a-b_c-9"}
	for _, name := range valid {
		if !validPluginName(name) {
			t.Errorf("validPluginName(%q) = false, want true", name)
		}
	}
	invalid := []string{
		"",
		"../../main",
		"ext_../../main",
		"foo/bar",
		"foo.go",
		"foo bar",
		"foo;rm",
		"foo\nbar",
		".",
		"..",
		"foo.txt",
	}
	for _, name := range invalid {
		if validPluginName(name) {
			t.Errorf("validPluginName(%q) = true, want false", name)
		}
	}
}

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

func TestMaskEnvValue(t *testing.T) {
	cases := []struct {
		key, value, want string
	}{
		{"DATABASE_URL", "postgres://u:p@h/db", "********"},
		{"YT_COOKIE", "abc123", "********"},
		{"TG_TOKEN", "123:abc", "********"},
		{"MY_API_KEY", "secret", "********"},
		{"BOT_SECRET", "s3cr3t", "********"},
		{"ADMIN_PASSWORD", "hunter2", "********"},
		{"AUTH_TOKEN", "tok", "********"},
		{"BOT_MODE", "private", "private"},
		{"BOT_LANG", "en", "en"},
		{"TZ", "Asia/Karachi", "Asia/Karachi"},
		{"BOT_PREFIX", ".", "."},
	}
	for _, tc := range cases {
		if got := maskEnvValue(tc.key, tc.value); got != tc.want {
			t.Errorf("maskEnvValue(%q, %q) = %q, want %q", tc.key, tc.value, got, tc.want)
		}
	}
}

func TestValidEnvKeyAndValue(t *testing.T) {
	for _, key := range []string{"BOT_MODE", "A", "A1_B2"} {
		if !validEnvKey(key) {
			t.Errorf("validEnvKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"", "bot_mode", "A-B", "A B", "A.B", "A\nB"} {
		if validEnvKey(key) {
			t.Errorf("validEnvKey(%q) = true, want false", key)
		}
	}
	if !validEnvValue("private") {
		t.Error("validEnvValue(\"private\") = false, want true")
	}
	for _, v := range []string{"a\nB=1", "a\rb", "line1\nline2"} {
		if validEnvValue(v) {
			t.Errorf("validEnvValue(%q) = true, want false", v)
		}
	}
}
