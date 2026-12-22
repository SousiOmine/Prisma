package main

import (
	"net/http"
	"strings"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/vault"
)

// withAttachments serves saved attachments to the WebView. Memo HTML points at
// attachments with relative paths such as ../.prisma/attachments/<sha>.png.
// Resolved against the WebView's base URL they all become
// /.prisma/attachments/<name>, which this handler looks up in the registered
// libraries.
func withAttachments(c *core.Core, next http.Handler) http.Handler {
	prefix := "/" + vault.PrismaDirName + "/" + vault.AttachmentsDirName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix) {
			name := strings.TrimPrefix(r.URL.Path, prefix)
			p, err := c.AttachmentPath(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			// 添付は利用者が持ち込むバイト列なので、種類をブラウザに推測させない。
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeFile(w, r, p)
			return
		}
		next.ServeHTTP(w, r)
	})
}
