package owner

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
