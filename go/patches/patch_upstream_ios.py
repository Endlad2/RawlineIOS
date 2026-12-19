"""Link the transports RawlineMobile builds from an upstream checkout plus its own client
(carriers/<name>/*.go placed under the upstream's cmd/, see RawlineMobile scripts/build_olcrtc.sh and
build_dns_engines.sh) into RawlineCore as in-process packages (carrierpatch.py has the steps).

usage: patch_upstream_ios.py <name> <upstream checkout> <RawlineIOS third_party/rawlinemobile/carriers> <RawlineCore dir>

The upstream module moves to RawlineCore/carriers/<name> whole (its internal/ packages stay importable),
the Rawline client becomes RawlineCore/carriers/<name>/<client dir> with Run(args, stdin, stdout).
Prints the go.mod files whose requirements merge_gomod.py must add.
"""
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import carrierpatch  # noqa: E402


def olcrtc_hook(stage: Path, client: Path):
    subprocess.run([sys.executable, str(client / "patch" / "hook.py"), str(stage)], check=True)


def openfluxkey_overlay(stage: Path, client: Path):
    for f in (client / "bridge").glob("*.go"):
        shutil.copyfile(f, stage / "bridge" / f.name)
    app_captcha(stage, client)


def app_captcha(stage: Path, client: Path):
    """The provider's captcha goes to the app as on Android (CAPTCHA_SOLVE|cookies|<page>| on stdout,
    CAPTCHA_RESULT| back): captcha_android.go serves iOS too."""
    for f in stage.rglob("captcha_android.go"):
        s = f.read_text(encoding="utf-8")
        assert s.startswith("//go:build android\n"), f
        # A _android.go name is itself a GOOS constraint; Linux keeps it for the CI checks.
        (f.parent / "captcha_app.go").write_text(
            s.replace("//go:build android\n", "//go:build !windows && (!darwin || ios)\n", 1), encoding="utf-8", newline="\n")
        f.unlink()


def mrtt_hook(stage: Path, client: Path):
    """Rawline's own MRTT launch (-config, in-process IPv4 stack behind loopback SOCKS5, bound account TURN):
    script/prepare_mrtt.py of the Rawline commit RawlineMobile's scripts/build_mrtt.sh pins, whose checkout
    RLIOS_MRTT_RAWLINE names."""
    import os
    rawline = Path(os.environ["RLIOS_MRTT_RAWLINE"])
    subprocess.run([sys.executable, str(rawline / "script" / "prepare_mrtt.py"), str(stage)], check=True)


# name: (module renames, client dir, hook, go.mod files relative to the checkout)
TRANSPORTS = {
    "olcrtc": ({"github.com/openlibrecommunity/olcrtc": "RawlineCore/carriers/olcrtc"},
               "cmd/rawline-olcrtc", olcrtc_hook, ["go.mod"]),
    # OpenFlux's mobile module replaces the parent module with the checkout itself (replace => ..).
    "openflux": ({"github.com/p1neappleXpress/OpenFlux": "RawlineCore/carriers/openflux",
                  "openflux-mobile": "RawlineCore/carriers/openflux/mobile"},
                 "mobile/cmd/rawline-openflux", app_captcha, ["go.mod", "mobile/go.mod"]),
    "openfluxkey": ({"github.com/p1neappleXpress/OpenFlux": "RawlineCore/carriers/openfluxkey"},
                    "cmd/rawline-openfluxkey", openfluxkey_overlay, ["go.mod"]),
    # MRTT's go_client is the program itself (module mrtt-client, checkout go_client/).
    "mrtt": ({"mrtt-client": "RawlineCore/carriers/mrtt"}, "", mrtt_hook, ["go.mod"]),
    "cottendns": ({"cottendns-go": "RawlineCore/carriers/cottendns"}, "cmd/rawline-cottendns", None, ["go.mod"]),
    "soar": ({"github.com/getlantern/soar": "RawlineCore/carriers/soar"}, "cmd/rawline-soar", None, ["go.mod"]),
}

name, upstream, carriers, core = sys.argv[1], Path(sys.argv[2]), Path(sys.argv[3]), Path(sys.argv[4])
renames, client_dir, hook, mods = TRANSPORTS[name]
client = carriers / name
with tempfile.TemporaryDirectory() as tmp:
    stage = Path(tmp) / "src"
    shutil.copytree(upstream, stage, ignore=shutil.ignore_patterns(".git"))
    (stage / client_dir).mkdir(parents=True, exist_ok=True)
    for f in client.glob("*.go"):
        shutil.copyfile(f, stage / client_dir / f.name)
    if hook:
        hook(stage, client)
    carrierpatch.copy_tree(stage, core / "carriers" / name, name, renames, prog_dir=client_dir)
    # The go.mod files as the hooks left them (a hook may add requirements), for merge_gomod.py.
    kept = core / "carriers" / ".gomod" / name
    shutil.rmtree(kept, ignore_errors=True)
    for i, m in enumerate(mods):
        (kept / str(i)).mkdir(parents=True)
        shutil.copyfile(stage / m, kept / str(i) / "go.mod")
if name == "openflux":
    # OpenFlux's copy of pion/sctp (settable packet size, third_party/sctp/OPENFLUX_PATCH.md) replaces
    # pion/sctp for the whole iOS build: one build has one pion/sctp, and pion/webrtc must use the copy.
    shutil.rmtree(core / "carriers" / name / "third_party", ignore_errors=True)
    sctp = core / "carriers" / "openflux-sctp"
    shutil.rmtree(sctp, ignore_errors=True)
    shutil.copytree(upstream / "third_party" / "sctp", sctp, ignore=shutil.ignore_patterns("*_test.go", "testdata"))
    subprocess.run(["go", "mod", "edit", "-replace=github.com/pion/sctp=./carriers/openflux-sctp"], cwd=core, check=True)
carrierpatch.record_package(core, f"RawlineCore/carriers/{name}" + (f"/{client_dir}" if client_dir else ""))
for i, m in enumerate(mods):
    print((core / "carriers" / ".gomod" / name / str(i) / "go.mod").as_posix())
