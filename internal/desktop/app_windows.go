//go:build windows

package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image/png"
	"strings"
	"syscall"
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
	popupWidth     = 600
	popupHeight    = 350
	popupScreenGap = 12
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
	if err := tray.SetToolTip("TraduTray — English / Português"); err != nil {
		return fmt.Errorf("set notification area tooltip: %w", err)
	}
	if err := tray.SetVisible(true); err != nil {
		return fmt.Errorf("show notification area icon: %w", err)
	}

	tray.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton || button == walk.RightButton {
			togglePopup(window)
		}
	})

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
	statusText := "Ready"
	if settings.DeepLAuthKey == "" {
		statusText = "DEEPL_AUTH_KEY was not loaded. Check your .env file."
	}

	windowDefinition := declarative.MainWindow{
		AssignTo: &window,
		Title:    "TraduTray",
		Size:     declarative.Size{Width: popupWidth, Height: popupHeight},
		Font:     declarative.Font{Family: "Segoe UI", PointSize: 10},
		Visible:  false,
		Layout:   declarative.VBox{Margins: declarative.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}, Spacing: 8},
		Children: []declarative.Widget{
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 8},
				Children: []declarative.Widget{
					declarative.Label{AssignTo: &sourceLabel, Text: languageName(from), StretchFactor: 1},
					declarative.PushButton{Text: "⇄", MinSize: declarative.Size{Width: 42}, OnClicked: func() {
						from, to = to, from
						_ = sourceLabel.SetText(languageName(from))
						_ = targetLabel.SetText(languageName(to))
						_ = output.SetText("")
					}},
					declarative.Label{AssignTo: &targetLabel, Text: languageName(to), StretchFactor: 1},
					declarative.PushButton{Text: "Hide", OnClicked: func() { window.Hide() }},
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 8},
				Children: []declarative.Widget{
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 4},
						Children: []declarative.Widget{
							declarative.Label{Text: "Text to translate"},
							declarative.TextEdit{AssignTo: &input, MinSize: declarative.Size{Width: 140, Height: 120}, VScroll: true, StretchFactor: 1},
						},
					},
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 4},
						Children: []declarative.Widget{
							declarative.Label{Text: "Translation"},
							declarative.TextEdit{AssignTo: &output, MinSize: declarative.Size{Width: 140, Height: 120}, ReadOnly: true, VScroll: true, StretchFactor: 1},
						},
					},
				},
			},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 8},
				Children: []declarative.Widget{
					declarative.Label{AssignTo: &statusLabel, Text: statusText, StretchFactor: 1},
					declarative.PushButton{AssignTo: &translateButton, Text: "Translate (Ctrl+Enter)"},
					declarative.PushButton{Text: "Quit (Esc)", OnClicked: func() { walk.App().Exit(0) }},
				},
			},
		},
	}

	if err := windowDefinition.Create(); err != nil {
		return nil, err
	}
	translate := func() {
		if settings.DeepLAuthKey == "" {
			_ = statusLabel.SetText("DEEPL_AUTH_KEY was not loaded. Check your .env file.")
			return
		}
		text := strings.TrimSpace(input.Text())
		if text == "" {
			_ = statusLabel.SetText("Enter text to translate")
			return
		}
		translateButton.SetEnabled(false)
		_ = statusLabel.SetText("Translating...")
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
	escape.Triggered().Attach(func() { walk.App().Exit(0) })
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
	return win.RECT{
		Left:   0,
		Top:    0,
		Right:  win.GetSystemMetrics(win.SM_CXSCREEN),
		Bottom: win.GetSystemMetrics(win.SM_CYSCREEN),
	}
}

func scaleForDPI(value, dpi int) int {
	return (value*dpi + defaultDPI/2) / defaultDPI
}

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
