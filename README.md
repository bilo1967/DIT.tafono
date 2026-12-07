# DIT.tafono Portable

Portable Windows x64 dictation using the shared [dit-asrlib](https://github.com/bilo1967/dit-asrlib) backend also used by LS.DIT.
The interface is in English. Speech recognition and the default voice commands are Italian.

## Use

1. Download `DIT.tafono-windows-amd64` from the last successful [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), then extract the entire archive into a writable folder.
2. Run `DIT.tafono.exe`. Click the microphone to start or stop, or press and hold **Ctrl**, then **Win**. Releasing either key ends the session, even if it was started with a click. In compact mode, a small overlay shows microphone activity and the latest two lines without taking keyboard focus.
3. When you finish, DIT.tafono Portable inserts the final text into the original application if the destination can still receive input. The text is also available in **Clipboard**.
4. Expand the window to see the latest paragraph. Open **Clipboard** to copy, delete or clear captured entries. Each dictation or explicit paragraph becomes a separate entry.
5. Under **Settings**, choose a language and click **Download** next to a model to download and activate it. Use **Cancel** to stop preparation or **Use** to activate an already cached model. Pro models require a Kroko Pro key, which can be entered in Settings.

On a fresh installation DIT.tafono Portable downloads Italian Community 64-L on startup. On later launches it loads the last active model from the local cache. The same loopback Kroko server runs both model families, and the active model stays loaded between dictations.

To adjust all microphone activity meters, close the app, edit `"meterGain": 4` in `config/preferences.json`, then reopen it. Use a positive number. Higher values make quiet speech more visible. The setting affects the display only.

| Path | Contents |
| --- | --- |
| `config/` | Portable preferences, voice commands, hot words, Kroko settings and optional Pro key |
| `models/` | Model archives downloaded on first use and per-model vocabulary caches |
| `kroko-pro/` | Shared loopback Kroko server and its runtime DLLs |
| `licenses/` | Model attribution |

Earlier Community builds cached extracted files. This version downloads the original archive once for the shared server. It can reuse the Italian Pro archive from earlier versions. Windows WebView2 Runtime is required.

If the local Kroko server cannot start because the Visual C++ runtime is missing, install the [Microsoft Visual C++ Redistributable (x64)](https://aka.ms/vc14/vc_redist.x64.exe), then restart DIT.tafono Portable. Windows uses an existing compatible installation when available.

## Hot words

Open **Voice Commands**, then **Hot words**. Enter one name, acronym or short phrase per line, for example:

```text
Gabriele Carioli
Università di Bologna
DIT
```

Adjust the **Bias** slider to apply the same recognition preference to the whole list. The default is **1.5**; higher values give the listed words more weight. **Save** reloads the active model after any dictation in progress and applies the saved list when switching models. Reopen **Model status** to check the active model, accepted entries, token sequences, and rejected spellings.

The editable list is saved as plain UTF-8 text in `config/hotwords-list.txt`, with one entry per line. The global bias is saved separately in `config/hotwords.json`. Earlier lists stored in that JSON file are migrated automatically; their phrases are kept and their individual weight suffixes are removed. A text list already present takes precedence. You can also edit the text file while the app is closed.

When a model starts, the app converts the list using that model's vocabulary, creates a temporary `hotwords.txt` containing only token sequences, and passes the slider value as `--hotwords-score`. The generated file is separate from the editable list. Clearing and saving the list turns off the editor's hot words.

The portable download contains no model weights. On first activation the app saves a `.vocabulary.json` file beside the model, including its SHA-256. It reads Community tables directly and asks the licensed runtime to export Pro tables after activation. Existing model archives are handled by the same path. The tables store token IDs. Original SentencePiece scores and merge rules are separate data. The app supplies up to three valid token sequences per entry to the decoder and reports which sequences the runtime has loaded.

## Extra Kroko parameters

Optional runtime settings now belong in `config/parameters.json`, as in LS.DIT. See the [shared library documentation](https://github.com/bilo1967/dit-asrlib/blob/main/docs/implementazione-kroko.md#parametri-del-runtime). Decoder and hotword options are managed by the library; old manual overrides in `kroko-pro/parameters.json` are no longer used. Changes take effect when the model is next opened.

## Go source layout

- `cmd/dit-tafono/` contains the executable entry points.
- `internal/desktop/` contains the Wails desktop application and Windows-specific input, dialog and overlay code.
- `internal/kroko/` contains only the application-specific model selection and resident lifecycle; the catalog, downloads, vocabulary, hotwords and recognition protocol live in dit-asrlib.
- `internal/config/` contains portable settings and voice commands.
- `frontend/` contains the embedded interface.

## Build

Run the following from the repository root in PowerShell 7 on Windows x64 with Go 1.26.

```powershell
./scripts/build-windows.ps1 -BuildNumber 0
```

The [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml) passes its run number to the same build script. The number appears in Settings and in the Windows version resource. The executable is written to `dist/DIT.tafono.exe`.

The Windows app build downloads the [versioned Kroko hot words runtime](https://github.com/bilo1967/dit-asrlib/releases/tag/kroko-pro-1.12.9-hotwords-724f9d99a9f6) and verifies its pinned SHA-256. It also checks that the packaged server supports token export and confirmation of loaded hot words. To use another compatible prebuilt runtime, set both repository variables `KROKO_WINDOWS_RUNTIME_URL` and `KROKO_WINDOWS_RUNTIME_SHA256` to its archive URL and digest. The Go build does not compile Kroko.

Native Kroko compilation, patches and runtime publication are maintained centrally in [dit-asrlib](https://github.com/bilo1967/dit-asrlib). The previous DIT.tafono runtime release remains available for older builds.
