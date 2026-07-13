package dot

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	t       *testing.T
	home    string
	library string
	config  string
	out     bytes.Buffer
	errOut  bytes.Buffer
	app     App
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{t: t, home: filepath.Join(root, "home"), library: filepath.Join(root, "library"), config: filepath.Join(root, "config")}
	for _, dir := range []string{f.home, f.library, f.config} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DOT_CONFIG_HOME", f.config)
	f.app = App{Home: f.home, Stdout: &f.out, Stderr: &f.errOut, Version: "test"}
	return f
}

func (f *fixture) run(args ...string) string {
	f.t.Helper()
	f.out.Reset()
	f.errOut.Reset()
	if err := f.app.Run(args); err != nil {
		f.t.Fatalf("dot %v: %v\nstderr: %s", args, err, f.errOut.String())
	}
	return f.out.String()
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLibraryDiscoversAndReportsStates(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".zshrc"), "same\n")
	write(t, filepath.Join(f.home, ".zshrc"), "same\n")
	write(t, filepath.Join(f.library, ".config", "tool", "config"), "library\n")
	write(t, filepath.Join(f.home, ".config", "tool", "config"), "system\n")
	write(t, filepath.Join(f.library, ".zprofile"), "library only\n")

	out := f.run("library", f.library)
	for _, want := range []string{"System:  ~/.zshrc", "In sync", "Out of sync", "Not installed."} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	manifest := read(t, filepath.Join(f.library, manifestName))
	for _, want := range []string{`library = ".zshrc"`, `state = "in-sync"`, `state = "out-of-sync"`, `state = "not-installed"`} {
		if !strings.Contains(manifest, want) {
			t.Errorf("manifest missing %q:\n%s", want, manifest)
		}
	}
	if got := read(t, filepath.Join(f.config, "config.toml")); !strings.Contains(got, f.library) {
		t.Fatalf("configured library missing: %s", got)
	}
}

func TestSaveAndInstallOverwriteAndPersistState(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.home, ".gitconfig"), "system version\n")
	f.run("library", f.library)

	out := f.run("save", filepath.Join(f.home, ".gitconfig"))
	if got := read(t, filepath.Join(f.library, ".gitconfig")); got != "system version\n" {
		t.Fatalf("save got %q", got)
	}
	if !strings.Contains(out, "In sync") {
		t.Fatalf("save output: %s", out)
	}

	write(t, filepath.Join(f.library, ".gitconfig"), "library version\n")
	out = f.run("install", ".gitconfig")
	if got := read(t, filepath.Join(f.home, ".gitconfig")); got != "library version\n" {
		t.Fatalf("install got %q", got)
	}
	if !strings.Contains(out, "In sync") {
		t.Fatalf("install output: %s", out)
	}
	if !strings.Contains(read(t, filepath.Join(f.library, manifestName)), `state = "in-sync"`) {
		t.Fatal("state not persisted")
	}
}

func TestSystemOnlyManifestEntryReportsNotSaved(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.home, "Library", "Preferences", "example.conf"), "live\n")
	if err := createManifest(filepath.Join(f.library, manifestName)); err != nil {
		t.Fatal(err)
	}
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: "Library/Preferences/example.conf", System: "~/Library/Preferences/example.conf"}}}); err != nil {
		t.Fatal(err)
	}
	out := f.run("library", f.library)
	if !strings.Contains(out, "Not saved.") {
		t.Fatalf("output: %s", out)
	}
}

func TestStaleEntryIsRemoved(t *testing.T) {
	f := newFixture(t)
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: "gone", System: "~/gone", State: OutOfSync}}}); err != nil {
		t.Fatal(err)
	}
	f.run("library", f.library)
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 0 {
		t.Fatalf("stale files retained: %+v", manifest.Files)
	}
}

func TestAmbiguousBasenameReturnsCandidates(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, "one", "config"), "one")
	write(t, filepath.Join(f.library, "two", "config"), "two")
	f.run("library", f.library)
	f.out.Reset()
	f.errOut.Reset()
	err := f.app.Run([]string{"install", "config"})
	if err == nil || !strings.Contains(f.errOut.String(), "one/config") || !strings.Contains(f.errOut.String(), "two/config") {
		t.Fatalf("expected ambiguity and candidates, err=%v stderr=%s", err, f.errOut.String())
	}
	out := f.run("_files")
	if !strings.Contains(out, "one/config:~/one/config") || !strings.Contains(out, "two/config:~/two/config") {
		t.Fatalf("completion candidates: %s", out)
	}
}

func TestRejectsSystemPathOutsideHome(t *testing.T) {
	f := newFixture(t)
	f.run("library", f.library)
	err := f.app.Run([]string{"save", filepath.Join(filepath.Dir(f.home), "outside")})
	if err == nil || !strings.Contains(err.Error(), "below") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestManifestRejectsEscapingLibraryPath(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.library, manifestName)
	write(t, path, "version = 1\n\n[[file]]\nlibrary = \"../escape\"\nsystem = \"~/.escape\"\nstate = \"not-saved\"\n")
	if err := saveLibrary(f.home, f.library); err != nil {
		t.Fatal(err)
	}
	err := f.app.Run([]string{"status"})
	if err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEmbeddedCompletionMatchesCheckedInFile(t *testing.T) {
	completion, err := os.ReadFile(filepath.Join("..", "..", "completions", "_dot"))
	if err != nil {
		t.Fatal(err)
	}
	if string(completion) != zshCompletion {
		t.Fatal("embedded Zsh completion differs from completions/_dot")
	}
}

func TestManifestSymlinkIsRejectedWithoutChangingTarget(t *testing.T) {
	f := newFixture(t)
	victim := filepath.Join(f.t.TempDir(), "victim.toml")
	write(t, victim, "version = 1\n")
	if err := os.Symlink(victim, filepath.Join(f.library, manifestName)); err != nil {
		t.Fatal(err)
	}

	err := f.app.Run([]string{"library", f.library})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("expected symbolic-link error, got %v", err)
	}
	if got := read(t, victim); got != "version = 1\n" {
		t.Fatalf("symlink target changed: %q", got)
	}
}

func TestConfigSymlinkIsRejectedWithoutChangingTarget(t *testing.T) {
	f := newFixture(t)
	victim := filepath.Join(f.t.TempDir(), "victim.toml")
	write(t, victim, "do not change\n")
	if err := os.Symlink(victim, filepath.Join(f.config, "config.toml")); err != nil {
		t.Fatal(err)
	}

	err := f.app.Run([]string{"library", f.library})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("expected symbolic-link error, got %v", err)
	}
	if got := read(t, victim); got != "do not change\n" {
		t.Fatalf("symlink target changed: %q", got)
	}
}

func TestSymlinkedManagedPathComponentIsRejected(t *testing.T) {
	f := newFixture(t)
	outside := f.t.TempDir()
	write(t, filepath.Join(outside, "settings.json"), "outside\n")
	if err := os.Symlink(outside, filepath.Join(f.home, ".config")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(f.library, ".config", "settings.json"), "library\n")
	if err := createManifest(filepath.Join(f.library, manifestName)); err != nil {
		t.Fatal(err)
	}
	if err := saveLibrary(f.home, f.library); err != nil {
		t.Fatal(err)
	}

	err := f.app.Run([]string{"status"})
	if err == nil || !strings.Contains(err.Error(), "symbolic links are not allowed") {
		t.Fatalf("expected symbolic-link error, got %v", err)
	}
}

func TestComparisonReadErrorIsReturned(t *testing.T) {
	regular := filepath.Join(t.TempDir(), "regular")
	write(t, regular, "content\n")
	_, err := filesEqual(t.TempDir(), regular)
	if err == nil || !strings.Contains(err.Error(), "read") {
		t.Fatalf("expected comparison read error, got %v", err)
	}
}
