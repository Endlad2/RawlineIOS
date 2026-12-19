"""Link FreeTurn (free-turn-proxy + RawlineMobile's carriers/freeturn client) into RawlineCore as the
in-process package RawlineCore/carriers/freeturn, with the patches the Android build applies
(RawlineMobile scripts/build_freeturn.sh): the lab account's token for VK, VK Teams TURN.

usage: patch_freeturn_ios.py <free-turn-proxy checkout> <RawlineIOS third_party/rawlinemobile/carriers> <RawlineCore dir>

free-turn-proxy's internal/ moves to RawlineCore/carriers/freeturn/internal (Go's internal rule lets
only that tree import it) and the Rawline client (package main) becomes the package root.
"""
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import carrierpatch  # noqa: E402

upstream, carriers, core = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
client = carriers / "freeturn"

with tempfile.TemporaryDirectory() as tmp:
    stage = Path(tmp)
    shutil.copytree(upstream / "internal", stage / "internal")
    for f in client.glob("*.go"):
        shutil.copyfile(f, stage / f.name)
    for sub, target in (("vkauth", "internal/provider/vk/internal/vkauth"), ("vk", "internal/provider/vk"),
                        ("session", "internal/session")):
        for f in (client / "patch" / sub).glob("*.go"):
            shutil.copyfile(f, stage / target / f.name)
    subprocess.run([sys.executable, str(client / "patch" / "session" / "hook.py"),
                    str(stage / "internal" / "session" / "provider.go")], check=True)
    carrierpatch.copy_tree(stage, core / "carriers" / "freeturn", "freeturn",
                           {"github.com/samosvalishe/free-turn-proxy": "RawlineCore/carriers/freeturn"})
carrierpatch.record_package(core, "RawlineCore/carriers/freeturn")
print("freeturn ->", core / "carriers" / "freeturn")
