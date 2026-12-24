package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

type clipBlock struct {
	kind string
	text string
}

type clipImage struct {
	src string
	alt string
}

type clipPage struct {
	title       string
	description string
	blocks      []clipBlock
	images      []clipImage
}

// clipWebPageFor fetches target and returns the title to use and the parsed
// page. The page is nil when the page could not be fetched or has no readable
// content; the caller then saves a link-only memo.
func clipWebPageFor(target, subject string) (string, *clipPage) {
	var page *clipPage
	var err error
	if clipXStatusURL(target) {
		page, err = fetchXPost(target)
	} else {
		page, err = fetchWebPage(target)
	}
	if err != nil || page == nil || (page.title == "" && len(page.blocks) == 0) {
		title := subject
		if title == "" {
			title = hostLabel(target)
		}
		return title, nil
	}
	title := page.title
	if title == "" {
		title = subject
	}
	if title == "" {
		title = hostLabel(target)
	}
	return title, page
}

func fetchWebPage(rawURL string) (*clipPage, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", clipUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" {
		if mt, _, err := mime.ParseMediaType(ct); err == nil && mt != "" &&
			mt != "text/html" && mt != "application/xhtml+xml" && !strings.HasSuffix(mt, "+xml") {
			return nil, fmt.Errorf("HTML ではないページです: %s", mt)
		}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, clipMaxPageBytes))
	if err != nil {
		return nil, err
	}
	var r io.Reader = bytes.NewReader(raw)
	if decoded, derr := charset.NewReader(bytes.NewReader(raw), ct); derr == nil {
		r = decoded
	}
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	pageURL := resp.Request.URL.String()
	return extractClipPage(root, pageURL), nil
}

// clipXStatusURL reports a post URL on X or the old Twitter domain.
func clipXStatusURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
	default:
		return false
	}
	return strings.Contains(u.Path, "/status/")
}

// fetchXPost reads a post through X's oEmbed endpoint, the public interface
// X documents for embedding posts. An ordinary request to x.com only gets a
// JavaScript shell, so this is the supported way to get the post text.
func fetchXPost(rawURL string) (*clipPage, error) {
	q := url.Values{}
	q.Set("url", rawURL)
	q.Set("omit_script", "1")
	req, err := http.NewRequest(http.MethodGet, clipOEmbedURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var data struct {
		AuthorName string `json:"author_name"`
		AuthorURL  string `json:"author_url"`
		HTML       string `json:"html"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return nil, err
	}
	return xPostPage(data.AuthorName, data.AuthorURL, data.HTML), nil
}

// xPostPage turns the blockquote X's oEmbed reply carries into the same
// clipPage the HTML extractor builds: the post text, then the author and
// the date.
func xPostPage(authorName, authorURL, embedHTML string) *clipPage {
	page := &clipPage{}
	authorName = cleanClipText(authorName)
	handle := ""
	if u, err := url.Parse(authorURL); err == nil {
		handle = strings.Trim(u.Path, "/")
		if i := strings.Index(handle, "/"); i >= 0 {
			handle = handle[:i]
		}
		if strings.HasPrefix(handle, "@") {
			handle = handle[1:]
		}
	}
	switch {
	case authorName != "" && handle != "":
		page.title = authorName + " (@" + handle + ") on X"
	case authorName != "":
		page.title = authorName + " on X"
	}
	root, err := html.Parse(strings.NewReader(embedHTML))
	if err != nil {
		return page
	}
	var postText string
	var anchors []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "p" && postText == "" {
				postText = cleanClipText(clipNodeText(n))
			}
			if n.Data == "a" {
				anchors = append(anchors, cleanClipText(clipNodeText(n)))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	// The last link of the blockquote is the post date; earlier links, if
	// any, are part of the post text.
	dateText := ""
	if len(anchors) > 0 {
		dateText = anchors[len(anchors)-1]
	}
	if postText != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: postText})
	}
	author := authorName
	if handle != "" {
		if author != "" {
			author += " (@" + handle + ")"
		} else {
			author = "@" + handle
		}
	}
	if author != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: author})
	}
	if dateText != "" {
		page.blocks = append(page.blocks, clipBlock{kind: "p", text: dateText})
	}
	return page
}
