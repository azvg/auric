package core

import (
	"os"
	"strings"
	"testing"
)

func TestInitDLCookieAppliesAndClears(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("YT_COOKIE", "SID=testvalue")
	InitDLCookie()
	if DLCookieFile != "cookies.txt" {
		t.Fatalf("DLCookieFile = %q, want cookies.txt", DLCookieFile)
	}
	data, err := os.ReadFile("cookies.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "SID\ttestvalue") {
		t.Fatalf("cookies.txt missing SID cookie: %q", data)
	}
	t.Setenv("YT_COOKIE", "")
	InitDLCookie()
	if DLCookieFile != "" {
		t.Fatalf("DLCookieFile = %q, want empty", DLCookieFile)
	}
	if _, err := os.Stat("cookies.txt"); !os.IsNotExist(err) {
		t.Fatalf("cookies.txt still exists, err = %v", err)
	}
}
