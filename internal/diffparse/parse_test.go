package diffparse

import (
	"testing"

	"github.com/digni/ghunk/internal/model"
)

func TestParseGitDiff(t *testing.T) {
	patch := `diff --git a/foo.go b/foo.go
index 111..222 100644
--- a/foo.go
+++ b/foo.go
@@ -1,4 +1,5 @@ package main
 line one
-old line
+new line
+added line
 line four
`
	files := Parse(patch)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	meta := files[0].Metadata
	if meta.Name != "foo.go" {
		t.Errorf("name = %q, want foo.go", meta.Name)
	}
	if meta.Type != model.ChangeChange {
		t.Errorf("type = %q, want change", meta.Type)
	}
	if len(meta.Hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %d", len(meta.Hunks))
	}
	h := meta.Hunks[0]
	if h.HunkContext != "package main" {
		t.Errorf("context = %q", h.HunkContext)
	}
	stats := Stats(meta)
	if stats.Additions != 2 || stats.Deletions != 1 {
		t.Errorf("stats = +%d -%d, want +2 -1", stats.Additions, stats.Deletions)
	}
	// Verify line numbers track correctly.
	var firstAdd model.DiffLine
	for _, l := range h.Lines {
		if l.Kind == model.LineAddition {
			firstAdd = l
			break
		}
	}
	if firstAdd.NewLineNumber != 2 {
		t.Errorf("first addition new line = %d, want 2", firstAdd.NewLineNumber)
	}
}

func TestParseNewAndDeletedFiles(t *testing.T) {
	patch := `diff --git a/new.txt b/new.txt
new file mode 100644
--- /dev/null
+++ b/new.txt
@@ -0,0 +1 @@
+hello
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
--- a/gone.txt
+++ /dev/null
@@ -1 +0,0 @@
-bye
`
	files := Parse(patch)
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	if files[0].Metadata.Type != model.ChangeNew {
		t.Errorf("file0 type = %q, want new", files[0].Metadata.Type)
	}
	if files[1].Metadata.Type != model.ChangeDeleted {
		t.Errorf("file1 type = %q, want deleted", files[1].Metadata.Type)
	}
}

func TestParseRename(t *testing.T) {
	patch := `diff --git a/old.go b/new.go
similarity index 100%
rename from old.go
rename to new.go
`
	files := Parse(patch)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Metadata.Name != "new.go" || files[0].Metadata.PrevName != "old.go" {
		t.Errorf("rename = %q <- %q", files[0].Metadata.Name, files[0].Metadata.PrevName)
	}
	if files[0].Metadata.Type != model.ChangeRename {
		t.Errorf("type = %q, want rename-pure", files[0].Metadata.Type)
	}
}

func TestTwoFileUnifiedRoundTrips(t *testing.T) {
	patch := TwoFileUnified("x.txt", "a\nb\nc\n", "a\nB\nc\n")
	files := Parse(patch)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	s := Stats(files[0].Metadata)
	if s.Additions != 1 || s.Deletions != 1 {
		t.Errorf("stats = +%d -%d, want +1 -1", s.Additions, s.Deletions)
	}
}

func TestParseHunkHeader(t *testing.T) {
	os, oc, ns, nc, ctx, ok := parseHunkHeader("@@ -10,5 +12,8 @@ func main()")
	if !ok || os != 10 || oc != 5 || ns != 12 || nc != 8 || ctx != "func main()" {
		t.Errorf("got %d,%d,%d,%d,%q ok=%v", os, oc, ns, nc, ctx, ok)
	}
	os, oc, ns, nc, _, ok = parseHunkHeader("@@ -1 +1 @@")
	if !ok || os != 1 || oc != 1 || ns != 1 || nc != 1 {
		t.Errorf("single-line ranges: got %d,%d,%d,%d ok=%v", os, oc, ns, nc, ok)
	}
}
