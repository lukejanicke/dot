package dot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// rejectSymlinks rejects an existing symlink at root or in any existing path
// component between root and target. Both paths are interpreted lexically;
// root is the trusted boundary and must contain target.
func rejectSymlinks(root, target string) error {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %s is outside trusted root %s", target, root)
	}

	paths := []string{root}
	if rel != "." {
		current := root
		for _, component := range strings.Split(rel, string(filepath.Separator)) {
			current = filepath.Join(current, component)
			paths = append(paths, current)
		}
	}
	for _, path := range paths {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not allowed in managed paths: %s", path)
		}
	}
	return nil
}

// atomicWriteFile writes a regular temporary file beside path and renames it
// onto path. Rename replaces a destination symlink entry rather than following
// it, while the explicit Lstat check makes such a destination an error.
func atomicWriteFile(path string, data []byte, perm os.FileMode) (err error) {
	if err := rejectDirectSymlink(path); err != nil {
		return err
	}

	temporary, err := os.CreateTemp(filepath.Dir(path), ".dot-tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		temporary.Close()
		if err != nil {
			os.Remove(temporaryPath)
		}
	}()

	if err = temporary.Chmod(perm); err != nil {
		return err
	}
	if _, err = temporary.Write(data); err != nil {
		return err
	}
	if err = temporary.Sync(); err != nil {
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	if err = rejectDirectSymlink(path); err != nil {
		return err
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func rejectDirectSymlink(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to replace symbolic link: %s", path)
	}
	return nil
}
