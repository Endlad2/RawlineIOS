"""Link RawlineMobile's Go carriers (third_party/rawlinemobile/carriers) into RawlineCore as in-process
packages RawlineCore/carriers/<name> (carrierpatch.py has the steps). Carriers that need an upstream
checkout (FreeTurn, olcRTC, ...) have their own scripts.

usage: patch_carriers_ios.py <RawlineIOS third_party/rawlinemobile/carriers> <RawlineCore dir>
"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import carrierpatch  # noqa: E402

src, core = Path(sys.argv[1]), Path(sys.argv[2])

# name -> the module path its own go.mod declares (its packages import each other through it).
SELF_CONTAINED = {"sstp": "swiftsstp"}

for name, module in SELF_CONTAINED.items():
    carrierpatch.copy_tree(src / name, core / "carriers" / name, name, {module: "RawlineCore/carriers/" + name})
    carrierpatch.record_package(core, "RawlineCore/carriers/" + name)
    print(name, "->", core / "carriers" / name)
