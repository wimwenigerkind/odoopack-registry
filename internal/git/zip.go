package git

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/gitattributes"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// writeArchive zips tree below rootDir into a new temp file and returns its
// path, the way git archive --format=zip --prefix=rootDir/ would: directories
// as their own entries, symlinks as links, submodules as empty directories,
// every entry dated at the commit, and paths with the export-ignore attribute
// left out. The zip streams through a cappedWriter, so an archive above limit
// fails without ever being written in full.
func writeArchive(ctx context.Context, tree *object.Tree, modified time.Time, rootDir string, limit int64) (string, int64, error) {
	outFile, err := os.CreateTemp("", "odoopack-zip-*.zip")
	if err != nil {
		return "", 0, err
	}
	outName := outFile.Name()
	w := &cappedWriter{f: outFile, limit: limit}

	a := &archiver{ctx: ctx, zw: zip.NewWriter(w), modified: modified}
	prefix := strings.TrimSuffix(rootDir, "/")
	err = a.dir(prefix)
	if err == nil {
		err = a.tree(tree, prefix, nil, nil)
	}
	if closeErr := a.zw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := outFile.Close(); err == nil {
		err = closeErr
	}
	if w.over {
		err = fmt.Errorf("%w of %s", ErrZipTooLarge, formatBytes(limit))
	}
	if err != nil {
		_ = os.Remove(outName)
		return "", 0, fmt.Errorf("git archive %s: %w", tree.Hash, err)
	}
	return outName, w.written, nil
}

// msdosDir is the MS-DOS directory attribute, which git archive sets on
// directory entries.
const msdosDir = 0x10

type archiver struct {
	ctx      context.Context
	zw       *zip.Writer
	modified time.Time
}

// tree writes the entries of t, whose path inside the archive is rel and in
// the zip is name. attrs holds the .gitattributes of the directories above,
// the outermost first, as git reads them.
func (a *archiver) tree(t *object.Tree, name string, rel []string, attrs []gitattributes.MatchAttribute) error {
	attrs = append(attrs, readAttributes(t, rel)...)
	matcher := gitattributes.NewMatcher(attrs)
	for _, entry := range t.Entries {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		entryRel := append(rel[:len(rel):len(rel)], entry.Name)
		if exportIgnored(matcher, entryRel) {
			continue
		}
		entryName := name + "/" + entry.Name
		switch entry.Mode {
		case filemode.Dir:
			sub, err := t.Tree(entry.Name)
			if err != nil {
				return err
			}
			if err := a.dir(entryName); err != nil {
				return err
			}
			if err := a.tree(sub, entryName, entryRel, attrs); err != nil {
				return err
			}
		case filemode.Submodule:
			if err := a.dir(entryName); err != nil {
				return err
			}
		case filemode.Regular, filemode.Deprecated, filemode.Executable, filemode.Symlink:
			if err := a.file(t, entry, entryName); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *archiver) dir(name string) error {
	_, err := a.zw.CreateHeader(&zip.FileHeader{Name: name + "/", Method: zip.Store, Modified: a.modified, ExternalAttrs: msdosDir})
	return err
}

func (a *archiver) file(t *object.Tree, entry object.TreeEntry, name string) error {
	f, err := t.TreeEntryFile(&entry)
	if err != nil {
		return err
	}
	// Like git archive, only executables and links carry a unix mode; other
	// files and directories get the extracting user's umask.
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: a.modified}
	switch entry.Mode {
	case filemode.Executable:
		h.SetMode(0o755)
	case filemode.Symlink:
		h.Method = zip.Store
		h.SetMode(fs.ModeSymlink | 0o777)
	}
	w, err := a.zw.CreateHeader(h)
	if err != nil {
		return err
	}
	r, err := f.Reader()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	_, err = io.Copy(w, r)
	return err
}

// readAttributes parses the .gitattributes of t, whose path is rel. A file
// that cannot be read or parsed counts as absent. git allows macro
// definitions only in the top-level file.
func readAttributes(t *object.Tree, rel []string) []gitattributes.MatchAttribute {
	data := readBlob(t, func(name string) bool { return name == ".gitattributes" })
	if data == nil {
		return nil
	}
	attrs, err := gitattributes.ReadAttributes(bytes.NewReader(data), rel, len(rel) == 0)
	if err != nil {
		return nil
	}
	return attrs
}

func exportIgnored(m gitattributes.Matcher, rel []string) bool {
	results, _ := m.Match(rel, []string{"export-ignore"})
	attr, ok := results["export-ignore"]
	return ok && attr.IsSet()
}
