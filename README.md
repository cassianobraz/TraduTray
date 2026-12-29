# TraduTray

TraduTray is a native Windows translator that lives in the notification area. Click the tray icon with either mouse button to open or hide its translator panel, or press `Ctrl+C` twice in quick succession while TraduTray is running to open it. English (US) → Portuguese (Brazil) is the default direction; use the arrow button to switch directions. Translation is provided by DeepL.

The app and tray use custom artwork with overlapping speech bubbles and translation arrows. Its source is `tools/icon`, and the generated PNG is `internal/desktop/assets/tradutray.png`.

## Requirements

- Go 1.24 or newer
- A DeepL API key for the DeepL API Free endpoint
- A Windows desktop environment for the tray and automatic startup features

## Configure

Copy `.env.example` to `.env` and set `DEEPL_AUTH_KEY` to a newly generated DeepL key:

```dotenv
DEEPL_AUTH_KEY=your-new-deepl-key
```

The `.env` file is ignored by Git. You can also provide `DEEPL_AUTH_KEY` as a process environment variable. Process environment variables take precedence over `.env`.

## Run

```powershell
go run ./cmd/tradutray run
```

Running the executable opens the translator panel at the lower right of the primary monitor. Clicking the tray icon with either mouse button toggles the panel. Press **Ctrl+C** twice quickly while the app is running to open or bring the panel forward. Click **Hide (Esc)** or press **Esc** to return to the tray; click **Quit** to exit. Press **Tab** to switch the translation direction, **Ctrl+H** to open or close the current session history, and **Ctrl+Enter** or click **Translate** to translate. History is kept in memory for the current run and clears when TraduTray exits. `run --background` starts hidden in the tray, which is the mode used by Windows startup.

Regenerate the app icon after changing its source:

```powershell
go run ./tools/icon
```

## Start with Windows

Build the executable with this command. Configuration loads `.env` from the current directory, from beside the executable, or from its parent directory, so the repository-root `.env` works with the `bin` output below:

```powershell
go build -o bin/tradutray.exe ./cmd/tradutray
```

Then enable startup for the current Windows user:

```powershell
bin\tradutray.exe startup enable
```

Disable it with:

```powershell
bin\tradutray.exe startup disable
```

The startup command is stored under the current user's Windows `Run` registry key. It does not require administrator access. The app still opens if `.env` is not configured, and shows a reminder that `DEEPL_AUTH_KEY` is needed before translation can run.

## Project layout

```text
cmd/tradutray/       Application entry point
internal/cli/        Cobra commands and Windows startup integration
internal/config/     Environment-based configuration
internal/desktop/    Native Windows popup and notification area integration
tools/icon/          Source for the app icon artwork
internal/translator/ DeepL HTTP client
```
