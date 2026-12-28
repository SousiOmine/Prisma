package main

import (
	"errors"
	"testing"
)

func TestOpenExternalURL(t *testing.T) {
	old := desktopOpenURL
	t.Cleanup(func() { desktopOpenURL = old })
	opened := ""
	desktopOpenURL = func(_ *AppService, target string) error {
		opened = target
		return nil
	}
	svc := &AppService{}

	if err := svc.OpenExternalURL(" https://example.com/a?b=1 "); err != nil {
		t.Fatal(err)
	}
	if opened != "https://example.com/a?b=1" {
		t.Fatalf("opened = %q", opened)
	}
	if err := svc.OpenExternalURL("http://example.com/"); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		"", "javascript:alert(1)", "file:///etc/passwd", "mailto:a@example.com",
		"https://", "http://", "example.com",
	} {
		opened = ""
		if err := svc.OpenExternalURL(bad); err == nil {
			t.Errorf("OpenExternalURL(%q) did not fail", bad)
		}
		if opened != "" {
			t.Errorf("OpenExternalURL(%q) opened %q", bad, opened)
		}
	}

	desktopOpenURL = func(_ *AppService, _ string) error { return errors.New("失敗") }
	if err := svc.OpenExternalURL("https://example.com/"); err == nil {
		t.Error("browser error was swallowed")
	}
}
