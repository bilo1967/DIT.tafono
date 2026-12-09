# DIT.tafono Portable

Portable Windows x64 dictation using the shared [dit-asrlib](https://github.com/bilo1967/dit-asrlib) backend also used by LS.DIT.
The interface is in English. Speech recognition and the default voice commands are Italian.

## Use

1. Download `DIT.tafono-windows-amd64` from the last successful [Windows workflow](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml) (Artifacts section) then extract the entire archive into a writable folder.
2. Run `DIT.tafono.exe`. Press and hold **Ctrl**, then **Win** for push-to-talk dictation. The non-activating floating preview shows the recognized text; nothing is sent to the target until release. The target is the external window selected at release, not at the start. If focus changes again before insertion, the text remains in **Clipboard**.
3. Alternatively, click the microphone. Partial and final results are inserted or revised in the original target in real time, without a floating preview. Clicking the microphone again finishes dictation. If the original target loses focus, further insertion stops for the current dictation; a brief notice appears on the next attempted insertion and recognition continues in Clipboard. No mouse hook, cursor-position detection, periodic focus polling or native window subclass is used. The compact window uses the original Wails activation behavior; the original external target may be restored once when click dictation starts. As in the console test, avoid moving the cursor or editing the same document while a revision is in progress, because the external text cannot be read back.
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

Open **Voice Commands**, then **Hot words**. Add one name, acronym or short phrase per row. The global bias ranges from 0.1 to 5 (default 1.5); each row may inherit it (empty), override it with a positive or negative value between -5 and 5, or use zero to disable the entry. Choose **Dynamic** (up to three valid tokenizations) or **Longest match** (greedy with dynamic fallback), as in LS.DIT.

**Save** reloads the active model after any dictation in progress. **Model status** shows the decoder's actual report, including rejected spellings, disabled entries and token sequences. A new list is saved in the LS.DIT-compatible `config/hotwords.json` format:

```json
{
  "boost": 1.5,
  "tokenization": "dynamic",
  "entries": [
    {"text": "Unione Ciechi"},
    {"text": "Cechi", "bias": -0.75},
    {"text": "cechi", "bias": 0}
  ]
}
```

The previous plain-text list is no longer used or imported. An old boost-only or text/boost JSON file starts with empty defaults; saving replaces it with the new format. The previous `hotwords-list.txt` can be removed.

The portable download contains no model weights. On first activation the app saves a `.vocabulary.json` file beside the model, including its SHA-256. It reads Community tables directly and asks the licensed runtime to export Pro tables after activation. Existing model archives are handled by the same path. The tables store token IDs. Original SentencePiece scores and merge rules are separate data. The shared library supplies one or up to three valid token sequences per entry to the decoder and reports which sequences the runtime has loaded.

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

## License

Copyright 2026 Gabriele Carioli, DIT - University of Bologna.
The original application code is licensed under the [Apache License 2.0](LICENSE).
See [NOTICE](NOTICE) for attribution and [licenses/](licenses/) for third-party notices. Kroko runtime and models remain subject to their own terms.
