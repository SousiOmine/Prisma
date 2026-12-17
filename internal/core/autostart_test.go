package core

import "testing"

func TestAutostartSettingDefaultsOnAndPersists(t *testing.T) {
	c := newTestCore(t)
	if !c.AutostartEnabled() {
		t.Fatal("autostart must default to on")
	}
	if err := c.SetAutostartEnabled(false); err != nil {
		t.Fatal(err)
	}
	if c.AutostartEnabled() {
		t.Fatal("autostart was not turned off")
	}
	c.Close()

	again, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if again.AutostartEnabled() {
		t.Fatal("autostart setting did not survive a restart")
	}
	if err := again.SetAutostartEnabled(true); err != nil {
		again.Close()
		t.Fatal(err)
	}
	again.Close()

	third, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer third.Close()
	if !third.AutostartEnabled() {
		t.Fatal("autostart setting did not turn back on")
	}
}
