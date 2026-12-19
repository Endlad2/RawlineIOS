"""Add a carrier's module requirements to RawlineCore's go.mod.

usage: merge_gomod.py <carrier go.mod> <RawlineCore dir>

Modules RawlineCore does not require yet are added at the carrier's pinned versions; modules it
already requires keep RawlineCore's version, so sing-box and Xray build exactly as on Android.
`go mod tidy` afterwards fills go.sum and drops what the iOS build does not import.
"""
import re
import subprocess
import sys
from pathlib import Path

carrier_mod, core = Path(sys.argv[1]), Path(sys.argv[2])


def requires(text: str) -> dict:
    out = {}
    for block in re.findall(r"^require \((.*?)^\)", text, re.S | re.M):
        for line in block.splitlines():
            m = re.match(r"\s*(\S+)\s+(v\S+)", line)
            if m:
                out[m.group(1)] = m.group(2)
    for m in re.finditer(r"^require (\S+) (v\S+)", text, re.M):
        out[m.group(1)] = m.group(2)
    return out


have = requires((core / "go.mod").read_text(encoding="utf-8"))
want = requires(carrier_mod.read_text(encoding="utf-8"))
added = [f"{mod}@{ver}" for mod, ver in sorted(want.items()) if mod not in have]
for spec in added:
    subprocess.run(["go", "mod", "edit", "-require=" + spec], cwd=core, check=True)
print(f"{carrier_mod.parent.name}: {len(added)} modules added, {len(want) - len(added)} kept at RawlineCore's versions")
