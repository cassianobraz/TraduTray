//go:build windows

package cli

import (
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

func enableStartup(executable string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Windows startup registry key: %w", err)
	}
	defer key.Close()
	command := strconv.Quote(executable) + " run --background"
	if err := key.SetStringValue("TraduTray", command); err != nil {
		return fmt.Errorf("enable Windows startup: %w", err)
	}
	return nil
}

func disableStartup() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open Windows startup registry key: %w", err)
	}
	defer key.Close()
	if err := key.DeleteValue("TraduTray"); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("disable Windows startup: %w", err)
	}
	return nil
}
