package main

import (
	"log"
	"time"

	"github.com/SousiOmine/Prisma/internal/watch"
)

// libraryChangedEvent tells the frontend that files in the active library
// changed outside the app, so its views can follow without a reload button.
const libraryChangedEvent = "prisma:library-changed"

// libraryWatchDelay is the quiet period before a burst of file system events
// triggers one rescan. Sync tools write many files at once.
const libraryWatchDelay = 600 * time.Millisecond

// LibraryChange is the payload of "prisma:library-changed".
type LibraryChange struct {
	LibraryID        string `json:"libraryId"`
	Added            int    `json:"added"`
	Updated          int    `json:"updated"`
	Removed          int    `json:"removed"`
	NotebooksChanged bool   `json:"notebooksChanged"`
}

type libraryWatcher struct {
	libID string
	root  string
	w     *watch.Watcher
}

// ensureLibraryWatch makes the file watcher follow libraryID. The watcher is
// replaced when another library becomes active.
func (s *AppService) ensureLibraryWatch(libraryID string) {
	info, err := s.core.OpenLibrary(libraryID)
	if err != nil {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.watch != nil && s.watch.libID == libraryID && s.watch.root == info.Path {
		return
	}
	s.stopWatchLocked()
	w, err := watch.New(info.Path, libraryWatchDelay, func() {
		s.onLibraryFilesChanged(libraryID)
	})
	if err != nil {
		log.Printf("prisma: ライブラリの変更を監視できません: %v", err)
		return
	}
	s.watch = &libraryWatcher{libID: libraryID, root: info.Path, w: w}
}

func (s *AppService) stopWatchLocked() {
	if s.watch != nil {
		s.watch.w.Close()
		s.watch = nil
	}
}

// stopLibraryWatch stops watching when libraryID is no longer shown.
func (s *AppService) stopLibraryWatch(libraryID string) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.watch != nil && s.watch.libID == libraryID {
		s.stopWatchLocked()
	}
}

// closeLibraryWatch stops the watcher when the app quits.
func (s *AppService) closeLibraryWatch() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.stopWatchLocked()
}

// onLibraryFilesChanged rescans the watched library and tells the frontend
// when the scan found anything the screen shows. It runs on the watcher
// goroutine.
func (s *AppService) onLibraryFilesChanged(libraryID string) {
	res, err := s.core.RefreshLibrary(libraryID)
	if err != nil {
		log.Printf("prisma: ライブラリの再読み込みに失敗しました: %v", err)
		return
	}
	if !res.Changed() {
		return
	}
	s.watchMu.Lock()
	still := s.watch != nil && s.watch.libID == libraryID
	s.watchMu.Unlock()
	if !still || s.app == nil {
		return
	}
	s.app.Event.Emit(libraryChangedEvent, LibraryChange{
		LibraryID:        libraryID,
		Added:            res.Added,
		Updated:          res.Updated,
		Removed:          res.Removed,
		NotebooksChanged: res.NotebooksChanged,
	})
}
