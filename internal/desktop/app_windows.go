//go:build windows

package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image/png"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/cassianobraz/tradutray/internal/config"
	"github.com/cassianobraz/tradutray/internal/translator"
	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

const (
	english        = "EN-US"
	portuguese     = "PT-BR"
	popupWidth     = 760
	popupHeight    = 510
	popupScreenGap = 16
	defaultDPI     = 96
)

//go:embed assets/tradutray.png
var iconBytes []byte

func Run(settings config.Settings, startHidden bool) error {
	detachConsole()
	window, err := newTranslatorWindow(settings)
	if err != nil {
		return fmt.Errorf("create translator window: %w", err)
	}
	defer window.Dispose()

	iconImage, err := png.Decode(bytes.NewReader(iconBytes))
	if err != nil {
		return fmt.Errorf("decode tray icon: %w", err)
	}
	bitmap, err := walk.NewBitmapFromImage(iconImage)
	if err != nil {
		return fmt.Errorf("create tray bitmap: %w", err)
	}
	defer bitmap.Dispose()
	icon, err := walk.NewIconFromBitmap(bitmap)
	if err != nil {
		return fmt.Errorf("create tray icon: %w", err)
	}
	defer icon.Dispose()
	if err := window.SetIcon(icon); err != nil {
		return fmt.Errorf("set translator icon: %w", err)
	}

	tray, err := walk.NewNotifyIcon(window)
	if err != nil {
		return fmt.Errorf("create Windows notification area icon: %w", err)
	}
	defer tray.Dispose()
	if err := tray.SetIcon(icon); err != nil {
		return fmt.Errorf("set notification area icon: %w", err)
	}
	if err := tray.SetToolTip("TraduTray - English / Português"); err != nil {
		return fmt.Errorf("set notification area tooltip: %w", err)
	}
	if err := tray.SetVisible(true); err != nil {
		return fmt.Errorf("show notification area icon: %w", err)
	}

	tray.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton || button == walk.RightButton {
			togglePopup(window)
		}
	})

	stopHotkey, err := installDoubleCopyHotkey(window)
	if err != nil {
		return fmt.Errorf("install Ctrl+C twice shortcut: %w", err)
	}
	defer stopHotkey()

	if !startHidden {
		showPopup(window)
	}

	window.Run()
	return nil
}

func newTranslatorWindow(settings config.Settings) (*walk.MainWindow, error) {
	var window *walk.MainWindow
	var sourceLabel, targetLabel, statusLabel *walk.Label
	var input, output *walk.TextEdit
	var translateButton *walk.PushButton
	from, to := english, portuguese
	client := translator.NewClient(settings.DeepLAPIURL, settings.DeepLAuthKey)
	statusText := "Ready to translate"
	if settings.DeepLAuthKey == "" {
		statusText = "Add DEEPL_AUTH_KEY to your .env file to enable translation."
	}

	windowDefinition := declarative.MainWindow{
		AssignTo: &window,
		Title:    "TraduTray",
		Size:     declarative.Size{Width: popupWidth, Height: popupHeight},
		MinSize:  declarative.Size{Width: 560, Height: 390},
		Font:     declarative.Font{Family: "Segoe UI", PointSize: 10},
		Visible:  false,
		Layout:   declarative.VBox{Margins: declarative.Margins{Left: 24, Top: 20, Right: 24, Bottom: 18}, Spacing: 15},
		Children: []declarative.Widget{
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 12},
				Children: []declarative.Widget{
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 3},
						Children: []declarative.Widget{
							declarative.Label{Text: "TraduTray", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 18}, TextColor: walk.RGB(31, 41, 55)},
							declarative.Label{Text: "Traduza com rapidez, sem sair do que está fazendo.", TextColor: walk.RGB(107, 114, 128)},
						},
					},
					declarative.PushButton{Text: "Hide (Esc)", OnClicked: func() { window.Hide() }},
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 10},
				Children: []declarative.Widget{
					declarative.Label{AssignTo: &sourceLabel, Text: languageName(from), Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 10}, TextColor: walk.RGB(37, 99, 235), StretchFactor: 1},
					declarative.PushButton{Text: "⇄", MinSize: declarative.Size{Width: 44}, OnClicked: func() {
						from, to = to, from
						_ = sourceLabel.SetText(languageName(from))
						_ = targetLabel.SetText(languageName(to))
						_ = output.SetText("")
						_ = statusLabel.SetText("Ready to translate")
					}},
					declarative.Label{AssignTo: &targetLabel, Text: languageName(to), Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 10}, TextColor: walk.RGB(37, 99, 235), StretchFactor: 1},
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 14},
				Children: []declarative.Widget{
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 8},
						Children: []declarative.Widget{
							declarative.Label{Text: "TEXT TO TRANSLATE", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 9}, TextColor: walk.RGB(107, 114, 128)},
							declarative.TextEdit{AssignTo: &input, MinSize: declarative.Size{Width: 220, Height: 220}, VScroll: true, StretchFactor: 1, Font: declarative.Font{Family: "Segoe UI", PointSize: 11}, Background: declarative.SolidColorBrush{Color: walk.RGB(255, 255, 255)}, TextColor: walk.RGB(31, 41, 55)},
						},
					},
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 8},
						Children: []declarative.Widget{
							declarative.Label{Text: "TRANSLATION", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 9}, TextColor: walk.RGB(107, 114, 128)},
							declarative.TextEdit{AssignTo: &output, MinSize: declarative.Size{Width: 220, Height: 220}, ReadOnly: true, VScroll: true, StretchFactor: 1, Font: declarative.Font{Family: "Segoe UI", PointSize: 11}, Background: declarative.SolidColorBrush{Color: walk.RGB(245, 247, 250)}, TextColor: walk.RGB(31, 41, 55)},
						},
					},
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 10},
				Children: []declarative.Widget{
					declarative.Label{AssignTo: &statusLabel, Text: statusText, TextColor: walk.RGB(107, 114, 128), StretchFactor: 1},
					declarative.PushButton{AssignTo: &translateButton, Text: "Translate  ·  Ctrl+Enter", MinSize: declarative.Size{Width: 170}, OnClicked: func() {}},
					declarative.PushButton{Text: "Quit", OnClicked: func() { walk.App().Exit(0) }},
				},
			},
			declarative.Label{Text: "Tip: press Ctrl+C twice anywhere to open TraduTray.", TextColor: walk.RGB(148, 163, 184), Font: declarative.Font{Family: "Segoe UI", PointSize: 9}},
		},
	}

	if err := windowDefinition.Create(); err != nil {
		return nil, err
	}
	translate := func() {
		if settings.DeepLAuthKey == "" {
			_ = statusLabel.SetText("Add DEEPL_AUTH_KEY to your .env file to enable translation.")
			return
		}
		text := strings.TrimSpace(input.Text())
		if text == "" {
			_ = statusLabel.SetText("Enter some text to translate.")
			return
		}
		translateButton.SetEnabled(false)
		_ = statusLabel.SetText("Translating…")
		source, target := deeplSourceCode(from), to
		go func() {
			translated, err := client.Translate(context.Background(), text, source, target)
			window.Synchronize(func() {
				translateButton.SetEnabled(true)
				if err != nil {
					_ = statusLabel.SetText("Translation failed: " + err.Error())
					return
				}
				_ = output.SetText(translated)
				_ = statusLabel.SetText("Translation complete")
			})
		}()
	}
	translateButton.Clicked().Attach(translate)
	shortcut := walk.NewAction()
	if err := shortcut.SetText("Translate"); err != nil {
		return nil, err
	}
	if err := shortcut.SetShortcut(walk.Shortcut{Modifiers: walk.ModControl, Key: walk.KeyReturn}); err != nil {
		return nil, err
	}
	shortcut.Triggered().Attach(translate)
	if err := window.ShortcutActions().Add(shortcut); err != nil {
		return nil, err
	}
	escape := walk.NewAction()
	if err := escape.SetText("Hide translator"); err != nil {
		return nil, err
	}
	if err := escape.SetShortcut(walk.Shortcut{Key: walk.KeyEscape}); err != nil {
		return nil, err
	}
	escape.Triggered().Attach(func() { window.Hide() })
	if err := window.ShortcutActions().Add(escape); err != nil {
		return nil, err
	}
	window.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		*canceled = true
		window.Hide()
	})
	return window, nil
}

func togglePopup(window *walk.MainWindow) {
	if window.Visible() {
		window.Hide()
		return
	}
	showPopup(window)
}

func showPopup(window *walk.MainWindow) {
	area := primaryMonitorWorkArea()
	dpi := window.DPI()
	if dpi <= 0 {
		dpi = defaultDPI
	}
	availableWidth := max(1, int(area.Right-area.Left)-2*popupScreenGap)
	availableHeight := max(1, int(area.Bottom-area.Top)-2*popupScreenGap)
	width := min(scaleForDPI(popupWidth, dpi), availableWidth)
	height := min(scaleForDPI(popupHeight, dpi), availableHeight)
	x := int(area.Right) - width - popupScreenGap
	y := int(area.Bottom) - height - popupScreenGap

	_ = window.SetBoundsPixels(walk.Rectangle{X: x, Y: y, Width: width, Height: height})
	window.Show()
	win.SetWindowPos(window.Handle(), win.HWND_TOPMOST, int32(x), int32(y), int32(width), int32(height), win.SWP_SHOWWINDOW)
	win.SetForegroundWindow(window.Handle())
}

func primaryMonitorWorkArea() win.RECT {
	var primary win.RECT
	found := false
	enumerate := syscall.NewLazyDLL("user32.dll").NewProc("EnumDisplayMonitors")
	callback := syscall.NewCallback(func(monitor, _, _, _ uintptr) uintptr {
		info := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
		if win.GetMonitorInfo(win.HMONITOR(monitor), &info) && info.DwFlags&win.MONITORINFOF_PRIMARY != 0 {
			primary = info.RcWork
			found = true
			return 0
		}
		return 1
	})
	enumerate.Call(0, 0, callback, 0)
	if found {
		return primary
	}
	return win.RECT{Left: 0, Top: 0, Right: win.GetSystemMetrics(win.SM_CXSCREEN), Bottom: win.GetSystemMetrics(win.SM_CYSCREEN)}
}

func scaleForDPI(value, dpi int) int { return (value*dpi + defaultDPI/2) / defaultDPI }

func languageName(code string) string {
	if code == english {
		return "English (US)"
	}
	return "Português (Brasil)"
}

func deeplSourceCode(code string) string {
	if code == english {
		return "EN"
	}
	return "PT"
}

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104
	wmKeyUp      = 0x0101
	wmSysKeyUp   = 0x0105
	vkC          = 0x43
	vkLControl   = 0xA2
	vkRControl   = 0xA3
)

type keyboardEvent struct {
	VKCode    uint32
	ScanCode  uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

func installDoubleCopyHotkey(window *walk.MainWindow) (func(), error) {
	user32 := syscall.NewLazyDLL("user32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setHook := user32.NewProc("SetWindowsHookExW")
	callNext := user32.NewProc("CallNextHookEx")
	unhook := user32.NewProc("UnhookWindowsHookEx")
	getAsyncKeyState := user32.NewProc("GetAsyncKeyState")
	getModuleHandle := kernel32.NewProc("GetModuleHandleW")
	var lastCopy atomic.Int64
	var cDown atomic.Bool
	callback := syscall.NewCallback(func(code int, message uintptr, data uintptr) uintptr {
		if code >= 0 {
			key := (*keyboardEvent)(unsafe.Pointer(data))
			if message == wmKeyUp || message == wmSysKeyUp {
				if key.VKCode == vkC {
					cDown.Store(false)
				}
			} else if message == wmKeyDown || message == wmSysKeyDown {
				if key.VKCode == vkC && !cDown.Swap(true) {
					left, _, _ := getAsyncKeyState.Call(uintptr(vkLControl))
					right, _, _ := getAsyncKeyState.Call(uintptr(vkRControl))
					if int16(left) < 0 || int16(right) < 0 {
						now := time.Now().UnixMilli()
						previous := lastCopy.Swap(now)
						if previous > 0 && now-previous <= 650 {
							window.Synchronize(func() { showPopup(window) })
							lastCopy.Store(0)
						}
					} else {
						lastCopy.Store(0)
					}
				}
			}
		}
		result, _, _ := callNext.Call(0, uintptr(code), message, data)
		return result
	})
	module, _, moduleErr := getModuleHandle.Call(0)
	if module == 0 {
		if moduleErr == nil {
			moduleErr = fmt.Errorf("Windows did not return the application module handle")
		}
		return nil, moduleErr
	}
	hook, _, callErr := setHook.Call(whKeyboardLL, callback, module, 0)
	if hook == 0 {
		if callErr == nil {
			callErr = fmt.Errorf("Windows did not return a keyboard hook handle")
		}
		return nil, callErr
	}
	return func() { _, _, _ = unhook.Call(hook) }, nil
}
