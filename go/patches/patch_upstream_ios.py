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


def wdttplus_hook(stage: Path, client: Path):
    """RawlineMobile's scripts/prepare_mobile_carrier_socks.py wdttplus (the SOCKS UDP association bound to the
    port reserved before authentication, adaptive netstack windows) with its netstack_tuning.go overlay."""
    import importlib.util
    vendored = Path(__file__).resolve().parents[2] / "third_party" / "rawlinemobile" / "wdttplus"
    spec = importlib.util.spec_from_file_location("prepare_mobile_carrier_socks", vendored / "prepare_mobile_carrier_socks.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.prepare("wdttplus", stage)
    shutil.copyfile(vendored / "netstack_tuning.go", stage / "netstack_tuning.go")
    # go_client replaces wdtt.local/pathprobe with the checkout's ../pathprobe: it comes along as a subpackage.
    shutil.copytree(upstream.parent / "pathprobe", stage / "pathprobe", ignore=shutil.ignore_patterns("*_test.go"))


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
    # WDTT Plus's go_client is the program itself (module wg-turn-client, checkout go_client/).
    "wdttplus": ({"wg-turn-client": "RawlineCore/carriers/wdttplus",
                  "wdtt.local/pathprobe": "RawlineCore/carriers/wdttplus/pathprobe"}, "", wdttplus_hook, ["go.mod"]),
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
if name == "wdttplus":
    # WDTT Plus's MASQUE path uses connect-ip-go, written for quic-go 0.59/0.60; CottenDNS needs quic-go 0.63,
    # whose http3 replaced ParseCapsule with CapsuleParser. One build has one quic-go: a patched copy of
    # connect-ip-go (same revision) follows the newer API.
    import json
    want = next(line.split()[1] for line in (upstream / "go.mod").read_text(encoding="utf-8").splitlines()
                if line.strip().startswith("github.com/Diniboy1123/connect-ip-go "))
    info = json.loads(subprocess.run(["go", "mod", "download", "-json", "github.com/Diniboy1123/connect-ip-go@" + want],
                                     cwd=core, check=True, capture_output=True, text=True).stdout)
    copy = core / "carriers" / "wdttplus-connectip"
    import os
    import stat
    shutil.rmtree(copy, onerror=lambda f, p, _: (os.chmod(p, stat.S_IWRITE), f(p)) if os.path.exists(p) else None)
    shutil.copytree(info["Dir"], copy, ignore=shutil.ignore_patterns("*_test.go", "testdata", ".github"))
    for f in copy.rglob("*"):
        f.chmod(0o644 if f.is_file() else 0o755)
    conn = copy / "conn.go"
    text = conn.read_text(encoding="utf-8")
    old_reader, old_parse = "\tr := quicvarint.NewReader(c.str)\n", "\t\tt, cr, err := http3.ParseCapsule(r)\n"
    assert text.count(old_reader) == 1 and text.count(old_parse) == 1, "connect-ip-go readFromStream changed"
    text = text.replace(old_reader, "\tparser := http3.NewCapsuleParser(c.str)\n\tvar previous *http3.CapsuleReader\n")
    text = text.replace(old_parse, "\t\tif previous != nil {\n\t\t\tif err := previous.Discard(); err != nil {\n\t\t\t\treturn err\n"
                        "\t\t\t}\n\t\t}\n\t\tt, cr, err := parser.Next()\n\t\tprevious = &cr\n")
    if text.count("quicvarint.") == 0:
        text = text.replace('\t"github.com/quic-go/quic-go/quicvarint"\n', "")
    conn.write_text(text, encoding="utf-8", newline="\n")
    subprocess.run(["go", "mod", "edit", "-replace=github.com/Diniboy1123/connect-ip-go=./carriers/wdttplus-connectip"],
                   cwd=core, check=True)
carrierpatch.record_package(core, f"RawlineCore/carriers/{name}" + (f"/{client_dir}" if client_dir else ""))
for i, m in enumerate(mods):
    print((core / "carriers" / ".gomod" / name / str(i) / "go.mod").as_posix())
