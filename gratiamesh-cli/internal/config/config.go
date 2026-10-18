package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// Profile holds config for a single CLI profile.
type Profile struct {
	ServerURL    string `mapstructure:"server_url"`
	APIKey       string `mapstructure:"api_key"`
	Token        string `mapstructure:"token"`         // JWT access token
	RefreshToken string `mapstructure:"refresh_token"` // JWT refresh token
	Insecure     bool   `mapstructure:"insecure"`
}

// Manager loads / stores profiles in XDG config dir.
type Manager struct {
	v      *viper.Viper
	active string
}

// NewManager creates a config manager.
func NewManager() *Manager {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")

	configDir := filepath.Join(os.Getenv("HOME"), ".config", "gratiamesh")
	_ = os.MkdirAll(configDir, 0700)
	v.AddConfigPath(configDir)
	_ = v.ReadInConfig()

	v.SetEnvPrefix("GRATIAMESH")
	v.AutomaticEnv()

	return &Manager{v: v, active: v.GetString("profile")}
}

// Active returns the current profile name.
func (m *Manager) Active() string {
	if m.active == "" {
		return "default"
	}
	return m.active
}

// GetProfile reads a named profile.
func (m *Manager) GetProfile(name string) Profile {
	if name == "" {
		name = m.Active()
	}
	var p Profile
	_ = m.v.UnmarshalKey(fmt.Sprintf("profiles.%s", name), &p)
	return p
}

// SetProfile saves a named profile.
func (m *Manager) SetProfile(name string, p Profile) error {
	m.v.Set(fmt.Sprintf("profiles.%s", name), p)
	configDir := filepath.Join(os.Getenv("HOME"), ".config", "gratiamesh")
	return m.v.WriteConfigAs(filepath.Join(configDir, "config.yaml"))
}

// SetActive records which profile is active.
func (m *Manager) SetActive(name string) error {
	m.v.Set("profile", name)
	configDir := filepath.Join(os.Getenv("HOME"), ".config", "gratiamesh")
	return m.v.WriteConfigAs(filepath.Join(configDir, "config.yaml"))
}
