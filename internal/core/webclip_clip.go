package core

import (
	"crypto/subtle"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"

	"github.com/SousiOmine/Prisma/internal/device"
	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
	"github.com/SousiOmine/Prisma/internal/vault"
)

func (c *Core) ClipWeb(input WebClipInput) (*WebClipResult, error) {
	target, rawHTML, err := validateClipInput(input)
	if err != nil {
		return nil, err
	}
	page := parseClipPage(rawHTML, target)
	title := clipPageTitle(input.Title, page, target)

	// Resolve the destination (creating the default notebook when needed)
	// before downloading images, but keep the lock off during network I/O.
	if err := c.checkClipDestination(); err != nil {
		return nil, err
	}
	images := downloadClipImages(page.images)

	// Second lock: re-resolve the destination instead of trusting the one
	// read before the download. While images were downloading, the notebook
	// may have been renamed (same ID, new folder and name), moved, deleted
	// or the library removed. Saving into the freshly resolved destination
	// keeps the memo and its attachment links on the current folder, and the
	// result reports the current notebook name.
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saveClipLocked(target, title, page, images)
}

// validateClipInput checks the URL and page size and returns the trimmed
// values.
func validateClipInput(input WebClipInput) (target, rawHTML string, err error) {
	target = strings.TrimSpace(input.URL)
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", errors.New("WebページのURLが不正です")
	}
	if len(target) > 4096 {
		return "", "", errors.New("URLが長すぎます")
	}
	rawHTML = strings.TrimSpace(input.HTML)
	if len(rawHTML) > clipMaxPageBytes {
		return "", "", errors.New("ページが大きすぎます")
	}
	return target, rawHTML, nil
}

// parseClipPage extracts the readable page from the HTML the browser sent.
// An empty or unparsable HTML yields an empty page.
func parseClipPage(rawHTML, target string) *clipPage {
	if rawHTML != "" {
		if root, err := xhtml.Parse(strings.NewReader(rawHTML)); err == nil {
			if page := extractClipPage(root, target); page != nil {
				return page
			}
		}
	}
	return &clipPage{}
}

// clipPageTitle picks the memo title: the extension's title, then the page's
// own title, then the host name.
func clipPageTitle(inputTitle string, page *clipPage, target string) string {
	title := clipTitle(strings.TrimSpace(inputTitle), "")
	if title == "" && page != nil {
		title = clipTitle(page.title, "")
	}
	if title == "" {
		title = clipTitle(hostLabel(target), "ウェブクリップ")
	}
	return title
}

// checkClipDestination resolves the destination under the lock and releases
// it again, so the caller can download images without holding the lock.
func (c *Core) checkClipDestination() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	dest, err := c.webClipDestinationLocked(true)
	if err != nil {
		return err
	}
	op, err := c.ensureOpenLocked(dest.LibraryID)
	if err != nil {
		return err
	}
	_, err = notebookRelFor(op, dest.NotebookID)
	return err
}

// saveClipLocked writes the clipped memo into the freshly resolved
// destination. The caller holds c.mu.
func (c *Core) saveClipLocked(target, title string, page *clipPage, images []clipImageData) (*WebClipResult, error) {
	dest, err := c.webClipDestinationLocked(true)
	if err != nil {
		return nil, err
	}
	op, err := c.ensureOpenLocked(dest.LibraryID)
	if err != nil {
		return nil, err
	}
	notebookRel, err := notebookRelFor(op, dest.NotebookID)
	if err != nil {
		return nil, err
	}
	body := clipBodyHTML(saveClipImages(op, images), notebookRel, target, page)

	now := time.Now()
	id := uuidv7.NewAt(now)
	doc := memo.New(id, now)
	doc.Title = title
	doc.BodyHTML = body
	doc.SourceURL = target
	rel := vault.MemoRelPath(notebookRel, id)
	if _, _, err := createMemoLocked(op, memoWrite{libraryID: dest.LibraryID, notebookID: dest.NotebookID, relPath: rel}, doc); err != nil {
		return nil, err
	}
	return &WebClipResult{
		ID:           id,
		Title:        title,
		LibraryID:    dest.LibraryID,
		NotebookID:   dest.NotebookID,
		NotebookName: dest.NotebookName,
	}, nil
}

// ValidWebClipToken accepts the hex tokens browser extensions generate.
func ValidWebClipToken(token string) bool {
	if len(token) < 32 || len(token) > 128 {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// AddWebClipToken records a browser extension token after the user allowed
// the connection request in the app.
func (c *Core) AddWebClipToken(token, client string) error {
	token = strings.TrimSpace(token)
	if !ValidWebClipToken(token) {
		return errors.New("接続トークンが不正です")
	}
	client = strings.TrimSpace(client)
	if utf8.RuneCountInString(client) > 60 {
		client = string([]rune(client)[:60])
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return err
	}
	for _, t := range c.dev.Settings.WebClip.Tokens {
		if t.Token == token {
			return nil
		}
	}
	c.dev.Settings.WebClip.Tokens = append(c.dev.Settings.WebClip.Tokens, device.WebClipToken{
		Token: token, Client: client, CreatedAt: memo.FormatTime(time.Now()),
	})
	return c.dev.Save()
}

// HasWebClipToken reports whether token belongs to a paired extension.
func (c *Core) HasWebClipToken(token string) bool {
	if token == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	for _, t := range c.dev.Settings.WebClip.Tokens {
		if subtle.ConstantTimeCompare([]byte(t.Token), []byte(token)) == 1 {
			return true
		}
	}
	return false
}

// ClearWebClipTokens forgets every paired browser extension.
func (c *Core) ClearWebClipTokens() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return err
	}
	if len(c.dev.Settings.WebClip.Tokens) == 0 {
		return nil
	}
	c.dev.Settings.WebClip.Tokens = nil
	return c.dev.Save()
}
