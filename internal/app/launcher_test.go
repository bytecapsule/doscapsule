package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDosboxInDirAcceptsBothNames(t *testing.T) {
	// Only the portable-marker conf: no binary, must not resolve.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dosbox-staging.conf"), []byte("x"), 0o644)
	if got := dosboxInDir(dir); got != "" {
		t.Fatalf("conf-only dir resolved to %q", got)
	}
	// The name every Windows distribution ships.
	os.WriteFile(filepath.Join(dir, "dosbox.exe"), []byte("x"), 0o644)
	if got := dosboxInDir(dir); filepath.Base(got) != "dosbox.exe" {
		t.Fatalf("dosbox.exe not picked, got %q", got)
	}
	// The name macOS/Linux packages use.
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "dosbox-staging"), []byte("x"), 0o644)
	if got := dosboxInDir(dir); filepath.Base(got) != "dosbox-staging" {
		t.Fatalf("dosbox-staging not picked, got %q", got)
	}
	// Letter case must not matter.
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "DOSBOX.EXE"), []byte("x"), 0o644)
	if got := dosboxInDir(dir); filepath.Base(got) != "DOSBOX.EXE" {
		t.Fatalf("DOSBOX.EXE not picked, got %q", got)
	}
	// The debugger build and unrelated files must be skipped.
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "dosbox_with_debugger.exe"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "dosbox.txt"), []byte("x"), 0o644)
	if got := dosboxInDir(dir); got != "" {
		t.Fatalf("non-main files resolved: %q", got)
	}
}

func TestResolveDosboxInDirPortableBundle(t *testing.T) {
	base := t.TempDir()
	bundle := filepath.Join(base, "binaries", "dosbox")
	if err := os.MkdirAll(bundle, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(bundle, "dosbox.exe"), []byte("x"), 0o644)
	// The portable marker shares the prefix and must not shadow the binary.
	os.WriteFile(filepath.Join(bundle, "dosbox-staging.conf"), []byte("x"), 0o644)
	if got := resolveDosboxInDir(base); filepath.Base(got) != "dosbox.exe" {
		t.Fatalf("portable bundle not resolved, got %q", got)
	}
}

func TestResolveDosboxInDirFixedSubdirs(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "dosbox-bin")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(sub, "dosbox-staging"), []byte("x"), 0o644)
	if got := resolveDosboxInDir(base); filepath.Base(got) != "dosbox-staging" {
		t.Fatalf("dosbox-bin not resolved, got %q", got)
	}
}

func TestResolveDosboxInDirDevLayoutSkipsDirs(t *testing.T) {
	base := t.TempDir()
	bin := filepath.Join(base, "binaries")
	if err := os.MkdirAll(filepath.Join(bin, "dosbox-staging-v0.83.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(bin, "dosbox-staging-x86_64-apple-darwin"), []byte("x"), 0o755)
	got := resolveDosboxInDir(base)
	if filepath.Base(got) != "dosbox-staging-x86_64-apple-darwin" {
		t.Fatalf("dev layout not resolved, got %q", got)
	}
}

func TestResolveDosboxEnvOverride(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dosbox-custom")
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOSCAPSULE_DOSBOX", p)
	if got := resolveDosbox(); got != p {
		t.Fatalf("env override ignored, got %q", got)
	}
}
