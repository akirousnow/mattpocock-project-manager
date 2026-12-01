package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

type Config struct {
	Projects        []string  `json:"projects"`
	Theme           ThemeMode `json:"theme"`
	SelectedProject string    `json:"selected_project,omitempty"`
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mattpocock-pm", "config.json"), nil
}

func Load(path string) (Config, error) {
	cfg := Config{Theme: ThemeSystem}
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{Theme: ThemeSystem}, err
	}
	cfg.normalize()
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if path == "" {
		return nil
	}
	cfg.normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (c *Config) AddProject(dir string) bool {
	clean := cleanAbs(dir)
	if clean == "" {
		return false
	}
	if slices.Contains(c.Projects, clean) {
		return false
	}
	c.Projects = append(c.Projects, clean)
	return true
}

func (c *Config) RemoveProject(dir string) bool {
	clean := cleanAbs(dir)
	idx := slices.Index(c.Projects, clean)
	if idx < 0 {
		return false
	}
	c.Projects = slices.Delete(c.Projects, idx, idx+1)
	if c.SelectedProject == clean {
		c.SelectedProject = ""
	}
	return true
}

func (c *Config) normalize() {
	switch c.Theme {
	case ThemeLight, ThemeDark, ThemeSystem:
	default:
		c.Theme = ThemeSystem
	}
	seen := make(map[string]struct{}, len(c.Projects))
	out := make([]string, 0, len(c.Projects))
	for _, p := range c.Projects {
		clean := cleanAbs(p)
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	c.Projects = out
	if c.SelectedProject != "" {
		c.SelectedProject = cleanAbs(c.SelectedProject)
	}
}

func cleanAbs(dir string) string {
	if dir == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	return filepath.Clean(abs)
}
