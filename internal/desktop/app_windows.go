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
	popupMotionMS  = 180
)

//go:embed assets/tradutray.png
var iconBytes []byte

func Run(settings config.Settings, startHidden bool) error {
	detachConsole()
	iconImage, err := png.Decode(bytes.NewReader(iconBytes))
	if err != nil {
		return fmt.Errorf("decode tray icon: %w", err)
	}
	bitmap, err := walk.NewBitmapFromImage(iconImage)
	if err != nil {
		return fmt.Errorf("create tray bitmap: %w", err)
	}
	defer bitmap.Dispose()
	window, err := newTranslatorWindow(settings, bitmap)
	if err != nil {
		return fmt.Errorf("create translator window: %w", err)
	}
	defer window.Dispose()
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
		if button == walk.LeftButton {
			togglePopup(window)
		}
	})
	openAction := walk.NewAction()
	if err := openAction.SetText("Open"); err != nil {
		return fmt.Errorf("create tray Open action: %w", err)
	}
	openAction.Triggered().Attach(func() { showPopup(window) })
	if err := tray.ContextMenu().Actions().Add(openAction); err != nil {
		return fmt.Errorf("add tray Open action: %w", err)
	}
	quitAction := walk.NewAction()
	if err := quitAction.SetText("Quit"); err != nil {
		return fmt.Errorf("create tray Quit action: %w", err)
	}
	quitAction.Triggered().Attach(func() { walk.App().Exit(0) })
	if err := tray.ContextMenu().Actions().Add(quitAction); err != nil {
		return fmt.Errorf("add tray Quit action: %w", err)
	}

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

func newTranslatorWindow(settings config.Settings, brandImage walk.Image) (*walk.MainWindow, error) {
	var window *walk.MainWindow
	var sourceLabel, targetLabel, statusLabel *walk.Label
	var input, output *walk.TextEdit
	var translateButton, historyButton *walk.PushButton
	var languagePanel *walk.GradientComposite
	var editorPanel, historyPanel, translateActionsPanel *walk.Composite
	var historyList *walk.ListBox
	var historyEmpty *walk.Label
	from, to := english, portuguese
	type historyEntry struct{ source, result string }
	var history []historyEntry
	var progressActive atomic.Bool
	client := translator.NewClient(settings.DeepLAPIURL, settings.DeepLAuthKey)
	statusText := "Ready to translate"
	if settings.DeepLAuthKey == "" {
		statusText = "Add DEEPL_AUTH_KEY to your .env file to enable translation."
	}
	switchDirection := func() {
		from, to = to, from
		_ = sourceLabel.SetText(languageName(from))
		_ = targetLabel.SetText(languageName(to))
		_ = output.SetText("")
		_ = statusLabel.SetText("Ready to translate")
	}

	windowDefinition := declarative.MainWindow{
		AssignTo:   &window,
		Title:      "TraduTray",
		Size:       declarative.Size{Width: popupWidth, Height: popupHeight},
		MinSize:    declarative.Size{Width: 440, Height: 340},
		Font:       declarative.Font{Family: "Segoe UI", PointSize: 10},
		Background: declarative.SolidColorBrush{Color: walk.RGB(238, 245, 249)},
		Visible:    false,
		Layout:     declarative.VBox{Margins: declarative.Margins{Left: 20, Top: 16, Right: 20, Bottom: 14}, Spacing: 10},
		Children: []declarative.Widget{
			declarative.GradientComposite{
				Color1:  walk.RGB(24, 52, 61),
				Color2:  walk.RGB(31, 111, 108),
				MinSize: declarative.Size{Height: 68},
				MaxSize: declarative.Size{Height: 68},
				Layout:  declarative.HBox{Margins: declarative.Margins{Left: 14, Top: 8, Right: 10, Bottom: 8}, Spacing: 10},
				Children: []declarative.Widget{
					declarative.ImageView{Image: brandImage, Mode: declarative.ImageViewModeZoom, MinSize: declarative.Size{Width: 50, Height: 50}, MaxSize: declarative.Size{Width: 50, Height: 50}},
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 3},
						Children: []declarative.Widget{
							declarative.Label{Text: "TraduTray", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 18}, TextColor: walk.RGB(255, 255, 255)},
							declarative.Label{Text: "Traduza sem interromper seu fluxo.", Font: declarative.Font{Family: "Segoe UI", PointSize: 9}, TextColor: walk.RGB(215, 236, 233)},
						},
					},
					declarative.PushButton{Text: "History  ·  Ctrl+H", AssignTo: &historyButton, OnClicked: func() {}},
					declarative.PushButton{Text: "Hide (Esc)", OnClicked: func() { hidePopup(window) }},
				},
			},
			declarative.GradientComposite{
				AssignTo: &languagePanel,
				Color1:   walk.RGB(226, 239, 236),
				Color2:   walk.RGB(216, 233, 230),
				MinSize:  declarative.Size{Height: 42},
				Layout:   declarative.HBox{Margins: declarative.Margins{Left: 12, Top: 4, Right: 12, Bottom: 4}, Spacing: 10},
				Children: []declarative.Widget{
					declarative.Label{AssignTo: &sourceLabel, Text: languageName(from), Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 11}, TextColor: walk.RGB(18, 83, 76), StretchFactor: 1},
					declarative.PushButton{Text: "⇄  Tab", MinSize: declarative.Size{Width: 68}, OnClicked: func() {
						switchDirection()
					}},
					declarative.Label{AssignTo: &targetLabel, Text: languageName(to), Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 11}, TextColor: walk.RGB(18, 83, 76), StretchFactor: 1},
				},
			},
			declarative.Composite{
				AssignTo:      &editorPanel,
				StretchFactor: 1,
				Background:    declarative.SolidColorBrush{Color: walk.RGB(255, 255, 255)},
				Layout:        declarative.HBox{Spacing: 14},
				Children: []declarative.Widget{
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 8},
						Children: []declarative.Widget{
							declarative.Label{Text: "Text to translate", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 11}, TextColor: walk.RGB(38, 62, 76)},
							declarative.TextEdit{AssignTo: &input, MinSize: declarative.Size{Width: 180, Height: 190}, VScroll: true, StretchFactor: 1, Font: declarative.Font{Family: "Segoe UI", PointSize: 11}, Background: declarative.SolidColorBrush{Color: walk.RGB(255, 255, 255)}, TextColor: walk.RGB(31, 41, 55)},
						},
					},
					declarative.Composite{
						StretchFactor: 1,
						Layout:        declarative.VBox{Spacing: 8},
						Children: []declarative.Widget{
							declarative.Label{Text: "Translation", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 11}, TextColor: walk.RGB(38, 62, 76)},
							declarative.TextEdit{AssignTo: &output, MinSize: declarative.Size{Width: 180, Height: 190}, ReadOnly: true, VScroll: true, StretchFactor: 1, Font: declarative.Font{Family: "Segoe UI", PointSize: 11}, Background: declarative.SolidColorBrush{Color: walk.RGB(232, 241, 247)}, TextColor: walk.RGB(31, 41, 55)},
						},
					},
				},
			},
			declarative.Composite{AssignTo: &historyPanel, Visible: false, StretchFactor: 1, Background: declarative.SolidColorBrush{Color: walk.RGB(255, 255, 255)}, Layout: declarative.VBox{Margins: declarative.Margins{Left: 12, Top: 8, Right: 12, Bottom: 8}, Spacing: 4}, Children: []declarative.Widget{
				declarative.Label{Text: "Histórico desta sessão", Font: declarative.Font{Family: "Segoe UI Semibold", PointSize: 14}, TextColor: walk.RGB(25, 56, 73)},
				declarative.Label{AssignTo: &historyEmpty, Text: "Suas traduções recentes aparecem aqui.", Font: declarative.Font{Family: "Segoe UI", PointSize: 11}, TextColor: walk.RGB(98, 119, 127)},
				declarative.ListBox{AssignTo: &historyList, StretchFactor: 1, Background: declarative.SolidColorBrush{Color: walk.RGB(246, 250, 252)}, Font: declarative.Font{Family: "Segoe UI", PointSize: 10}},
			}},
			declarative.Composite{
				Layout: declarative.HBox{Spacing: 10},
				Children: []declarative.Widget{
					declarative.Composite{AssignTo: &translateActionsPanel, Layout: declarative.HBox{Spacing: 10}, Children: []declarative.Widget{
						declarative.Label{AssignTo: &statusLabel, Text: statusText, TextColor: walk.RGB(107, 114, 128), StretchFactor: 1},
						declarative.PushButton{AssignTo: &translateButton, Text: "Translate  ·  Ctrl+Enter", MinSize: declarative.Size{Width: 170}, OnClicked: func() {}},
					}},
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
		progressActive.Store(true)
		statusLabel.SetTextColor(walk.RGB(82, 47, 196))
		_ = statusLabel.SetText("Translating")
		go func() {
			ticker := time.NewTicker(360 * time.Millisecond)
			defer ticker.Stop()
			dots := 0
			for progressActive.Load() {
				<-ticker.C
				if !progressActive.Load() {
					return
				}
				dots = (dots + 1) % 4
				message := "Translating" + strings.Repeat(".", dots)
				window.Synchronize(func() {
					if progressActive.Load() {
						_ = statusLabel.SetText(message)
					}
				})
			}
		}()
		_ = statusLabel.SetText("Translating…")
		source, target := deeplSourceCode(from), to
		go func() {
			translated, err := client.Translate(context.Background(), text, source, target)
			progressActive.Store(false)
			window.Synchronize(func() {
				translateButton.SetEnabled(true)
				statusLabel.SetTextColor(walk.RGB(42, 66, 82))
				if err != nil {
					_ = statusLabel.SetText("Translation failed: " + err.Error())
					return
				}
				_ = output.SetText(translated)
				history = append([]historyEntry{{source: text, result: translated}}, history...)
				historyEmpty.SetVisible(false)
				items := make([]string, 0, len(history))
				for _, entry := range history {
					items = append(items, entry.source+"  →  "+entry.result)
				}
				_ = historyList.SetModel(items)
				_ = statusLabel.SetText("Translation complete")
			})
		}()
	}
	showHistory := func() {
		bounds := window.BoundsPixels()
		show := !historyPanel.Visible()
		historyPanel.SetVisible(show)
		editorPanel.SetVisible(!show)
		languagePanel.SetVisible(!show)
		translateActionsPanel.SetVisible(!show)
		if show {
			_ = historyButton.SetText("Back to translator  ·  Ctrl+H")
		} else {
			_ = historyButton.SetText("History  ·  Ctrl+H")
		}
		_ = window.SetBoundsPixels(bounds)
	}
	historyButton.Clicked().Attach(showHistory)
	addShortcut := func(label string, shortcut walk.Shortcut, action func()) error {
		a := walk.NewAction()
		if err := a.SetText(label); err != nil {
			return err
		}
		if err := a.SetShortcut(shortcut); err != nil {
			return err
		}
		a.Triggered().Attach(action)
		return window.ShortcutActions().Add(a)
	}
	if err := addShortcut("Switch translation direction", walk.Shortcut{Key: walk.KeyTab}, func() {
		switchDirection()
	}); err != nil {
		return nil, err
	}
	if err := addShortcut("Show session history", walk.Shortcut{Modifiers: walk.ModControl, Key: walk.KeyH}, showHistory); err != nil {
		return nil, err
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
	escape.Triggered().Attach(func() { hidePopup(window) })
	if err := window.ShortcutActions().Add(escape); err != nil {
		return nil, err
	}
	window.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		*canceled = true
		hidePopup(window)
	})
	return window, nil
}

func togglePopup(window *walk.MainWindow) {
	if window.Visible() {
		hidePopup(window)
		return
	}
	showPopup(window)
}

func showPopup(window *walk.MainWindow) {
	area := primaryMonitorWorkArea()
	visible := window.Visible()
	if !visible {
		// Associate the hidden window with its target monitor before reading DPI.
		win.SetWindowPos(window.Handle(), win.HWND_TOPMOST, int32(area.Left)+popupScreenGap, int32(area.Top)+popupScreenGap, 1, 1, win.SWP_NOACTIVATE)
	}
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

	flags := uint32(win.SWP_NOACTIVATE)
	if visible {
		flags |= win.SWP_SHOWWINDOW
	}
	win.SetWindowPos(window.Handle(), win.HWND_TOPMOST, int32(x), int32(y), int32(width), int32(height), flags)
	if !visible && !win.AnimateWindow(window.Handle(), popupMotionMS, win.AW_BLEND|win.AW_ACTIVATE) {
		window.Show()
	}
	var bounds win.RECT
	if win.GetWindowRect(window.Handle(), &bounds) {
		width = int(bounds.Right - bounds.Left)
		height = int(bounds.Bottom - bounds.Top)
		x = max(int(area.Left)+popupScreenGap, int(area.Right)-width-popupScreenGap)
		y = max(int(area.Top)+popupScreenGap, int(area.Bottom)-height-popupScreenGap)
	}
	win.SetWindowPos(window.Handle(), win.HWND_TOPMOST, int32(x), int32(y), int32(width), int32(height), win.SWP_SHOWWINDOW)
	win.SetForegroundWindow(window.Handle())
}

func hidePopup(window *walk.MainWindow) {
	if !win.AnimateWindow(window.Handle(), popupMotionMS, win.AW_HIDE|win.AW_BLEND) {
		window.Hide()
	}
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
