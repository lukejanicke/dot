package dot

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInstallAutomaticallyManagesLibraryFile(t *testing.T) {
	f := newFixture(t)
	libraryPath := filepath.Join(f.library, ".config", "ghostty", "config")
	systemPath := filepath.Join(f.home, ".config", "ghostty", "config")
	write(t, libraryPath, "library\n")
	f.run("library", f.library)

	out := f.run("install", ".config/ghostty/config")
	if got := read(t, systemPath); got != "library\n" {
		f.t.Fatalf("install got %q", got)
	}
	if !strings.Contains(out, "In sync") {
		f.t.Fatalf("install output: %s", out)
	}
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(manifest.Files) != 1 || manifest.Files[0].Library != ".config/ghostty/config" || manifest.Files[0].System != "~/.config/ghostty/config" {
		f.t.Fatalf("install did not create the mapping: %+v", manifest.Files)
	}
}

func TestInstallAmbiguityLabelsUnmanagedLibraryFiles(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, "one", "config"), "one\n")
	write(t, filepath.Join(f.library, "two", "config"), "two\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: "two/config", System: "~/two/config"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)
	f.out.Reset()
	f.errOut.Reset()

	err := f.app.Run([]string{"install", "config"})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		f.t.Fatalf("expected ambiguity, got %v", err)
	}
	output := f.errOut.String()
	if !strings.Contains(output, "one/config (not managed)") || strings.Contains(output, "two/config (not managed)") {
		f.t.Fatalf("candidate labels: %s", output)
	}

	completion := f.run("_files", "install")
	if !strings.Contains(completion, "one/config:~/one/config (not managed)") || !strings.Contains(completion, "two/config:~/two/config") {
		f.t.Fatalf("install completion: %s", completion)
	}
}

func TestLibraryFilesExcludeManifestGitAndNonRegularFiles(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, manifestName), "version = 1\n")
	write(t, filepath.Join(f.library, ".config", "tool", "config"), "config\n")
	write(t, filepath.Join(f.library, ".git", "config"), "git\n")
	write(t, filepath.Join(f.library, "nested", ".git", "config"), "nested git\n")
	if err := os.Symlink(filepath.Join(f.library, ".config", "tool", "config"), filepath.Join(f.library, "linked-config")); err != nil {
		f.t.Fatal(err)
	}

	files, err := libraryFiles(f.library)
	if err != nil {
		f.t.Fatal(err)
	}
	want := []string{".config/tool/config"}
	if !reflect.DeepEqual(files, want) {
		f.t.Fatalf("library files = %v, want %v", files, want)
	}
}

func TestTransferPickerUsesBulletAndArrowKeys(t *testing.T) {
	var output bytes.Buffer
	selected, err := runTransferPicker(strings.NewReader("\x1b[B\r"), &output, []string{"one/config", "two/config"})
	if err != nil {
		t.Fatal(err)
	}
	if selected != 1 {
		t.Fatalf("selected %d, want 1", selected)
	}
	rendered := output.String()
	for _, want := range []string{"• one/config", "• two/config", "↑/↓ move, enter select, q cancel"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("picker output missing %q: %q", want, rendered)
		}
	}
	if !strings.HasSuffix(rendered, "q cancel\r\n") {
		t.Fatalf("picker did not return to column zero: %q", rendered)
	}
}

func TestTransferPickerCanBeCancelled(t *testing.T) {
	var output bytes.Buffer
	_, err := runTransferPicker(strings.NewReader("q"), &output, []string{"one/config", "two/config"})
	if err != errSelectionCancelled {
		t.Fatalf("expected selection cancellation, got %v", err)
	}
}
