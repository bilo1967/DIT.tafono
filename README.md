# DIT.tafono

Portable Windows x64 dictation using the local Kroko pipeline from LS.DIT.
The interface is in English. Speech recognition and the default voice commands are Italian.

## Use

1. Download `DIT.tafono-windows-amd64` from the last successful [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), then extract the entire archive into a writable folder.
2. Run `DIT.tafono.exe`. Click the microphone to start or stop, or press and hold **Ctrl**, then **Win**. Releasing either key ends the session, even if it was started with a click. In compact mode, a small overlay shows microphone activity and the latest two lines without taking keyboard focus.
3. When you finish, DIT.tafono inserts the final text into the original application if the destination can still receive input. The text is also available in **Clipboard**.
4. Expand the window to see the latest paragraph. Open **Clipboard** to copy, delete or clear captured entries. Each dictation or explicit paragraph becomes a separate entry.
5. Under **Settings**, choose a language and click **Download** next to a model to download and activate it. Use **Cancel** to stop preparation or **Use** to activate an already cached model. Pro models require a Kroko Pro key, which can be entered in Settings.

On a fresh installation DIT.tafono downloads Italian Community 64-L on startup. On later launches it loads the last active model from the local cache. The same loopback Kroko server runs both model families, and the active model stays loaded between dictations.

| Path | Contents |
| --- | --- |
| `config/` | Portable preferences, voice commands, Kroko settings and optional Pro key |
| `models/` | Original model archives downloaded on demand |
| `kroko-pro/` | Shared loopback Kroko server and its runtime DLLs |
| `licenses/` | Model attribution |

Earlier Community builds cached extracted files. This version downloads the original archive once for the shared server. It can reuse the Italian Pro archive from earlier versions. Windows WebView2 Runtime is required.

## Build

Use Go 1.26 on Windows x64. The [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml) generates the icon resources from `winres/` and verifies the checksum of the bundled Pro runtime.

```powershell
go mod download
go install github.com/tc-hib/go-winres@v0.3.3
& "$(go env GOPATH)\bin\go-winres.exe" make --arch amd64
go build -mod=mod -tags production -trimpath -ldflags="-s -w -H=windowsgui" -o DIT.tafono.exe .
```
