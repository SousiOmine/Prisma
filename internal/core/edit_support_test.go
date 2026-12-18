package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/memo"
	"github.com/SousiOmine/Prisma/internal/vault"
)

func TestTouchMemoUpdatesOnlyTimestamp(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	nb, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.CreateMemo(lib.ID, nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveMemo(lib.ID, m.ID, "題名", "<p>本文</p>"); err != nil {
		t.Fatal(err)
	}

	rel := "仕事/" + m.ID + ".html"
	old := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	vlib, err := vault.Open(lib.Path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := vlib.ReadMemo(rel)
	if err != nil {
		t.Fatal(err)
	}
	doc.UpdatedAt = old
	if _, err := vlib.WriteMemo(rel, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}

	touched, err := c.TouchMemo(lib.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if touched.Title != "題名" || touched.BodyHTML != "<p>本文</p>" || touched.CreatedAt != memo.FormatTime(doc.CreatedAt) {
		t.Fatalf("touch changed content: %+v", touched)
	}
	if touched.UpdatedAt == memo.FormatTime(old) {
		t.Fatalf("updatedAt was not bumped: %s", touched.UpdatedAt)
	}
	doc2, err := vlib.ReadMemo(rel)
	if err != nil {
		t.Fatal(err)
	}
	if memo.FormatTime(doc2.UpdatedAt) != touched.UpdatedAt {
		t.Fatalf("file updatedAt = %s, detail = %s", memo.FormatTime(doc2.UpdatedAt), touched.UpdatedAt)
	}
	list, err := c.ListMemos(lib.ID, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].UpdatedAt != touched.UpdatedAt || list[0].Title != "題名" {
		t.Fatalf("list after touch = %+v", list)
	}
}

func TestAddMemoAttachmentReturnsRelativeSrc(t *testing.T) {
	c := newTestCore(t)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	data := []byte("fake png bytes")
	sum := sha256.Sum256(data)
	wantName := hex.EncodeToString(sum[:]) + ".png"

	rootMemo, err := c.CreateMemo(lib.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	rootAtt, err := c.AddMemoAttachment(lib.ID, rootMemo.ID, data, "PNG")
	if err != nil {
		t.Fatal(err)
	}
	if rootAtt.Name != wantName || rootAtt.Src != ".prisma/attachments/"+wantName {
		t.Fatalf("root attachment = %+v", rootAtt)
	}
	if b, err := os.ReadFile(rootAtt.Path); err != nil || string(b) != string(data) {
		t.Fatalf("attachment file = %q, %v", b, err)
	}

	top, err := c.CreateNotebook(lib.ID, "", "仕事")
	if err != nil {
		t.Fatal(err)
	}
	child, err := c.CreateNotebook(lib.ID, top.ID, "議事録")
	if err != nil {
		t.Fatal(err)
	}
	deepMemo, err := c.CreateMemo(lib.ID, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	deepAtt, err := c.AddMemoAttachment(lib.ID, deepMemo.ID, data, "png")
	if err != nil {
		t.Fatal(err)
	}
	if deepAtt.Name != wantName || deepAtt.Src != "../../.prisma/attachments/"+wantName {
		t.Fatalf("deep attachment = %+v", deepAtt)
	}
	abs := filepath.Join(lib.Path, ".prisma", "attachments", wantName)
	if b, err := os.ReadFile(abs); err != nil || string(b) != string(data) {
		t.Fatalf("deduplicated attachment = %q, %v", b, err)
	}
}
