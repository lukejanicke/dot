package dot

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

func checkLibrary(library, home string) (Manifest, []checkedEntry, error) {
	manifestPath := filepath.Join(library, manifestName)
	if err := rejectSymlinks(library, manifestPath); err != nil {
		return Manifest{}, nil, err
	}
	manifest, err := loadManifest(manifestPath)
	if err != nil {
		return Manifest{}, nil, err
	}
	known := make(map[string]bool)
	for _, entry := range manifest.Files {
		known[filepath.Clean(entry.Library)] = true
	}
	err = filepath.WalkDir(library, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(library, path)
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 || d.Name() == manifestName || d.Name() == ".DS_Store" {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		if !known[rel] {
			manifest.Files = append(manifest.Files, Entry{Library: filepath.ToSlash(rel), System: "~/" + filepath.ToSlash(rel)})
			known[rel] = true
		}
		return nil
	})
	if err != nil {
		return Manifest{}, nil, err
	}

	kept := make([]Entry, 0, len(manifest.Files))
	checked := make([]checkedEntry, 0, len(manifest.Files))
	for _, entry := range manifest.Files {
		result, err := inspect(entry, library, home)
		if err != nil {
			return Manifest{}, nil, err
		}
		if !result.LibraryOK && !result.SystemOK {
			continue
		}
		kept = append(kept, result.Entry)
		checked = append(checked, result)
	}
	manifest.Files = kept
	sort.Slice(checked, func(i, j int) bool { return checked[i].Library < checked[j].Library })
	if err := saveManifest(manifestPath, manifest); err != nil {
		return Manifest{}, nil, err
	}
	return manifest, checked, nil
}

func copyFile(source, destination, sourceRoot, destinationRoot string) error {
	if err := rejectSymlinks(sourceRoot, source); err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source is not a regular file: %s", source)
	}
	if err := rejectSymlinks(destinationRoot, destination); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	if err := rejectSymlinks(destinationRoot, destination); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Chmod(destination, info.Mode().Perm())
}
