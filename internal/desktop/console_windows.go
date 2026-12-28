//go:build windows

package desktop

import "syscall"

func detachConsole() {
	freeConsole := syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole")
	_, _, _ = freeConsole.Call()
}
