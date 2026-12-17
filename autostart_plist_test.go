package main

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestAutostartPlistBodyIsWellFormed(t *testing.T) {
	exe := "/Applications/Prisma & Co.app/Contents/MacOS/Prisma"
	body := string(autostartPlistBody(autostartIdentifier, exe, []string{autostartFlag}))
	dec := xml.NewDecoder(strings.NewReader(body))
	for {
		_, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("plist is not valid XML: %v\n%s", err, body)
		}
	}
	for _, want := range []string{
		"<string>" + autostartIdentifier + "</string>",
		"<string>/Applications/Prisma &amp; Co.app/Contents/MacOS/Prisma</string>",
		"<string>--autostart</string>",
		"<key>RunAtLoad</key>",
		"<true/>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("plist missing %q\n%s", want, body)
		}
	}
}

func TestLaunchedAtLogin(t *testing.T) {
	if launchedAtLogin([]string{"/usr/bin/prisma"}) {
		t.Error("a normal launch must not count as a login launch")
	}
	if !launchedAtLogin([]string{"/usr/bin/prisma", autostartFlag}) {
		t.Error("the login launch flag was not detected")
	}
	if launchedAtLogin([]string{"/usr/bin/prisma", "--autostart=1"}) {
		t.Error("only the exact flag counts")
	}
}
