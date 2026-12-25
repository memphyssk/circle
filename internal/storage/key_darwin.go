package storage

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Use the default login keychain directly. The file-based Keychain API
// works for this local ad-hoc app without data-protection entitlements.
// No password is passed to a subprocess or through command arguments.
func keychainKey(create bool) ([]byte, error) {
	const service = "com.local.circle.storage"
	const account = "state-v1"
	const missing = -25300 // errSecItemNotFound

	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("load macOS Keychain services: %w", err)
	}
	defer purego.Dlclose(lib)
	var find func(uintptr, uint32, string, uint32, string, *uint32, **byte, uintptr) int32
	var add func(uintptr, uint32, string, uint32, string, uint32, *byte, uintptr) int32
	var free func(uintptr, *byte) int32
	for name, fn := range map[string]any{
		"SecKeychainFindGenericPassword": &find,
		"SecKeychainAddGenericPassword":  &add,
		"SecKeychainItemFreeContent":     &free,
	} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return nil, fmt.Errorf("load macOS Keychain function: %w", err)
		}
		purego.RegisterFunc(fn, addr)
	}
	var size uint32
	var data *byte
	status := find(0, uint32(len(service)), service, uint32(len(account)), account, &size, &data, 0)
	if status == 0 {
		if data == nil {
			return nil, errors.New("empty Circle Keychain entry")
		}
		defer free(0, data)
		if size != keySize {
			return nil, errors.New("invalid Circle Keychain entry")
		}
		return append([]byte(nil), unsafe.Slice(data, keySize)...), nil
	}
	if status != missing {
		return nil, fmt.Errorf("read Circle encryption key from macOS Keychain (OSStatus %d)", status)
	}
	if !create {
		return nil, errors.New("Circle’s original encryption key is missing from Keychain. Restore it to open the existing database")
	}
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	status = add(0, uint32(len(service)), service, uint32(len(account)), account, keySize, &key[0], 0)
	if status != 0 {
		clear(key)
		return nil, fmt.Errorf("save Circle encryption key to macOS Keychain (OSStatus %d)", status)
	}
	return key, nil
}
