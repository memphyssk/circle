package bridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type manifest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Origins     []string `json:"allowed_origins"`
}

func manifestPath() (string, error) {
	// Isolate test installs from the real Chrome profile.
	if os.Getenv("CIRCLE_HOME") != "" {
		root, err := circleHome()
		if err != nil {
			return "", err
		}
		return filepath.Join(root, "NativeMessagingHosts", HostName+".json"), nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "Library", "Application Support", "Google", "Chrome", "NativeMessagingHosts", HostName+".json"), nil
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".circle-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Install registers a user-level Chrome native host. No administrator access,
// profile modification, extension installation or browser restart is performed.
func Install() error {
	relay := os.Getenv("CIRCLE_RELAY_PATH")
	if !filepath.IsAbs(relay) {
		return errors.New("start Circle from its Mac app to locate the browser relay")
	}
	fi, err := os.Stat(relay)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0111 == 0 {
		return errors.New("Circle browser relay is missing or not executable")
	}
	path, err := manifestPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(manifest{HostName, "Circle desktop bridge", relay, "stdio", []string{Origin}}, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, append(b, '\n'))
}

// Registered checks the host location too. Moving Circle from a mounted
// installer to Applications can leave an otherwise valid manifest behind.
func Registered() bool {
	relay := os.Getenv("CIRCLE_RELAY_PATH")
	if !filepath.IsAbs(relay) {
		return false
	}
	if fi, err := os.Stat(relay); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0111 == 0 {
		return false
	}
	path, err := manifestPath()
	if err != nil {
		return false
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > 16384 {
		return false
	}
	data, err := os.ReadFile(path)
	var m manifest
	return err == nil && json.Unmarshal(data, &m) == nil && m.Name == HostName &&
		m.Path == relay && m.Type == "stdio" && len(m.Origins) == 1 && m.Origins[0] == Origin
}

// Uninstall removes only Circle's own registration. Other browser hosts and
// user data are left untouched.
func Uninstall() error {
	path, err := manifestPath()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
