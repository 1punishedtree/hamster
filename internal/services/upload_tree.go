package services

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/15b883/hamster/internal/dsm"
)

// errNotFileOrFolder is a picked or dropped path that is neither a regular
// file nor a directory (a socket, device, or fifo).
var errNotFileOrFolder = errors.New("not a file or folder")

// plannedFile is one local file to send into a DSM folder.
type plannedFile struct {
	local   string
	dest    string // DSM folder that receives the file
	display string // shown on the progress ring
}

// plannedDir is an empty directory the upload API cannot create on its own.
type plannedDir struct {
	parent  string
	name    string
	display string
}

type plannedUpload struct {
	files []plannedFile
	dirs  []plannedDir
}

// planUploads expands picked or dropped paths into files to upload and empty
// directories to create. A directory keeps its name under dest. Relative paths
// inside it are preserved. Symlinks inside a directory are skipped: following
// them can loop or leave the folder the user chose. A symlink that is itself
// the selection is resolved once, and its contents are uploaded under the
// link's name.
func planUploads(paths []string, dest string) (plannedUpload, error) {
	dest = path.Clean(dest)
	var out plannedUpload
	for _, localPath := range paths {
		if strings.TrimSpace(localPath) == "" {
			continue
		}
		part, err := planOne(localPath, dest)
		if err != nil {
			return plannedUpload{}, err
		}
		out.files = append(out.files, part.files...)
		out.dirs = append(out.dirs, part.dirs...)
	}
	return out, nil
}

func planOne(localPath, dest string) (plannedUpload, error) {
	info, err := os.Stat(localPath)
	if err != nil {
		return plannedUpload{}, err
	}
	if info.Mode().IsRegular() {
		name := filepath.Base(localPath)
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
			return plannedUpload{}, errNotFileOrFolder
		}
		return plannedUpload{files: []plannedFile{{
			local:   localPath,
			dest:    dest,
			display: name,
		}}}, nil
	}
	if !info.IsDir() {
		return plannedUpload{}, errNotFileOrFolder
	}

	folderName := filepath.Base(localPath)
	if !validFolderName(folderName) {
		return plannedUpload{}, errNotFileOrFolder
	}
	walkRoot := localPath
	listed, err := os.Lstat(localPath)
	if err != nil {
		return plannedUpload{}, err
	}
	if listed.Mode()&os.ModeSymlink != 0 {
		// WalkDir will not descend into a symlink. Resolve the selection once.
		resolved, err := filepath.EvalSymlinks(localPath)
		if err != nil {
			return plannedUpload{}, err
		}
		walkRoot = resolved
	}

	dirs := map[string]struct{}{"": {}}
	var files []relFile
	err = filepath.WalkDir(walkRoot, func(entryPath string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(walkRoot, entryPath)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !validRel(rel) {
			return errors.New("refusing escaped path")
		}
		// A symlink's DirEntry is not a directory, so SkipDir here would skip
		// the rest of the containing folder. Skip only the link itself.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			dirs[rel] = struct{}{}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, relFile{rel: rel, local: entryPath})
		return nil
	})
	if err != nil {
		return plannedUpload{}, err
	}

	var out plannedUpload
	for _, file := range files {
		dir := path.Dir(file.rel)
		if dir == "." {
			dir = ""
		}
		out.files = append(out.files, plannedFile{
			local:   file.local,
			dest:    dsmJoin(dest, folderName, dir),
			display: dsmJoin(folderName, file.rel),
		})
	}
	rels := make([]string, len(files))
	for i, file := range files {
		rels[i] = file.rel
	}
	for _, rel := range emptyLeaves(dirs, rels) {
		full := dsmJoin(dest, folderName, rel)
		out.dirs = append(out.dirs, plannedDir{
			parent:  parentDSM(full),
			name:    path.Base(full),
			display: dsmJoin(folderName, rel),
		})
	}
	return out, nil
}

type relFile struct {
	rel   string
	local string
}

// emptyLeaves returns directories that contain no files anywhere under them,
// keeping only the deepest of those. Creating the deepest one with
// force_parent also creates its empty ancestors.
func emptyLeaves(dirs map[string]struct{}, fileRels []string) []string {
	covered := map[string]bool{}
	for _, rel := range fileRels {
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		for {
			covered[dir] = true
			if dir == "" {
				break
			}
			next := path.Dir(dir)
			if next == "." || next == dir {
				covered[""] = true
				break
			}
			dir = next
		}
	}
	empty := make([]string, 0, len(dirs))
	for dir := range dirs {
		if !covered[dir] {
			empty = append(empty, dir)
		}
	}
	sort.Strings(empty)
	leaves := make([]string, 0, len(empty))
	for _, dir := range empty {
		leaf := true
		for _, other := range empty {
			if other != dir && (dir == "" || strings.HasPrefix(other, dir+"/")) {
				leaf = false
				break
			}
		}
		if leaf {
			leaves = append(leaves, dir)
		}
	}
	return leaves
}

func validRel(rel string) bool {
	if rel == "." {
		return true
	}
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// validFolderName rejects empty names, path pieces, and the two relative names.
func validFolderName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, "/\\\x00")
}

func dsmJoin(elem ...string) string {
	parts := make([]string, 0, len(elem))
	rooted := false
	for i, piece := range elem {
		if i == 0 && strings.HasPrefix(piece, "/") {
			rooted = true
		}
		piece = strings.Trim(piece, "/")
		if piece == "" {
			continue
		}
		for _, part := range strings.Split(piece, "/") {
			if part == "" || part == "." {
				continue
			}
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		if rooted {
			return "/"
		}
		return ""
	}
	joined := strings.Join(parts, "/")
	if rooted {
		return "/" + joined
	}
	return joined
}

func parentDSM(full string) string {
	i := strings.LastIndex(full, "/")
	if i <= 0 {
		return "/"
	}
	return full[:i]
}

// alreadyExists reports DSM's "file already exists" (414). Re-uploading a
// folder should not fail because an empty directory is already there.
func alreadyExists(err error) bool {
	var op *dsm.OpError
	return errors.As(err, &op) && op.Code == 414
}
