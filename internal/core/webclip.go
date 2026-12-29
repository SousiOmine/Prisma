package core

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
	"github.com/SousiOmine/Prisma/internal/vault"
)

const (
	clipMaxPageBytes  = 4 << 20
	clipMaxBlocks     = 240
	clipMaxTextRunes  = 40000
	clipMaxImages     = 12
	clipMaxImageBytes = 5 << 20
	clipMaxImageTotal = 16 << 20
	clipUserAgent     = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36 Prisma/0.1"
)

// clipOEmbedURL is X's public oEmbed endpoint. It is a variable so tests
// can point it at a local server.
var clipOEmbedURL = "https://publish.twitter.com/oembed"

var (
	clipClient     = &http.Client{Timeout: 25 * time.Second}
	clipURLPattern = regexp.MustCompile(`https?://[^\s<>"']+`)
)

// AttachmentPath finds an attachment by its content-addressed file name in
// any registered library. The asset handler uses it to serve
// /.prisma/attachments/<name> to the WebView.
func (c *Core) AttachmentPath(name string) (string, error) {
	if !vault.AttachmentNamePattern.MatchString(name) {
		return "", errors.New("添付ファイル名が不正です")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return "", err
	}
	found := ""
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil {
			return true
		}
		p := lib.AttachmentPath(name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			found = p
			return false
		}
		return true
	})
	if found != "" {
		return found, nil
	}
	return "", notFoundError("添付ファイルが見つかりません")
}

// sharedClipContent is the fetched text of one shared item before it is
// written into a notebook.
type sharedClipContent struct {
	title     string
	targetURL string
	body      string
	page      *clipPage
	images    []clipImageData
}

// fetchSharedClip reads the text shared into Prisma and, when it contains a
// URL, downloads the page and its images. Network work happens here without
// holding c.mu.
func fetchSharedClip(text, subject string) (*sharedClipContent, error) {
	text = strings.TrimSpace(text)
	subject = strings.TrimSpace(subject)
	if text == "" {
		text = subject
	}
	if text == "" {
		return nil, errors.New("共有されたテキストがありません")
	}
	sc := &sharedClipContent{targetURL: firstURL(text)}
	if sc.targetURL != "" {
		sc.title, sc.page = clipWebPageFor(sc.targetURL, subject)
		if sc.page != nil {
			sc.images = downloadClipImages(sc.page.images)
		}
	} else {
		sc.title = subject
		if sc.title == "" {
			sc.title = firstLine(text)
		}
		sc.body = textClipHTML(text)
	}
	sc.title = clipTitle(sc.title, "共有メモ")
	return sc, nil
}

// bodyHTML composes the memo body with attachment links relative to
// notebookRel.
func (sc *sharedClipContent) bodyHTML(op *openedLibrary, notebookRel string) string {
	if sc.targetURL == "" {
		return sc.body
	}
	if sc.page != nil {
		return clipBodyHTML(saveClipImages(op, sc.images), notebookRel, sc.targetURL, sc.page)
	}
	return linkOnlyHTML(sc.targetURL)
}

// saveSharedClip writes the fetched content as a new memo in the given
// notebook and returns its detail.
func (c *Core) saveSharedClip(op *openedLibrary, libraryID, notebookID, notebookRel string, sc *sharedClipContent) (*MemoDetail, error) {
	now := time.Now()
	id := uuidv7.NewAt(now)
	doc := memo.New(id, now)
	doc.Title = sc.title
	doc.BodyHTML = sc.bodyHTML(op, notebookRel)
	rel := vault.MemoRelPath(notebookRel, id)
	_, d, err := createMemoLocked(op, memoWrite{libraryID: libraryID, notebookID: notebookID, relPath: rel}, doc)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// ClipShared turns text shared into Prisma into a new memo. When the text
// contains a URL the page's title, readable text and images are fetched;
// images are saved as content-addressed attachments. A page that cannot be
// fetched still yields a memo with the link.
//
// The library and the notebook the caller named are checked twice: once
// before the network work and once after it, under the lock that writes the
// memo. When the named notebook disappears while the page is being
// downloaded, ClipShared reports an ErrNotFound error instead of saving the
// memo into another notebook, because the caller explicitly chose that
// destination. Callers that want the clip to follow the current destination
// use ClipWeb, which re-resolves it.
func (c *Core) ClipShared(libraryID, notebookID, text, subject string) (*MemoDetail, error) {
	// Check the library and notebook before doing any network work, but do
	// not hold c.mu while fetching the page or downloading its images.
	c.mu.Lock()
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	if _, err := notebookRelFor(op, notebookID); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	sc, err := fetchSharedClip(text, subject)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	op, err = c.ensureOpenLocked(libraryID)
	if err != nil {
		return nil, err
	}
	notebookRel, err := notebookRelFor(op, notebookID)
	if err != nil {
		return nil, err
	}
	return c.saveSharedClip(op, libraryID, notebookID, notebookRel, sc)
}

// ClipSharedToDestination turns text shared into Prisma into a new memo in
// the configured web clip destination, creating the default "Webクリップ"
// notebook when needed. The share sheet uses it so the memo lands where the
// settings screen says instead of the notebook that happens to be open.
// Like ClipWeb, the destination is resolved again after downloading so a
// change made during the download is respected.
func (c *Core) ClipSharedToDestination(text, subject string) (*MemoDetail, error) {
	c.mu.Lock()
	dest, err := c.webClipDestinationLocked(true)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	op, err := c.ensureOpenLocked(dest.LibraryID)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	if _, err := notebookRelFor(op, dest.NotebookID); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	sc, err := fetchSharedClip(text, subject)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	dest, err = c.webClipDestinationLocked(true)
	if err != nil {
		return nil, err
	}
	op, err = c.ensureOpenLocked(dest.LibraryID)
	if err != nil {
		return nil, err
	}
	notebookRel, err := notebookRelFor(op, dest.NotebookID)
	if err != nil {
		return nil, err
	}
	return c.saveSharedClip(op, dest.LibraryID, dest.NotebookID, notebookRel, sc)
}

// notebookRelFor resolves a notebook ID to its folder relative to the
// library root. An empty ID means the library root.
func notebookRelFor(op *openedLibrary, notebookID string) (string, error) {
	return notebookRelForMsg(op, notebookID, "ノートブックが見つかりません")
}

// notebookRelForMsg is notebookRelFor with a custom message for a missing
// notebook.
func notebookRelForMsg(op *openedLibrary, notebookID, missing string) (string, error) {
	if notebookID == "" {
		return "", nil
	}
	rows, err := op.store.Notebooks()
	if err != nil {
		return "", err
	}
	for _, n := range rows {
		if n.ID == notebookID {
			return n.RelPath, nil
		}
	}
	return "", notFoundError(missing)
}

func firstURL(text string) string {
	m := clipURLPattern.FindString(text)
	if m == "" {
		return ""
	}
	return strings.TrimRightFunc(m, func(r rune) bool {
		return strings.ContainsRune(".,;:!?)]}>、。，．）］｝」』】", r)
	})
}

func firstLine(text string) string {
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text)
}

func clipTitle(title, fallback string) string {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		title = fallback
	}
	if utf8.RuneCountInString(title) > 120 {
		r := []rune(title)
		title = string(r[:120]) + "…"
	}
	return title
}
