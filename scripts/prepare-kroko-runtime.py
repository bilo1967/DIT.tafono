"""Prepare the pinned upstream toolchain and the configure-only entry point."""

import sys
from pathlib import Path


def replace_once(text, old, new):
    if text.count(old) != 1:
        raise ValueError(f"Unexpected upstream Kroko source around {old!r}")
    return text.replace(old, new, 1)


def remove_section(text, start, end):
    opening = text.index(start)
    closing = text.index(end, opening)
    return text[:opening] + text[closing:]


source, output = map(Path, sys.argv[1:])
output.mkdir(parents=True, exist_ok=True)

dockerfile = (source / "Dockerfile.windows").read_text(encoding="utf-8")
dockerfile = replace_once(dockerfile, "ARG XWIN_VERSION=0.6.5", "ARG XWIN_VERSION=0.10.0")
start = dockerfile.index("    nsis " + "\\")
end = dockerfile.index("\n\n# Modern CMake", start)
dockerfile = (
    dockerfile[:start]
    + "    python3 " + "\\" + "\n && rm -rf /var/lib/apt/lists/*"
    + dockerfile[end:]
)
dockerfile = replace_once(
    dockerfile,
    "for v in 3_6_2 3_6_1 3_5_4 3_5_3",
    "for v in 3_6_5",
)
checksum = "002aa8442484cadb4e78841e67671f91a1eda78a63cf0837221dd33b726edff0"
dockerfile = replace_once(
    dockerfile,
    " && msiextract",
    f' && echo "{checksum}  openssl.msi" | sha256sum -c - ' + "\\" + "\n && msiextract",
)
dockerfile = remove_section(dockerfile, "# Cache Microsoft's VC++", "ENV XWIN_DIR")
dockerfile = remove_section(dockerfile, "# Windows CPython target", "# Sherpa-onnx's cmake/show-info")
dockerfile = dockerfile[:dockerfile.index("COPY in_windows_container.sh")]
(output / "Dockerfile").write_bytes(dockerfile.encode("utf-8"))

script = (source / "in_windows_container.sh").read_text(encoding="utf-8")
script = script[:script.index("# Build only the online websocket server target")]
script = replace_once(script, 'INSTALL_DIR=/out', 'INSTALL_DIR="$BUILD_DIR/install"')
script = replace_once(script, 'rm -rf "$BUILD_DIR"\n', "")
script = replace_once(script, 'find "$INSTALL_DIR" -mindepth 1 -maxdepth 1 -exec rm -rf {} +\n', "")
script = replace_once(script, "OPENFST_DIR=/tmp/openfst-prepatched", 'OPENFST_DIR="$BUILD_DIR/openfst-prepatched"')
(output / "configure.sh").write_bytes(script.encode("utf-8"))
