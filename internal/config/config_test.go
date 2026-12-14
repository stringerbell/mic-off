package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg != Default() {
		t.Fatalf("got %+v, want defaults", cfg)
	}
}

func TestSaveThenLoadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	want := Config{Hotkey: "cmd+shift+f5", StartAtLogin: true}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}

func TestLoadCorruptFileReturnsDefaultsAndError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	cfg, err := Load(path)
	if err == nil {
		t.Fatal("expected error")
	}
	if cfg != Default() {
		t.Fatalf("got %+v, want defaults", cfg)
	}
}

func TestLoadEmptyHotkeyFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"hotkey": "", "start_at_login": true}`), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Hotkey != DefaultHotkey || !cfg.StartAtLogin {
		t.Fatalf("got %+v", cfg)
	}
}

// A settings file written before the on-screen flash existed has no
// show_flash key; the flash must stay on for it rather than read as false.
func TestLoadOlderFileKeepsFlashOnAndExplicitOffIsRespected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"hotkey": "ctrl+alt+m", "start_at_login": true}`), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ShowFlash || !cfg.StartAtLogin {
		t.Fatalf("got %+v, want flash on and start at login kept", cfg)
	}
	cfg.ShowFlash = false
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(path); got.ShowFlash {
		t.Fatal("flash switched off must stay off after a reload")
	}
}
