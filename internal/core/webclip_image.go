package core

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

type clipImageResult struct {
	name string
	alt  string
}

// clipImageData is a downloaded image waiting to be stored in the library.
type clipImageData struct {
	data []byte
	ext  string
	alt  string
}

// downloadClipImages performs only network I/O so callers can run it without
// holding c.mu.
func downloadClipImages(images []clipImage) []clipImageData {
	var out []clipImageData
	var total int64
	for _, im := range images {
		if len(out) >= clipMaxImages {
			break
		}
		data, ext, err := downloadClipImage(im.src)
		if err != nil {
			continue
		}
		if total+int64(len(data)) > clipMaxImageTotal {
			break
		}
		total += int64(len(data))
		out = append(out, clipImageData{data: data, ext: ext, alt: im.alt})
	}
	return out
}

// saveClipImages stores downloaded images as content-addressed attachments.
// It must be called with c.mu held.
func saveClipImages(op *openedLibrary, images []clipImageData) []clipImageResult {
	var out []clipImageResult
	for _, im := range images {
		name, err := op.lib.SaveAttachment(im.data, im.ext)
		if err != nil {
			continue
		}
		out = append(out, clipImageResult{name: name, alt: im.alt})
	}
	return out
}

func downloadClipImage(src string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, src, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", clipUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/*;q=0.8,*/*;q=0.5")
	resp, err := clipClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, clipMaxImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) < 512 || len(data) > clipMaxImageBytes {
		return nil, "", errors.New("画像が空か大きすぎます")
	}
	mt := http.DetectContentType(data)
	if !strings.HasPrefix(mt, "image/") {
		return nil, "", errors.New("画像ではありません")
	}
	return data, clipImageExt(mt, src), nil
}

func clipImageExt(mt, src string) string {
	switch strings.Split(mt, ";")[0] {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/bmp":
		return "bmp"
	case "image/avif":
		return "avif"
	}
	if u, err := url.Parse(src); err == nil {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg":
			return "jpg"
		case ".png":
			return "png"
		case ".gif":
			return "gif"
		case ".webp":
			return "webp"
		}
	}
	return "img"
}
