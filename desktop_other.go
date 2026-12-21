//go:build !windows

package main

// onSecondInstance brings the existing window back on platforms that keep a
// single window per running app.
func (s *AppService) onSecondInstance() {
	s.showWindow()
}
