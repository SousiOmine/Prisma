//go:build windows

package main

import (
	"errors"
	"log"
)

// onSecondInstance runs when Prisma is launched again while it is already
// running. On Windows each window may live on a different virtual desktop:
// if none of the windows is on the desktop where the launch happened, a new
// window is opened there instead of pulling an old window over. Hidden windows
// count too, so a window parked in the tray on this desktop is shown again.
func (s *AppService) onSecondInstance() {
	if s.isQuitting() {
		return
	}
	windows := s.windowList()
	if len(windows) == 0 {
		return
	}
	checked := false
	for _, w := range windows {
		if w == nil {
			continue
		}
		hwnd := uintptr(w.NativeWindow())
		if hwnd == 0 {
			continue
		}
		onCurrent, err := isWindowOnCurrentDesktop(hwnd)
		if err != nil {
			log.Printf("prisma: 仮想デスクトップを確認できません: %v", err)
			continue
		}
		checked = true
		if onCurrent {
			s.showWindowOn(w)
			return
		}
	}
	if !checked {
		s.showWindow()
		return
	}
	if err := s.openWindowOnCurrentDesktop(); err != nil {
		log.Printf("prisma: ウィンドウを作成できません: %v", err)
		s.showWindow()
	}
}

// openWindowOnCurrentDesktop opens another window in this process. Windows
// places new windows on the virtual desktop that is active when they are
// created, so the wait for a second launch ends on the caller's desktop.
func (s *AppService) openWindowOnCurrentDesktop() error {
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	win := s.app.Window.NewWithOptions(prismaWindowOptions(false))
	if win == nil {
		return errors.New("ウィンドウを作成できませんでした")
	}
	s.attachWindow(win)
	s.showWindowOn(win)
	return nil
}
