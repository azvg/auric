package owner

import "testing"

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
