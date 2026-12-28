// Package watch reports that files under a folder changed. It wraps
// fsnotify with a recursive directory watch and a quiet-period debounce, so a
// sync tool that writes many files at once produces one callback.
package watch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SousiOmine/Prisma/internal/fsattr"
	"github.com/fsnotify/fsnotify"
)

// Watcher watches root and its subdirectories. onChange runs on the watcher's
// own goroutine once events have been quiet for delay.
type Watcher struct {
	root     string
	delay    time.Duration
	onChange func()

	fw   *fsnotify.Watcher
	dirs map[string]struct{}
	done chan struct{}
	once sync.Once
}

// New starts watching root. Hidden folders are skipped: .prisma holds
// app-managed attachments and metadata, and sync tools keep their own caches
// in hidden folders. The callback runs without any lock held; it may call back
// into the watcher through Close.
func New(root string, delay time.Duration, onChange func()) (*Watcher, error) {
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		root:     root,
		delay:    delay,
		onChange: onChange,
		fw:       fw,
		dirs:     make(map[string]struct{}),
		done:     make(chan struct{}),
	}
	if err := w.syncDirs(); err != nil {
		_ = fw.Close()
		return nil, err
	}
	go w.loop()
	return w, nil
}

// Close stops the watcher. It is safe to call more than once.
func (w *Watcher) Close() {
	w.once.Do(func() {
		close(w.done)
		_ = w.fw.Close()
	})
}

func (w *Watcher) loop() {
	var timer *time.Timer
	var fire <-chan time.Time
	reset := func() {
		if timer == nil {
			timer = time.NewTimer(w.delay)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(w.delay)
		}
		fire = timer.C
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-w.done:
			return
		case ev, ok := <-w.fw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			reset()
		case _, ok := <-w.fw.Errors:
			if !ok {
				return
			}
			// A queue overflow or a vanished directory can drop events.
			// Re-check the watches and let a scan catch up below.
			_ = w.syncDirs()
			reset()
		case <-fire:
			fire = nil
			_ = w.syncDirs()
			if w.onChange != nil {
				w.onChange()
			}
		}
	}
}

// syncDirs adds watches for directories that appeared below root and drops
// watches for directories that disappeared. It runs on the loop goroutine.
func (w *Watcher) syncDirs() error {
	seen := make(map[string]struct{}, len(w.dirs))
	err := filepath.WalkDir(w.root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if p == w.root {
				return walkErr
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if p != w.root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || fsattr.HiddenDir(p, d)) {
			return filepath.SkipDir
		}
		seen[p] = struct{}{}
		if _, ok := w.dirs[p]; ok {
			return nil
		}
		if err := w.fw.Add(p); err != nil {
			if p == w.root {
				return err
			}
			return nil
		}
		w.dirs[p] = struct{}{}
		return nil
	})
	if err != nil {
		return err
	}
	for p := range w.dirs {
		if _, ok := seen[p]; !ok {
			_ = w.fw.Remove(p)
			delete(w.dirs, p)
		}
	}
	return nil
}
