//go:build !windows

package desktop

import (
	"errors"

	"github.com/cassianobraz/tradutray/internal/config"
)

func Run(config.Settings, bool) error {
	return errors.New("TraduTray's desktop interface is available on Windows only")
}
