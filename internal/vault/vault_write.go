package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = writeFileAtomic(path, data)
	return err
}

func writeFileAtomic(dst string, data []byte) (FileStat, error) {
	dir := filepath.Dir(dst)
	f, err := os.CreateTemp(dir, ".prisma-tmp-*")
	if err != nil {
		return FileStat{}, err
	}
	tmp := f.Name()
	cleanup := func() {
		f.Close()
		os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return FileStat{}, err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return FileStat{}, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return FileStat{}, err
	}
	_ = os.Chmod(tmp, 0o644)
	if err := replaceFile(tmp, dst, data, fileOps{rename: os.Rename, sleep: time.Sleep}); err != nil {
		os.Remove(tmp)
		return FileStat{}, err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return FileStat{}, err
	}
	return FileStat{Size: st.Size(), ModTime: st.ModTime().UnixNano()}, nil
}

// replaceFile makes dst hold the content that was written to tmp. The normal
// path is a rename, which replaces dst atomically. On Windows, sync tools,
// antivirus scanners and the search indexer briefly open a memo, and the
// rename then fails with "Access is denied"; so the rename is retried and,
// when it still fails, the content is written into the existing file in place.
// fileOps are the two system calls replaceFile uses, injectable for tests.
type fileOps struct {
	rename func(string, string) error
	sleep  func(time.Duration)
}

func replaceFile(tmp, dst string, data []byte, ops fileOps) error {
	err := renameWithRetry(ops.rename, ops.sleep, tmp, dst)
	if err == nil {
		return nil
	}
	if st, serr := os.Stat(dst); serr != nil || st.IsDir() {
		return err
	}
	f, ferr := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0)
	if ferr != nil {
		return err
	}
	if _, werr := f.Write(data); werr != nil {
		f.Close()
		return err
	}
	if serr := f.Sync(); serr != nil {
		f.Close()
		return err
	}
	if cerr := f.Close(); cerr != nil {
		return err
	}
	return nil
}

// renameWithRetry calls rename up to six times with doubling delays (25 ms to
// 400 ms), for a total wait of under a second.
func renameWithRetry(rename func(string, string) error, sleep func(time.Duration), src, dst string) error {
	const attempts = 6
	delay := 25 * time.Millisecond
	var err error
	for i := 0; i < attempts; i++ {
		if err = rename(src, dst); err == nil {
			return nil
		}
		if i == attempts-1 {
			break
		}
		sleep(delay)
		delay *= 2
	}
	return err
}
