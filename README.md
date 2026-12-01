# DIT.tafono Portable

Portable Windows x64 dictation using the local Kroko pipeline from LS.DIT.
The interface is in English. Speech recognition and the default voice commands are Italian.

## Use

1. Download `DIT.tafono-windows-amd64` from the last successful [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), then extract the entire archive into a writable folder.
2. Run `DIT.tafono.exe`. Click the microphone to start or stop, or press and hold **Ctrl**, then **Win**. Releasing either key ends the session, even if it was started with a click. In compact mode, a small overlay shows microphone activity and the latest two lines without taking keyboard focus.
3. When you finish, DIT.tafono Portable inserts the final text into the original application if the destination can still receive input. The text is also available in **Clipboard**.
4. Expand the window to see the latest paragraph. Open **Clipboard** to copy, delete or clear captured entries. Each dictation or explicit paragraph becomes a separate entry.
5. Under **Settings**, choose a language and click **Download** next to a model to download and activate it. Use **Cancel** to stop preparation or **Use** to activate an already cached model. Pro models require a Kroko Pro key, which can be entered in Settings.

On a fresh installation DIT.tafono Portable downloads Italian Community 64-L on startup. On later launches it loads the last active model from the local cache. The same loopback Kroko server runs both model families, and the active model stays loaded between dictations.

To adjust all microphone activity meters, close the app, edit `"meterGain": 4` in `config/preferences.json`, then reopen it. Use a positive number. Higher values make quiet speech more visible. The setting affects the display only.

### Experimental hot words

Open **Voice Commands**, then **Hot words**. Enter one phrase per line and optionally append a boost, such as `Università di Bologna :2.5`. Lines without a boost use **Default boost**. **Save** stores the list in `config/hotwords.json`.

For a BPE model, place its matching SentencePiece vocabulary next to the model, with the same base filename and the suffix `.bpe.vocab`. For example, use `models/Kroko-IT-Community-64-L-Streaming-001.bpe.vocab` for the default Italian model. Sherpa documents how to export the vocabulary when you have the matching `bpe.model`. The portable package does not provide these vocabularies. [Sherpa hot words documentation](https://k2-fsa.github.io/sherpa/onnx/hotwords/index.html)

The next model load picks up the changes. Restart the app to reload the current model. If the list is empty or the active model has no matching vocabulary file, Kroko uses its standard decoding settings.

| Path | Contents |
| --- | --- |
| `config/` | Portable preferences, voice commands, Kroko settings and optional Pro key |
| `models/` | Original model archives downloaded on demand |
| `kroko-pro/` | Shared loopback Kroko server and its runtime DLLs |
| `licenses/` | Model attribution |

Earlier Community builds cached extracted files. This version downloads the original archive once for the shared server. It can reuse the Italian Pro archive from earlier versions. Windows WebView2 Runtime is required.

If the local Kroko server cannot start because the Visual C++ runtime is missing, install the [Microsoft Visual C++ Redistributable (x64)](https://aka.ms/vc14/vc_redist.x64.exe), then restart DIT.tafono Portable. Windows uses an existing compatible installation when available.

## Go source layout

- `cmd/dit-tafono/` contains the executable entry points.
- `internal/desktop/` contains the Wails desktop application and Windows-specific input, dialog and overlay code.
- `internal/kroko/` contains model management, the resident server and the recognition protocol.
- `internal/config/` contains portable settings and voice commands.
- `frontend/` contains the embedded interface.

## Build

Run the following from the repository root in PowerShell 7 on Windows x64 with Go 1.26.

```powershell
./scripts/build-windows.ps1 -BuildNumber 0
```

The [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml) passes its run number to the same build script. The number appears in Settings and in the Windows version resource. The executable is written to `dist/DIT.tafono.exe`.
