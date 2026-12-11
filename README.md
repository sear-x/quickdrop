# QuickDrop

A tiny, on-demand Windows utility for sending files, photos, and quick text notes from your phone to your PC over local Wi-Fi, with no phone app, no cloud account, and 0 MB RAM used when closed.

## Features

- **Launch on demand, close to kill**: Open when needed; closing the window shuts down the local server and exits cleanly with no background tray process.
- **Instant QR pairing**: Detects your PC's local Wi-Fi IPv4 address and displays a scannable QR code for your phone camera.
- **All file types & quick notes**: Pick one or more original photos, videos, PDFs, documents, archives, audio clips, or any other file, plus quick text notes, and send them in one tap with live upload progress.
- **Clean, non-overwriting storage**: Saves originals directly into dated folders (`YYYY-MM Mon\DD Day`, e.g. `Downloads\QuickDrop\2026-12 Dec\07 Mon\`) without overwriting existing files. Notes save as timestamped UTF-8 `.txt` files.
- **One-click PC actions**: Preview received photos, videos, audio, text/code, and file details in-window; copy decoded photo bitmaps (with EXIF orientation applied), note text, or Windows file references (`CF_HDROP`) straight to the clipboard; or reveal files in File Explorer.
- **Optional auto-copy & port fallback**: Automatically copy incoming drops with `-auto-copy` or `autoCopy`, and automatically fall back if the preferred port (`8787`) is already busy.
- **Persistent pairing URL with one-click Reset QR**: Reuses your pairing token across launches so a bookmarked phone page keeps working, or click **Reset QR** to immediately revoke the old token and disconnect active phones.

## Requirements

- **Windows 10 or Windows 11** with the **Microsoft Edge WebView2 Runtime** (preinstalled on Windows 11 and most Windows 10 systems).
- **Same private Wi-Fi network or phone hotspot** for your phone and PC (accept the Windows Firewall prompt once for **Private** networks).
- **Go 1.26+** if building from source (`go.mod` specifies `go 1.26.0`).

> **Note:** On macOS or Linux, the desktop WebView2 window is not supported; pass `-headless` to run the terminal server.

## Quick Start

### Build the Windows Executable

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
```

This builds `dist\QuickDrop.exe` with `-trimpath -ldflags "-H=windowsgui -s -w"`.

### Create a Start Menu (or Desktop) Shortcut

```powershell
powershell -ExecutionPolicy Bypass -File scripts\create-shortcut.ps1
```

Pass `-Desktop` to also place a shortcut on your Desktop.

### Run Directly from Source

```powershell
go run ./cmd/quickdrop
```

### How to Use

1. Launch `QuickDrop.exe` (or run `go run ./cmd/quickdrop`). On first launch, allow Windows Defender Firewall access for **Private** networks.
2. Scan the QR code with your phone camera (on the same Wi-Fi network or hotspot) to open the mobile upload page in your browser.
3. Pick files or photos, or type a quick note, and tap Send. Items save immediately into dated folders under `Downloads\QuickDrop` (or your configured folder).
4. In the QuickDrop desktop window, click an item to preview, copy it to the Windows clipboard, or reveal it in File Explorer. Close the window when finished to shut down the server cleanly.

## Configuration & CLI Flags

On first run, QuickDrop creates `%APPDATA%\QuickDrop\config.json` (unless `-config` is passed):

```json
{
  "saveDir": "",
  "port": 8787,
  "autoCopy": false,
  "pairToken": "..."
}
```

- `saveDir`: Custom save folder (supports `~/...` expansion). Empty defaults to `Downloads\QuickDrop`.
- `port`: Preferred TCP port (`1` to `65535`, default `8787`). Falls back sequentially if busy.
- `autoCopy`: Automatically copy received files, photos, and notes to the Windows clipboard (`false` by default).
- `pairToken`: Automatically generated 128-bit URL-safe pairing token. Delete it or click **Reset QR** in the app to rotate.

CLI flags override config values for that run:

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-headless` | `false` | Run in terminal mode without opening the desktop window |
| `-dir` | `Downloads\QuickDrop` | Folder where received files and notes are saved |
| `-port` | `8787` | Preferred TCP port to listen on |
| `-auto-copy` | `false` | Automatically copy received files and notes to the clipboard |
| `-host` | auto-detected | Override the LAN IP or hostname embedded in the phone URL |
| `-config` | `%APPDATA%\QuickDrop\config.json` | Path to a custom JSON config file |

## Security Model

- **Private Wi-Fi / hotspot only**: QuickDrop serves unencrypted local HTTP (`http://<lan-ip>:<port>/s/<token>/`) so phones can connect without self-signed certificate warnings. Do not use it on untrusted public Wi-Fi networks.
- **Token-scoped endpoints**: Both the LAN upload server (`/s/<token>/`) and the loopback-only desktop UI server (`127.0.0.1`, `/ui/<uiToken>/`) reject requests without a valid constant-time-matched token.
- **Persistent pairing token**: `pairToken` is saved in `config.json` across launches for convenience. Click **Reset QR** anytime to generate a new token, update `config.json`, and immediately drop active phone sessions.
- **Safe file handling**: Uploaded filenames are sanitized (stripping path components, illegal characters, Windows reserved device names, and `desktop.ini`), max upload size is capped at `256 MiB` (`1 MiB` for notes), and previewed files in the desktop UI are content-sniffed and sandboxed.

## Reproducible Icon & Resource Files

`assets/icon/quickdrop.ico`, `cmd/quickdrop/resource_windows_amd64.syso`, and `cmd/quickdrop/resource_windows_arm64.syso` are generated deterministically by `tools/genicon`:

```powershell
go run ./tools/genicon
```

CI runs `go run ./tools/genicon -verify` to confirm the committed binary resources match the generator output (pixel-exact across Go versions).

## Troubleshooting

- **Phone cannot reach the URL**: Make sure both devices are on the same **Private** Wi-Fi network (not Guest isolation) and allow QuickDrop through Windows Defender Firewall for Private networks.
- **Wrong IP detected (VPN / WSL / virtual adapter)**: QuickDrop deprioritizes common virtual adapters, or you can specify your Wi-Fi IP explicitly with `-host 192.168.x.x`.
- **Windows SmartScreen warning on self-built/unsigned `.exe`**: Unsigned local Go binaries can trigger SmartScreen when downloaded. Building locally with `scripts\build-windows.ps1` or `go run ./cmd/quickdrop` avoids download provenance flags.
- **Copying HEIC or non-image files**: Supported image formats copy as bitmaps (for direct pasting into image editors and chats); non-image files and formats such as HEIC copy to the Windows clipboard as file references (`CF_HDROP`) so you can paste them into File Explorer or other apps, or click **Show in Explorer** / **Open Folder** to open the original file.

## License

[MIT](LICENSE)
