"""Add a carrier's module requirements to RawlineCore's go.mod.

usage: merge_gomod.py <carrier go.mod> <RawlineCore dir>

RawlineCore's own requirements (as before the first merge, kept in go.mod.rlorig) never change, so
sing-box and Xray build exactly as on Android. A module only carriers need is required at the highest
version any of them pins, as Go's minimal version selection would pick for one build.
"""
import re
import shutil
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


def semver_key(v: str):
    v = v.split("+")[0].lstrip("v")
    main, _, pre = v.partition("-")
    nums = tuple(int(x) if x.isdigit() else 0 for x in main.split("."))
    # A release sorts after its pre-releases; pseudo-versions compare by their timestamp text.
    return nums, (1, "") if not pre else (0, pre)


orig = core / "go.mod.rlorig"
if not orig.exists():
    shutil.copyfile(core / "go.mod", orig)
core_own = requires(orig.read_text(encoding="utf-8"))
have = requires((core / "go.mod").read_text(encoding="utf-8"))
want = requires(carrier_mod.read_text(encoding="utf-8"))
changed = []
for mod, ver in sorted(want.items()):
    if mod in core_own or ver == "v0.0.0" or ver.startswith("v0.0.0-00010101000000"):
        # v0.0.0: a module the carrier's go.mod replaces with a local directory, which its patch
        # script already moved into RawlineCore.
        continue
    if mod not in have or semver_key(ver) > semver_key(have[mod]):
        changed.append(f"{mod}@{ver}")
for spec in changed:
    subprocess.run(["go", "mod", "edit", "-require=" + spec], cwd=core, check=True)
print(f"{carrier_mod.parent.name}: {len(changed)} modules added or raised")
