package assets

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/foxymitya/inkbin/embedfs"
)

// OverlayFS layers a local directory over an embedded fallback filesystem.
// Files present in the local layer take precedence over the base layer.
type OverlayFS struct {
	localDir string
	base     fs.FS
}

// NewOverlayFS creates a new OverlayFS. If localDir does not exist, reads fall back to base.
func NewOverlayFS(localDir string, base fs.FS) *OverlayFS {
	return &OverlayFS{
		localDir: localDir,
		base:     base,
	}
}

func (o *OverlayFS) localFS() fs.FS {
	if o.localDir == "" {
		return nil
	}
	info, err := os.Stat(o.localDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	return os.DirFS(o.localDir)
}

// Open implements fs.FS.
func (o *OverlayFS) Open(name string) (fs.File, error) {
	if lfs := o.localFS(); lfs != nil {
		f, err := lfs.Open(name)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if o.base == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return o.base.Open(name)
}

// ReadFile implements fs.ReadFileFS.
func (o *OverlayFS) ReadFile(name string) ([]byte, error) {
	if lfs := o.localFS(); lfs != nil {
		data, err := fs.ReadFile(lfs, name)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if o.base == nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return fs.ReadFile(o.base, name)
}

// ReadDir implements fs.ReadDirFS by merging entries from local and base layers.
func (o *OverlayFS) ReadDir(name string) ([]fs.DirEntry, error) {
	merged := make(map[string]fs.DirEntry)
	var baseErr, localErr error

	if o.base != nil {
		entries, err := fs.ReadDir(o.base, name)
		if err == nil {
			for _, e := range entries {
				merged[e.Name()] = e
			}
		} else {
			baseErr = err
		}
	}

	if lfs := o.localFS(); lfs != nil {
		entries, err := fs.ReadDir(lfs, name)
		if err == nil {
			for _, e := range entries {
				merged[e.Name()] = e
			}
		} else {
			localErr = err
		}
	}

	if len(merged) == 0 {
		if localErr != nil && !errors.Is(localErr, fs.ErrNotExist) {
			return nil, localErr
		}
		if baseErr != nil {
			return nil, baseErr
		}
		return nil, nil
	}

	out := make([]fs.DirEntry, 0, len(merged))
	for _, e := range merged {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name() < out[j].Name()
	})
	return out, nil
}

// Stat implements fs.StatFS.
func (o *OverlayFS) Stat(name string) (fs.FileInfo, error) {
	if lfs := o.localFS(); lfs != nil {
		info, err := fs.Stat(lfs, name)
		if err == nil {
			return info, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if o.base == nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return fs.Stat(o.base, name)
}

// Manager provides unified access to layered Inkbin assets.
type Manager struct {
	Admin   fs.FS
	Fonts   fs.FS
	Lang    *OverlayFS
	Themes  *OverlayFS
	Plugins *OverlayFS
}

// NewManager constructs an asset Manager with local overrides rooted at workDir.
func NewManager(workDir string) *Manager {
	return &Manager{
		Admin:   embedfs.Admin(),
		Fonts:   embedfs.Fonts(),
		Lang:    NewOverlayFS(filepath.Join(workDir, "lang"), embedfs.Lang()),
		Themes:  NewOverlayFS(filepath.Join(workDir, "themes"), embedfs.Themes()),
		Plugins: NewOverlayFS(filepath.Join(workDir, "plugins"), nil),
	}
}
