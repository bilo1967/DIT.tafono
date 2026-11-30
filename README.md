# DIT.tafono

Portable Windows x64 dictation using the local Kroko pipeline from LS.DIT.
The interface is in English. Speech recognition and the default voice commands are Italian.

## Use

1. Download `DIT.tafono-windows-amd64` from the last successful [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), then extract the entire archive into a writable folder.
2. Run `DIT.tafono.exe`. Click the microphone to start or stop, or press and hold **Ctrl**, then **Win**. Releasing either key ends a push-to-talk session.
3. Expand the window to see the latest paragraph. Open **Clipboard** to copy, delete or clear captured entries. Each dictation or explicit paragraph becomes a separate entry.
4. Choose the microphone and the recognition model under **Settings**. Community 64-L is the default. Choose Pro 32-L and save a Kroko Pro key to use the local Pro server.

The selected model downloads when first used and is cached in `models/`.
The initial download can take some time. The microphone and local model show their progress on the bar.

| Path | Contents |
| --- | --- |
| `config/` | Portable preferences, voice commands, Kroko settings and optional Pro key |
| `models/` | Models downloaded on demand |
| `*.dll` beside the executable | Sherpa/ONNX Runtime for Community models |
| `kroko-pro/` | Loopback-only Kroko Pro server and its matching DLLs |
| `licenses/` | Model attribution |

The Community and Pro runtimes ship with separate ONNX Runtime builds. Keep each set of DLLs next to the executable that loads it. The application uses the Windows WebView2 Runtime.

## Build

Use Go 1.26 and a Windows x64 C compiler. The [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml) stages the Sherpa DLLs, generates the icon resources from `winres/` and verifies the checksum of the bundled Pro runtime.

```powershell
go mod download
go install github.com/tc-hib/go-winres@v0.3.3
& "$(go env GOPATH)\bin\go-winres.exe" make --arch amd64
go build -mod=mod -tags production -trimpath -ldflags="-s -w -H=windowsgui" -o DIT.tafono.exe .
```
