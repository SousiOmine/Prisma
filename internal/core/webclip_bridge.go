package core

import (
	"crypto/subtle"
	"errors"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"

	"github.com/SousiOmine/Prisma/internal/device"
	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/uuidv7"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// DefaultWebClipNotebook is the notebook that receives browser clips when the
// user has not picked another destination on this device.
const DefaultWebClipNotebook = "Webクリップ"

// WebClipRootName is the display name of the destination that saves clips
// directly in the library root without a notebook.
const WebClipRootName = "トップレベル"

// WebClipInput is a page handed over by the browser extension. HTML is the
// page as the browser rendered it; an empty HTML saves the link and title.
type WebClipInput struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	HTML  string `json:"html"`
}

// WebClipResult describes the memo created from a browser clip.
type WebClipResult struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	LibraryID    string `json:"libraryId"`
	NotebookID   string `json:"notebookId"`
	NotebookName string `json:"notebookName"`
}

// WebClipDestination is the notebook or library root that receives browser
// clips. IsDefault marks the automatic "Webクリップ" notebook used when no
// other destination is chosen.
type WebClipDestination struct {
	LibraryID    string `json:"libraryId"`
	LibraryName  string `json:"libraryName"`
	NotebookID   string `json:"notebookId"`
	NotebookName string `json:"notebookName"`
	IsDefault    bool   `json:"isDefault"`
}

// WebClipChoice is one notebook or library root the user can pick as the clip
// destination. An empty NotebookID means the library root.
type WebClipChoice struct {
	LibraryID    string `json:"libraryId"`
	LibraryName  string `json:"libraryName"`
	NotebookID   string `json:"notebookId"`
	NotebookName string `json:"notebookName"`
	RelPath      string `json:"relPath"`
}

// WebClipSettings is what the settings screen shows: the stored destination,
// the effective destination, the notebooks it can be changed to and how many
// browser extensions are paired.
type WebClipSettings struct {
	StoredLibraryID  string             `json:"storedLibraryId"`
	StoredNotebookID string             `json:"storedNotebookId"`
	Destination      WebClipDestination `json:"destination"`
	Choices          []WebClipChoice    `json:"choices"`
	PairedCount      int                `json:"pairedCount"`
	Clients          []string           `json:"clients"`
}

// WebClipSettings returns the clip destination and the choices for it.
func (c *Core) WebClipSettings() (WebClipSettings, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return WebClipSettings{}, err
	}
	return c.webClipSettingsLocked(), nil
}

func (c *Core) webClipSettingsLocked() WebClipSettings {
	out := WebClipSettings{
		Choices:     []WebClipChoice{},
		PairedCount: len(c.dev.Settings.WebClip.Tokens),
		Clients:     []string{},
	}
	seenClient := map[string]bool{}
	for _, t := range c.dev.Settings.WebClip.Tokens {
		name := strings.TrimSpace(t.Client)
		if name == "" {
			name = "ブラウザ拡張"
		}
		if !seenClient[name] {
			seenClient[name] = true
			out.Clients = append(out.Clients, name)
		}
	}
	if dest, err := c.webClipDestinationLocked(false); err == nil {
		out.Destination = dest
		if !dest.IsDefault {
			out.StoredLibraryID = c.dev.Settings.WebClip.LibraryID
			out.StoredNotebookID = c.dev.Settings.WebClip.NotebookID
		}
	}
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil {
			return true
		}
		op, err := c.ensureOpenLocked(lib.Meta.ID)
		if err != nil {
			return true
		}
		rows, err := op.store.Notebooks()
		if err != nil {
			return true
		}
		out.Choices = append(out.Choices, WebClipChoice{
			LibraryID:    lib.Meta.ID,
			LibraryName:  lib.Meta.Name,
			NotebookID:   "",
			NotebookName: WebClipRootName,
			RelPath:      "",
		})
		for _, r := range rows {
			out.Choices = append(out.Choices, WebClipChoice{
				LibraryID:    lib.Meta.ID,
				LibraryName:  lib.Meta.Name,
				NotebookID:   r.ID,
				NotebookName: r.Name,
				RelPath:      r.RelPath,
			})
		}
		return true
	})
	return out
}

// SetWebClipDestination picks where browser clips are saved. Empty
// libraryID and notebookID restore the default "Webクリップ" notebook. A
// non-empty libraryID with an empty notebookID saves at the library root.
func (c *Core) SetWebClipDestination(libraryID, notebookID string) (WebClipSettings, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkOpenLocked(); err != nil {
		return WebClipSettings{}, err
	}
	libraryID = strings.TrimSpace(libraryID)
	notebookID = strings.TrimSpace(notebookID)
	if libraryID == "" && notebookID == "" {
		c.dev.Settings.WebClip.LibraryID = ""
		c.dev.Settings.WebClip.NotebookID = ""
		if err := c.dev.Save(); err != nil {
			return WebClipSettings{}, err
		}
		return c.webClipSettingsLocked(), nil
	}
	if libraryID == "" {
		return WebClipSettings{}, errors.New("保存先のノートブックを選び直してください")
	}
	op, err := c.ensureOpenLocked(libraryID)
	if err != nil {
		return WebClipSettings{}, notFoundError("保存先のライブラリが見つかりません")
	}
	if _, err := notebookRelForMsg(op, notebookID, "保存先のノートブックが見つかりません"); err != nil {
		return WebClipSettings{}, err
	}
	c.dev.Settings.WebClip.LibraryID = libraryID
	c.dev.Settings.WebClip.NotebookID = notebookID
	if err := c.dev.Save(); err != nil {
		return WebClipSettings{}, err
	}
	return c.webClipSettingsLocked(), nil
}

// WebClipDestination returns the effective clip destination without creating
// the default notebook. The extension shows it before saving.
func (c *Core) WebClipDestination() (WebClipDestination, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.webClipDestinationLocked(false)
}

// webClipDestinationLocked resolves where browser clips go. The stored
// notebook or library root wins while its library exists; otherwise the first
// usable library's root "Webクリップ" notebook is used and, when create is
// true, created on demand.
func (c *Core) webClipDestinationLocked(create bool) (WebClipDestination, error) {
	if err := c.checkOpenLocked(); err != nil {
		return WebClipDestination{}, err
	}
	wc := c.dev.Settings.WebClip
	if wc.LibraryID != "" {
		if op, err := c.ensureOpenLocked(wc.LibraryID); err == nil {
			if wc.NotebookID == "" {
				return WebClipDestination{
					LibraryID:    wc.LibraryID,
					LibraryName:  c.libraryNameLocked(wc.LibraryID),
					NotebookID:   "",
					NotebookName: WebClipRootName,
				}, nil
			}
			if rows, err := op.store.Notebooks(); err == nil {
				for _, r := range rows {
					if r.ID == wc.NotebookID {
						return WebClipDestination{
							LibraryID:    wc.LibraryID,
							LibraryName:  c.libraryNameLocked(wc.LibraryID),
							NotebookID:   r.ID,
							NotebookName: r.Name,
						}, nil
					}
				}
			}
		}
	}

	var dest WebClipDestination
	var destErr error
	found := false
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil {
			return true
		}
		op, err := c.ensureOpenLocked(lib.Meta.ID)
		if err != nil {
			return true
		}
		rows, err := op.store.Notebooks()
		if err != nil {
			return true
		}
		for _, r := range rows {
			if r.ParentID == "" && r.Name == DefaultWebClipNotebook {
				dest = WebClipDestination{
					LibraryID:    lib.Meta.ID,
					LibraryName:  lib.Meta.Name,
					NotebookID:   r.ID,
					NotebookName: r.Name,
					IsDefault:    true,
				}
				found = true
				return false
			}
		}
		if !create {
			dest = WebClipDestination{
				LibraryID:    lib.Meta.ID,
				LibraryName:  lib.Meta.Name,
				NotebookName: DefaultWebClipNotebook,
				IsDefault:    true,
			}
			found = true
			return false
		}
		rel := path.Join("", DefaultWebClipNotebook)
		if _, _, err := op.lib.CreateNotebook("", DefaultWebClipNotebook); err != nil {
			// The folder may already exist without having been scanned yet.
			if _, rerr := c.refreshLocked(op); rerr != nil {
				destErr = err
				found = true
				return false
			}
			if nb, nerr := c.notebookInfoByRelLocked(op, rel); nerr == nil {
				dest = WebClipDestination{
					LibraryID:    lib.Meta.ID,
					LibraryName:  lib.Meta.Name,
					NotebookID:   nb.ID,
					NotebookName: nb.Name,
					IsDefault:    true,
				}
			} else {
				destErr = err
			}
			found = true
			return false
		}
		if _, err := c.refreshLocked(op); err != nil {
			destErr = err
			found = true
			return false
		}
		nb, err := c.notebookInfoByRelLocked(op, rel)
		if err != nil {
			destErr = err
			found = true
			return false
		}
		dest = WebClipDestination{
			LibraryID:    lib.Meta.ID,
			LibraryName:  lib.Meta.Name,
			NotebookID:   nb.ID,
			NotebookName: nb.Name,
			IsDefault:    true,
		}
		found = true
		return false
	})
	if found {
		return dest, destErr
	}
	return WebClipDestination{}, errors.New("ライブラリがありません。Prismaでライブラリを作成してください")
}

func (c *Core) libraryNameLocked(id string) string {
	name := ""
	c.forEachLibraryLocked(func(_ string, lib *vault.Library) bool {
		if lib == nil || lib.Meta.ID != id {
			return true
		}
		name = lib.Meta.Name
		return false
	})
	return name
}

// ClipWeb saves a page sent by the browser extension as a new memo into the
// configured destination notebook, creating the default notebook when needed.
func (c *Core) ClipWeb(input WebClipInput) (*WebClipResult, error) {
	target := strings.TrimSpace(input.URL)
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("WebページのURLが不正です")
	}
	if len(target) > 4096 {
		return nil, errors.New("URLが長すぎます")
	}
	rawHTML := strings.TrimSpace(input.HTML)
	if len(rawHTML) > clipMaxPageBytes {
		return nil, errors.New("ページが大きすぎます")
	}

	var page *clipPage
	if rawHTML != "" {
		if root, herr := xhtml.Parse(strings.NewReader(rawHTML)); herr == nil {
			page = extractClipPage(root, target)
		}
	}
	title := clipTitle(strings.TrimSpace(input.Title), "")
	if title == "" && page != nil {
		title = clipTitle(page.title, "")
	}
	if title == "" {
		title = clipTitle(hostLabel(target), "ウェブクリップ")
	}
	if page == nil {
		page = &clipPage{}
	}

	// Resolve the destination (creating the default notebook when needed)
	// before downloading images, but keep the lock off during network I/O.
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

	images := downloadClipImages(page.images)

	// Second lock: re-resolve the destination instead of trusting the one
	// read before the download. While images were downloading, the notebook
	// may have been renamed (same ID, new folder and name), moved, deleted
	// or the library removed. Saving into the freshly resolved destination
	// keeps the memo and its attachment links on the current folder, and the
	// result reports the current notebook name.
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
