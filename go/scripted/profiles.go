package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) profilesPath() string {
	return filepath.Join(s.dir, "profiles.json")
}

func deepCopyWidgets(widgets []WidgetConfig) []WidgetConfig {
	out := make([]WidgetConfig, len(widgets))
	for i, w := range widgets {
		out[i] = deepCopyWidget(w)
	}
	return out
}

func deepCopyProfile(p LayoutProfile) LayoutProfile {
	p.Widgets = deepCopyWidgets(p.Widgets)
	return p
}

// Profiles returns a copy of all saved desktop layout profiles.
func (s *Store) Profiles() []LayoutProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LayoutProfile, len(s.profiles))
	for i, p := range s.profiles {
		out[i] = deepCopyProfile(p)
	}
	return out
}

// GetProfile returns a saved layout profile by ID.
func (s *Store) GetProfile(id string) (LayoutProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.profiles {
		if p.ID == id {
			return deepCopyProfile(p), true
		}
	}
	return LayoutProfile{}, false
}

// SaveProfile saves or updates a named layout profile with a snapshot of widgets.
func (s *Store) SaveProfile(name string, widgets []WidgetConfig) (LayoutProfile, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return LayoutProfile{}, fmt.Errorf("profile name cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	copied := deepCopyWidgets(widgets)
	for i := range copied {
		copied[i] = NormalizeWidget(copied[i])
	}

	now := time.Now()
	for i := range s.profiles {
		if strings.EqualFold(s.profiles[i].Name, cleanName) {
			s.profiles[i].Name = cleanName
			s.profiles[i].Widgets = copied
			s.profiles[i].Updated = now
			saved := deepCopyProfile(s.profiles[i])
			return saved, writeJSONAtomic(s.profilesPath(), s.profiles)
		}
	}

	p := LayoutProfile{
		ID:      newID(),
		Name:    cleanName,
		Widgets: copied,
		Updated: now,
	}
	s.profiles = append(s.profiles, p)
	return deepCopyProfile(p), writeJSONAtomic(s.profilesPath(), s.profiles)
}

// DeleteProfile deletes a saved layout profile by ID.
func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LayoutProfile, 0, len(s.profiles))
	for _, p := range s.profiles {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.profiles = out
	if s.settings.ActiveProfile == id {
		s.settings.ActiveProfile = ""
		_ = writeJSONAtomic(s.settingsPath(), s.settings)
	}
	return writeJSONAtomic(s.profilesPath(), s.profiles)
}

// ReplaceAllWidgets replaces the active widget collection atomically in widgets.json.
func (s *Store) ReplaceAllWidgets(widgets []WidgetConfig) ([]WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := deepCopyWidgets(widgets)
	now := time.Now()
	for i := range copied {
		if copied[i].ID == "" {
			copied[i].ID = newID()
		}
		if copied[i].Created.IsZero() {
			copied[i].Created = now
		}
		copied[i].Modified = now
		copied[i] = NormalizeWidget(copied[i])
	}
	s.widgets = copied
	if err := writeJSONAtomic(s.widgetsPath(), s.widgets); err != nil {
		return nil, err
	}
	return deepCopyWidgets(s.widgets), nil
}
