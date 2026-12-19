"""Shared steps that turn a native transport program (package main, a child process on Android) into a
package RawlineCore links into the iOS Network Extension, where child processes are not allowed and
every Go component shares one runtime. Used by patch_<transport>_ios.py.

The program keeps its command line and its stdin/stdout control lines; Run(args, stdin, stdout) in the
generated rlios_entry.go stands in for the process:
- package main -> package <name>; main() -> runMain(), run on a goroutine of its own.
- os.Exit and log.Fatal end that run instead of the process (the tunnel must survive): the caller gets
  an error, and the exiting goroutine stops (runtime.Goexit).
- os.Stdin / os.Stdout / os.Stderr and fmt.Print* -> the reader and writer given to Run.
- no signal handling: the extension has no SIGTERM to catch; STOP on stdin ends a run, as on Android.
- a fresh flag set for every run, so a program that defines its flags in main() runs again.
"""
import re
import shutil
from pathlib import Path


def drop_unused_imports(s: str) -> str:
    m = re.search(r"\nimport \(\n(.*?)\n\)", s, re.S)
    if not m:
        return s
    body = s[m.end():]
    lines = []
    for line in m.group(1).split("\n"):
        im = re.match(r'\s*(?:(\w+)\s+)?"([^"]+)"', line)
        if im and im.group(1) not in ("_", "."):
            name = im.group(1) or im.group(2).rsplit("/", 1)[-1]
            if re.match(r"v\d+$", name):
                name = im.group(2).rsplit("/", 2)[-2]
            name = re.sub(r"-go$", "", re.sub(r"^go-", "", name)).replace("-", "").replace(".", "")
            if not re.search(r"\b" + re.escape(name) + r"\.", body):
                continue
        lines.append(line)
    return s[:m.start()] + "\nimport (\n" + "\n".join(lines) + "\n)" + s[m.end():]


def program_file(s: str, pkg: str) -> str:
    """The package main rewrite for one file of the program's root directory."""
    s = re.sub(r"^package main$", "package " + pkg, s, count=1, flags=re.M)
    assert not re.search(r"^var\s+\w+\s*=\s*flag\.", s, re.M), "package-level flags: fresh flag sets would lose them"
    s = s.replace("\nfunc main() {", "\nfunc runMain() {")
    s = s.replace("os.Exit(", "rlExit(")
    s = s.replace("log.Fatalf(", "rlFatalf(").replace("log.Fatalln(", "rlFatal(").replace("log.Fatal(", "rlFatal(")
    s = re.sub(r"[ \t]*signal\.Notify\([^\n]*\n", "", s)
    s = s.replace("os.Stdin", "rlStdin").replace("os.Stdout", "rlStdout").replace("os.Stderr", "rlStdout")
    s = re.sub(r"\bfmt\.Print(f|ln)?\(", lambda m: "rlPrint" + (m.group(1) or "") + "(", s)
    return drop_unused_imports(s)


SKIP_DIRS = {".git", "testdata", "node_modules", "docs", "examples", "example"}


def is_main_package(text: str) -> bool:
    return re.search(r"^package main$", text, re.M) is not None


def copy_tree(src: Path, dst: Path, pkg: str, renames: dict, keep=lambda rel: True, edit=lambda rel, s: s,
              prog_dir: str = ""):
    """Copies src's Go packages (no tests) to dst. The program's directory prog_dir ("" = src itself)
    gets program_file and the Run entry; other package main directories (servers, tools) are left
    out. Every file gets the import renames (old module path -> new); edit(rel, text) runs last.
    Non-Go files are copied only next to a go:embed."""
    if dst.exists():
        shutil.rmtree(dst)
    dst.mkdir(parents=True)
    prog = Path(prog_dir) if prog_dir else Path(".")
    embed_dirs = set()
    sources = []
    for path in sorted(src.rglob("*")):
        rel = path.relative_to(src)
        if (not path.is_file() or SKIP_DIRS.intersection(rel.parts) or not keep(rel)
                or path.name in ("go.mod", "go.sum", "go.work", "go.work.sum")):
            continue
        sources.append((path, rel))
        if path.suffix == ".go" and "//go:embed" in path.read_text(encoding="utf-8", errors="replace"):
            embed_dirs.add(rel.parent)
    main_dirs = {rel.parent for path, rel in sources if path.suffix == ".go" and not path.name.endswith("_test.go")
                 and is_main_package(path.read_text(encoding="utf-8", errors="replace"))}
    for path, rel in sources:
        if rel.parent in main_dirs and rel.parent != prog:
            continue
        if path.suffix != ".go":
            if any(rel.parent == d or d in rel.parents for d in embed_dirs):
                (dst / rel).parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, dst / rel)
            continue
        # Tests, and Windows-only files (RawlineCore links transports for iOS, and CI checks them on Linux).
        if path.name.endswith("_test.go") or path.name.endswith("_windows.go"):
            continue
        s = path.read_text(encoding="utf-8")
        for old, new in renames.items():
            s = s.replace('"' + old + "/", '"' + new + "/").replace('"' + old + '"', '"' + new + '"')
        # One build has one pion/turn: FreeTurn's v5.1 speaks pion/transport/v5, so everyone does.
        s = s.replace('"github.com/pion/transport/v4', '"github.com/pion/transport/v5')
        if rel.parent == prog and is_main_package(s):
            s = program_file(s, pkg)
        s = edit(rel, s)
        out = dst / rel
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(s, encoding="utf-8", newline="\n")
    write_entry(dst / prog, pkg)


def record_package(core: Path, import_path: str):
    """Adds the program's import path to carriers/packages.txt (prepare_core_ios.sh lists their deps)."""
    f = core / "carriers" / "packages.txt"
    have = f.read_text(encoding="utf-8").split() if f.exists() else []
    if import_path not in have:
        have.append(import_path)
    f.write_text("\n".join(have) + "\n", encoding="utf-8", newline="\n")


def write_entry(dst: Path, pkg: str):
    (dst / "rlios_entry.go").write_text(ENTRY.replace("PKG", pkg), encoding="utf-8", newline="\n")


ENTRY = '''package PKG

// Generated by RawlineIOS go/patches/carrierpatch.py: the process boundary of the Android build.

import (
\t"flag"
\t"fmt"
\t"io"
\t"log"
\t"os"
\t"runtime"
\t"strings"
\t"sync"
)

var (
\trunMu    sync.Mutex
\trlStdin  io.Reader = strings.NewReader("")
\trlStdout          = &rlWriter{io.Discard}
\trlExitCh = make(chan int, 1)
)

// rlExit ends the run (Run returns) and the goroutine that asked for it, not the extension.
func rlExit(code int) {
\tselect {
\tcase rlExitCh <- code:
\tdefault:
\t}
\truntime.Goexit()
}

func rlFatal(v ...any) {
\tlog.Print(v...)
\trlExit(1)
}

func rlFatalf(format string, v ...any) {
\tlog.Printf(format, v...)
\trlExit(1)
}

// rlWriter stands in for os.Stdout / os.Stderr.
type rlWriter struct{ w io.Writer }

func (w *rlWriter) Write(p []byte) (int, error)       { return w.w.Write(p) }
func (w *rlWriter) WriteString(s string) (int, error) { return io.WriteString(w.w, s) }
func (w *rlWriter) Sync() error                       { return nil }

func rlPrint(a ...any) (int, error)                 { return fmt.Fprint(rlStdout, a...) }
func rlPrintf(format string, a ...any) (int, error) { return fmt.Fprintf(rlStdout, format, a...) }
func rlPrintln(a ...any) (int, error)               { return fmt.Fprintln(rlStdout, a...) }

// Run runs the program with its command line (without the program name) until it ends: control lines
// (STOP, ...) are read from stdin, its output and log lines go to stdout. One run at a time.
func Run(args []string, stdin io.Reader, stdout io.Writer) error {
\trunMu.Lock()
\tdefer runMu.Unlock()
\tif stdin == nil {
\t\tstdin = strings.NewReader("")
\t}
\tif stdout == nil {
\t\tstdout = io.Discard
\t}
\trlStdin, rlStdout = stdin, &rlWriter{stdout}
\tlog.SetOutput(stdout)
\tos.Args = append([]string{"PKG"}, args...)
\tflag.CommandLine = flag.NewFlagSet("PKG", flag.ContinueOnError)
\tflag.CommandLine.SetOutput(stdout)
\tselect {
\tcase <-rlExitCh:
\tdefault:
\t}
\tdone := make(chan error, 1)
\tgo func() {
\t\t// Also runs on runtime.Goexit from rlExit, whose code arrives on rlExitCh.
\t\tdefer func() {
\t\t\tif r := recover(); r != nil {
\t\t\t\tdone <- fmt.Errorf("PKG: %v", r)
\t\t\t\treturn
\t\t\t}
\t\t\tdone <- nil
\t\t}()
\t\trunMain()
\t}()
\tvar err error
\tselect {
\tcase err = <-done:
\t\tselect {
\t\tcase code := <-rlExitCh:
\t\t\tif code != 0 {
\t\t\t\terr = fmt.Errorf("PKG stopped with code %d", code)
\t\t\t}
\t\tdefault:
\t\t}
\tcase code := <-rlExitCh:
\t\tif code != 0 {
\t\t\terr = fmt.Errorf("PKG stopped with code %d", code)
\t\t}
\t}
\treturn err
}
'''


CAPTURED_CAPTCHA = '''package {pkg}

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

// Generated by RawlineIOS (go/patches/carrierpatch.py captured_captcha), after vk-turn-proxy-ios: when
// the user solves a VK captcha by hand, the app's web view keeps what VK's own page sent, the real
// device descriptor and browser_fp of this iPhone's WebKit with its User-Agent, in the working
// directory. The automatic solver's first attempt then presents that identity whole (Safari iOS TLS,
// that UA, no Client Hints, that device and browser_fp) instead of a generated desktop Chrome one,
// which VK's scoring marks as a bot far more often. Later attempts rotate as before. A captured
// profile that fails three times in a row rests until the app captures a new one.
const capturedCaptchaFile = "vk_profile_captured.json"

type capturedCaptchaProfile struct {{
	Device    string `json:"device"`
	BrowserFp string `json:"browser_fp"`
	UserAgent string `json:"user_agent"`
}}

var capturedCaptcha struct {{
	sync.Mutex
	failures int
	modTime  time.Time
}}

func loadCapturedCaptchaProfile() (*capturedCaptchaProfile, time.Time) {{
	info, err := os.Stat(capturedCaptchaFile)
	if err != nil {{
		return nil, time.Time{{}}
	}}
	data, err := os.ReadFile(capturedCaptchaFile)
	if err != nil {{
		return nil, time.Time{{}}
	}}
	var p capturedCaptchaProfile
	if json.Unmarshal(data, &p) != nil || strings.TrimSpace(p.Device) == "" ||
		strings.TrimSpace(p.BrowserFp) == "" || strings.TrimSpace(p.UserAgent) == "" {{
		return nil, time.Time{{}}
	}}
	return &p, info.ModTime()
}}

// useCapturedCaptchaIdentity switches the session to the captured identity; false keeps the solver's own.
func useCapturedCaptchaIdentity(s *captchaV2Session) bool {{
	p, modTime := loadCapturedCaptchaProfile()
	if p == nil {{
		return false
	}}
	capturedCaptcha.Lock()
	if !capturedCaptcha.modTime.Equal(modTime) {{
		capturedCaptcha.modTime, capturedCaptcha.failures = modTime, 0
	}}
	resting := capturedCaptcha.failures >= 3
	capturedCaptcha.Unlock()
	if resting {{
		return false
	}}
	options := []tlsclient.HttpClientOption{{
		tlsclient.WithTimeoutSeconds(20),
		tlsclient.WithClientProfile(profiles.Safari_IOS_26_0),
	}}
	if jar, ok := s.client.GetCookieJar().(tlsclient.CookieJar); ok && jar != nil {{
		options = append(options, tlsclient.WithCookieJar(jar))
	}}
	client, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(), options...)
	if err != nil {{
		return false
	}}
	s.client = client
	s.profile = Profile{{UserAgent: p.UserAgent}}
	s.savedProfile = &SavedProfile{{Profile: s.profile, DeviceJSON: p.Device, BrowserFp: p.BrowserFp}}
{varied}	log.Printf("[КАПЧА] v2: отпечаток браузера этого iPhone из ручной капчи")
	return true
}}

func capturedCaptchaResult(used, solved bool) {{
	if !used {{
		return
	}}
	capturedCaptcha.Lock()
	defer capturedCaptcha.Unlock()
	if solved {{
		capturedCaptcha.failures = 0
	}} else {{
		capturedCaptcha.failures++
	}}
}}
'''


def captured_captcha(directory: Path, pkg: str):
    """The captured browser identity for the automatic VK captcha solver (CAPTURED_CAPTCHA)."""
    path = directory / "captcha_v2.go"
    s = path.read_text(encoding="utf-8")
    rotating = "\t\trotateCaptchaV2Identity(s, savedProfile)\n\t\ttoken, solveErr := s.solveOnce(captchaErr)\n"
    plain = "\tfor attempt := 1; attempt <= maxAttempts; attempt++ {\n\t\ttoken, solveErr := s.solveOnce(captchaErr)\n"
    if rotating in s:
        assert s.count(rotating) == 1, "captcha_v2.go attempt loop changed"
        s = s.replace(rotating, "\t\tusedCaptured := attempt == 1 && useCapturedCaptchaIdentity(s)\n"
                                "\t\tif !usedCaptured {\n\t\t\ts.client = client\n\t\t\trotateCaptchaV2Identity(s, savedProfile)\n\t\t}\n"
                                "\t\ttoken, solveErr := s.solveOnce(captchaErr)\n"
                                "\t\tcapturedCaptchaResult(usedCaptured, solveErr == nil)\n")
        varied = "\ts.variedDeviceJSON = p.Device\n"
    else:
        assert s.count(plain) == 1, "captcha_v2.go attempt loop changed"
        s = s.replace(plain, "\tfor attempt := 1; attempt <= maxAttempts; attempt++ {\n"
                             "\t\tusedCaptured := attempt == 1 && useCapturedCaptchaIdentity(s)\n"
                             "\t\tif !usedCaptured {\n\t\t\ts.client, s.profile, s.savedProfile = client, profile, savedProfile\n\t\t}\n"
                             "\t\ttoken, solveErr := s.solveOnce(captchaErr)\n"
                             "\t\tcapturedCaptchaResult(usedCaptured, solveErr == nil)\n")
        varied = ""
    # Safari sends no Client Hints: leave the headers out for a profile without them.
    hints = ('\treq.Header.Set("sec-ch-ua", profile.SecChUa)\n\treq.Header.Set("sec-ch-ua-mobile", profile.SecChUaMobile)\n'
             '\treq.Header.Set("sec-ch-ua-platform", profile.SecChUaPlatform)\n')
    if hints in s:
        s = s.replace(hints, "\tif profile.SecChUa != \"\" {\n" + "".join("\t" + l + "\n" for l in hints.splitlines()) + "\t}\n")
    path.write_text(s, encoding="utf-8", newline="\n")
    (directory / "captcha_captured.go").write_text(CAPTURED_CAPTCHA.format(pkg=pkg, varied=varied),
                                                   encoding="utf-8", newline="\n")
