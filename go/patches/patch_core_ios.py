"""iOS-only edits of RawlineCore/mobile (run by scripts/prepare_core_ios.sh after the darwin files are copied).

UnderNetworkExtension: the Android wrapper answers false. On iOS it must be true: sing-box then
- runs the oom-killer service in Network Extension mode (DISPATCH_MEMORYPRESSURE + the 50 MB budget),
  closing connections under pressure instead of letting jetsam kill the extension;
- picks the utun MTU 4064 when the config leaves it unset (larger MTUs are much slower in an NE);
- uses the NE flavour of the default interface monitor.
"""
import sys
from pathlib import Path


def replace_once(path: Path, before: str, after: str):
    text = path.read_text(encoding="utf-8")
    if text.count(before) != 1:
        raise ValueError(f"Pinned core changed; review {path.name}: {before!r}")
    path.write_text(text.replace(before, after), encoding="utf-8", newline="\n")


def patch(core: Path):
    service = core / "mobile" / "service.go"
    replace_once(service,
                 "func (w *platformInterfaceWrapper) UnderNetworkExtension() bool {\n\treturn false\n}",
                 "func (w *platformInterfaceWrapper) UnderNetworkExtension() bool {\n\treturn runtime.GOOS == \"ios\"\n}")
    text = service.read_text(encoding="utf-8")
    if '\t"runtime"\n' not in text:
        replace_once(service, "import (\n", "import (\n\t\"runtime\"\n")


if __name__ == "__main__":
    patch(Path(sys.argv[1]))
