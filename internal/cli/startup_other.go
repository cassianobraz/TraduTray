//go:build !windows

package cli

import "errors"

func enableStartup(string) error { return errors.New("automatic startup is supported on Windows only") }
func disableStartup() error      { return errors.New("automatic startup is supported on Windows only") }
