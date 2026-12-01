package config

import (
	"path/filepath"
	"testing"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mattpocock-pm", "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing file: %v", err)
	}
	if cfg.Theme != ThemeSystem || len(cfg.Projects) != 0 {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	p1 := filepath.Join(dir, "proj-a")
	p2 := filepath.Join(dir, "proj-b")
	if !cfg.AddProject(p1) {
		t.Fatal("expected AddProject p1 to succeed")
	}
	if cfg.AddProject(p1) {
		t.Fatal("expected duplicate AddProject p1 to return false")
	}
	cfg.AddProject(p2)
	cfg.Theme = ThemeDark
	cfg.SelectedProject = p1

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if got.Theme != ThemeDark || got.SelectedProject != p1 || len(got.Projects) != 2 {
		t.Fatalf("unexpected round-tripped config: %+v", got)
	}

	if !got.RemoveProject(p1) {
		t.Fatal("expected RemoveProject p1 to succeed")
	}
	if got.SelectedProject != "" || len(got.Projects) != 1 || got.Projects[0] != p2 {
		t.Fatalf("unexpected config after remove: %+v", got)
	}
}
