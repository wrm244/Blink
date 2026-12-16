package service

import "testing"

func TestOpenURLRejectsUnsafeOrMalformed(t *testing.T) {
	s := &BreakService{}
	bad := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ftp://example.com",
		"mailto:someone@example.com",
		"http://",
		"https:///no-host",
		"://missing-scheme",
		"http://exa mple.com/%zz",
	}
	for _, url := range bad {
		if err := s.OpenURL(url); err == nil {
			t.Errorf("OpenURL(%q) = nil, want validation error", url)
		}
	}
}
