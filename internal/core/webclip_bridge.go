package core

import (
	"errors"
	"path"
	"strings"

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
