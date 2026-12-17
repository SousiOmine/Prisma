package core

// AutostartEnabled reports whether Prisma should start at login on this
// device. Until the user turns it off, the default is on.
func (c *Core) AutostartEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dev.Settings.Autostart == nil {
		return true
	}
	return *c.dev.Settings.Autostart
}

// SetAutostartEnabled stores the login autostart preference for this device.
func (c *Core) SetAutostartEnabled(enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := enabled
	c.dev.Settings.Autostart = &v
	return c.dev.Save()
}
