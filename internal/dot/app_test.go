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
	f.app = App{Home: f.home, WorkingDir: f.home, Stdout: &f.out, Stderr: &f.errOut, Version: "test"}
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

func TestLibraryReportsManagedStates(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".zshrc"), "same\n")
	write(t, filepath.Join(f.home, ".zshrc"), "same\n")
	write(t, filepath.Join(f.library, ".config", "tool", "config"), "library\n")
	write(t, filepath.Join(f.home, ".config", "tool", "config"), "system\n")
	write(t, filepath.Join(f.library, ".zprofile"), "library only\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".zshrc", System: "~/.zshrc"},
		{Library: ".config/tool/config", System: "~/.config/tool/config"},
		{Library: ".zprofile", System: "~/.zprofile"},
	}}); err != nil {
		t.Fatal(err)
	}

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

	out := f.run("manage", ".gitconfig")
	if !strings.Contains(out, "Not saved.") {
		t.Fatalf("manage output: %s", out)
	}
	if _, err := os.Lstat(filepath.Join(f.library, ".gitconfig")); !os.IsNotExist(err) {
		t.Fatalf("manage created a library copy: %v", err)
	}

	out = f.run("save", ".gitconfig")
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

func TestSaveAutomaticallyManagesSystemFile(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.home, ".config", "ghostty", "config")
	write(t, path, "system\n")
	f.run("library", f.library)
	f.app.WorkingDir = filepath.Dir(path)

	f.run("save", "config")
	if got := read(t, filepath.Join(f.library, ".config", "ghostty", "config")); got != "system\n" {
		f.t.Fatalf("save got %q", got)
	}
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(manifest.Files) != 1 || manifest.Files[0].System != "~/.config/ghostty/config" {
		f.t.Fatalf("save did not create the mapping: %+v", manifest.Files)
	}
}

func TestManageRequiresExistingSystemFile(t *testing.T) {
	f := newFixture(t)
	f.run("library", f.library)

	err := f.app.Run([]string{"manage", ".missing"})
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing-system-file error, got %v", err)
	}
	manifest, loadErr := loadManifest(filepath.Join(f.library, manifestName))
	if loadErr != nil {
		f.t.Fatal(loadErr)
	}
	if len(manifest.Files) != 0 {
		f.t.Fatalf("missing file was managed: %+v", manifest.Files)
	}
}

func TestInstallRestoresManagedLibraryOnlyFile(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".zshrc"), "library\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: ".zshrc", System: "~/.zshrc"}}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)

	out := f.run("install", ".zshrc")
	if got := read(t, filepath.Join(f.home, ".zshrc")); got != "library\n" {
		f.t.Fatalf("install got %q", got)
	}
	if !strings.Contains(out, "In sync") {
		f.t.Fatalf("install output: %s", out)
	}
}

func TestLibraryDoesNotAutomaticallyManageUnknownFiles(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".zshrc"), "library\n")

	out := f.run("library", f.library)
	if !strings.Contains(out, "No managed files.") {
		t.Fatalf("library output: %s", out)
	}
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(manifest.Files) != 0 {
		f.t.Fatalf("unknown library file was managed: %+v", manifest.Files)
	}
}

func TestVersionAliases(t *testing.T) {
	f := newFixture(t)
	for _, command := range []string{"version", "--version", "-v"} {
		if got := f.run(command); got != "test\n" {
			t.Errorf("dot %s output %q", command, got)
		}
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
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: "one/config", System: "~/one/config"},
		{Library: "two/config", System: "~/two/config"},
	}}); err != nil {
		t.Fatal(err)
	}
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

func TestSaveListsWorkingDirectoryMatchFirst(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".config", "bat", "config"), "old bat\n")
	write(t, filepath.Join(f.library, ".config", "ghostty", "config"), "old ghostty\n")
	write(t, filepath.Join(f.library, ".ssh", "config"), "old ssh\n")
	write(t, filepath.Join(f.home, ".config", "bat", "config"), "system bat\n")
	write(t, filepath.Join(f.home, ".config", "ghostty", "config"), "system ghostty\n")
	write(t, filepath.Join(f.home, ".ssh", "config"), "system ssh\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".config/bat/config", System: "~/.config/bat/config"},
		{Library: ".config/ghostty/config", System: "~/.config/ghostty/config"},
		{Library: ".ssh/config", System: "~/.ssh/config"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)
	f.app.WorkingDir = filepath.Join(f.home, ".config", "ghostty")

	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	candidates, err := saveCandidates("config", manifest, f.home, f.library, f.app.WorkingDir)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(candidates) != 3 || candidates[0].System != "~/.config/ghostty/config" {
		f.t.Fatalf("save candidates: %+v", candidates)
	}
}

func TestInstallListsWorkingDirectoryMatchFirst(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".config", "bat", "config"), "library bat\n")
	write(t, filepath.Join(f.library, ".config", "ghostty", "config"), "library ghostty\n")
	write(t, filepath.Join(f.library, ".ssh", "config"), "library ssh\n")
	write(t, filepath.Join(f.home, ".config", "bat", "config"), "system bat\n")
	write(t, filepath.Join(f.home, ".ssh", "config"), "system ssh\n")
	if err := os.MkdirAll(filepath.Join(f.home, ".config", "ghostty"), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".config/bat/config", System: "~/.config/bat/config"},
		{Library: ".config/ghostty/config", System: "~/.config/ghostty/config"},
		{Library: ".ssh/config", System: "~/.ssh/config"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)
	f.app.WorkingDir = filepath.Join(f.home, ".config", "ghostty")

	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	candidates, err := installCandidates("config", manifest, f.home, f.library, f.app.WorkingDir)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(candidates) != 3 || candidates[0].Library != ".config/ghostty/config" {
		f.t.Fatalf("install candidates: %+v", candidates)
	}
}

func TestInstallAcceptsManagedLibraryPath(t *testing.T) {
	f := newFixture(t)
	f.library = filepath.Join(f.home, "Documents", "dotfiles")
	libraryPath := filepath.Join(f.library, ".config", "ghostty", "config")
	systemPath := filepath.Join(f.home, ".config", "ghostty", "config")
	write(t, libraryPath, "library version\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".config/ghostty/config", System: "~/.config/ghostty/config"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)

	f.app.WorkingDir = filepath.Join(f.home, "elsewhere")
	out := f.run("install", ".config/ghostty/config")
	if got := read(t, systemPath); got != "library version\n" {
		f.t.Fatalf("library-relative install got %q", got)
	}
	if !strings.Contains(out, "System:  ~/.config/ghostty/config") {
		f.t.Fatalf("install output: %s", out)
	}

	out = f.run("install", "~/Documents/dotfiles/.config/ghostty/config")
	if got := read(t, systemPath); got != "library version\n" {
		f.t.Fatalf("install got %q", got)
	}
	if !strings.Contains(out, "System:  ~/.config/ghostty/config") {
		f.t.Fatalf("install output: %s", out)
	}

	write(t, libraryPath, "absolute library version\n")
	f.run("install", libraryPath)
	if got := read(t, systemPath); got != "absolute library version\n" {
		f.t.Fatalf("absolute library install got %q", got)
	}
}

func TestInstallListsWorkingLibraryDirectoryMatchFirstAndLibraryRootRemainsAmbiguous(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".config", "bat", "config"), "library bat\n")
	write(t, filepath.Join(f.library, ".config", "ghostty", "config"), "library ghostty\n")
	write(t, filepath.Join(f.library, ".ssh", "config"), "library ssh\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".config/bat/config", System: "~/.config/bat/config"},
		{Library: ".config/ghostty/config", System: "~/.config/ghostty/config"},
		{Library: ".ssh/config", System: "~/.ssh/config"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)
	f.app.WorkingDir = filepath.Join(f.library, ".config", "ghostty")

	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	candidates, err := installCandidates("config", manifest, f.home, f.library, f.app.WorkingDir)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(candidates) != 3 || candidates[0].Library != ".config/ghostty/config" {
		f.t.Fatalf("install candidates: %+v", candidates)
	}

	f.app.WorkingDir = f.library
	f.out.Reset()
	f.errOut.Reset()
	err = f.app.Run([]string{"install", "config"})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		f.t.Fatalf("expected ambiguity from library root, got %v", err)
	}
}

func TestInstallStillAcceptsAbsoluteSystemPath(t *testing.T) {
	f := newFixture(t)
	libraryPath := filepath.Join(f.library, ".zshrc")
	systemPath := filepath.Join(f.home, ".zshrc")
	write(t, libraryPath, "library\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{
		{Library: ".zshrc", System: "~/.zshrc"},
	}}); err != nil {
		f.t.Fatal(err)
	}
	f.run("library", f.library)

	f.run("install", systemPath)
	if got := read(t, systemPath); got != "library\n" {
		f.t.Fatalf("install got %q", got)
	}
}

func TestRejectsSystemPathOutsideHome(t *testing.T) {
	f := newFixture(t)
	f.run("library", f.library)
	err := f.app.Run([]string{"manage", filepath.Join(filepath.Dir(f.home), "outside")})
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
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: ".config/settings.json", System: "~/.config/settings.json"}}}); err != nil {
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

func TestUnmanageDeletesLibraryCopyKeepsSystemAndRemovesMapping(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.library, ".zshrc"), "same\n")
	write(t, filepath.Join(f.home, ".zshrc"), "same\n")
	f.run("library", f.library)
	f.run("manage", ".zshrc")

	out := f.run("unmanage", ".zshrc")
	if _, err := os.Lstat(filepath.Join(f.library, ".zshrc")); !os.IsNotExist(err) {
		f.t.Fatalf("library copy still exists or cannot be inspected: %v", err)
	}
	if got := read(t, filepath.Join(f.home, ".zshrc")); got != "same\n" {
		f.t.Fatalf("system file changed: %q", got)
	}
	if !strings.Contains(out, "Removed from library:") || !strings.Contains(out, "No longer managed: ~/.zshrc") {
		f.t.Fatalf("unmanage output: %s", out)
	}
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(manifest.Files) != 0 {
		f.t.Fatalf("managed mapping was retained: %+v", manifest.Files)
	}
}

func TestUnmanageRefusesToDeleteOnlyCopy(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.library, ".zshrc")
	write(t, path, "library only\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: ".zshrc", System: "~/.zshrc"}}}); err != nil {
		t.Fatal(err)
	}
	f.run("library", f.library)

	err := f.app.Run([]string{"unmanage", ".zshrc"})
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		f.t.Fatalf("expected not-installed error, got %v", err)
	}
	if got := read(t, path); got != "library only\n" {
		f.t.Fatalf("library-only file changed: %q", got)
	}
}

func TestUnmanageDoesNotManageAnUnknownSystemPath(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.home, ".unknown")
	write(t, path, "system only\n")
	f.run("library", f.library)

	err := f.app.Run([]string{"unmanage", path})
	if err == nil || !strings.Contains(err.Error(), "not managed") {
		f.t.Fatalf("expected not-managed error, got %v", err)
	}
	manifest, loadErr := loadManifest(filepath.Join(f.library, manifestName))
	if loadErr != nil {
		f.t.Fatal(loadErr)
	}
	if len(manifest.Files) != 0 {
		f.t.Fatalf("unmanage added an unknown mapping: %+v", manifest.Files)
	}
}

func TestUnmanageRemovesSystemOnlyEntry(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.home, ".zshrc")
	write(t, path, "system only\n")
	if err := saveManifest(filepath.Join(f.library, manifestName), Manifest{Version: 1, Files: []Entry{{Library: ".zshrc", System: "~/.zshrc", State: NotSaved}}}); err != nil {
		f.t.Fatal(err)
	}
	if err := saveLibrary(f.home, f.library); err != nil {
		f.t.Fatal(err)
	}

	out := f.run("unmanage", ".zshrc")
	if strings.Contains(out, "Removed from library:") || !strings.Contains(out, "No longer managed: ~/.zshrc") {
		f.t.Fatalf("unmanage output: %s", out)
	}
	if got := read(t, path); got != "system only\n" {
		f.t.Fatalf("system file changed: %q", got)
	}
	manifest, err := loadManifest(filepath.Join(f.library, manifestName))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(manifest.Files) != 0 {
		f.t.Fatalf("managed mapping was retained: %+v", manifest.Files)
	}
}
