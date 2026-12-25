//go:build !darwin

package storage

import "errors"

func keychainKey(_ bool) ([]byte, error) {
	return nil, errors.New("Circle needs macOS Keychain. Use a separate CIRCLE_HOME for testing only")
}
