"""Packs a hub that runs on the computer of its owner: Python, PostgreSQL, the hub with its panel and keeper.py, for the
system it is started on. Nothing has to be installed there.

    python deploy/computer/pack.py 0.36.0 dist     # needs uv and a built frontend/dist

The app loads the file when a person chooses to keep the hub on their computer, see app/core/athome."""

import hashlib
import io
import os
import platform
import shutil
import subprocess
import sys
import tarfile
import urllib.request
import zipfile
from pathlib import Path

from compression import zstd

ROOT = Path(__file__).resolve().parents[2]
PYTHON = "3.15"
# The data of one major version cannot be read by another, so this stays 17 until the hub knows how to move them.
POSTGRES = "17.12.0"
POSTGRES_FILES = {  # built by zonky.io out of the official sources and binaries, for macOS 12+ and glibc 2.25+
    "windows-amd64": ("windows-amd64", "bebadbe868ed53adb1c12033a381e41005915205ea9fedaa2349f5467fa7016b"),
    "darwin-amd64": ("darwin-amd64", "aa639f96ffc1358a6191364835d93a8739289cee01d95ff1eab54ffe365625a8"),
    "darwin-arm64": ("darwin-arm64v8", "31fcf0b329fa909e050c1bc615bdb0fd6180add1043c2612f5acd5a086449c0b"),
    "linux-amd64": ("linux-amd64", "7a8951dc117490f2d4161600836c8b1055306aff86e0a472aad55457651e5cbd"),
    "linux-arm64": ("linux-arm64v8", "b1b880df7027b711852b6fb64d8ceb4d149e1d02bc5fc7665b6af881c64d0fdc"),
}
# the oldest systems of the app: Ubuntu 22.04 and macOS 12
WHEELS = {
    "windows-amd64": "x86_64-pc-windows-msvc",
    "darwin-amd64": "x86_64-apple-darwin",
    "darwin-arm64": "aarch64-apple-darwin",
    "linux-amd64": "x86_64-manylinux_2_31",
    "linux-arm64": "aarch64-manylinux_2_31",
}
BUILT_HERE = {"darwin-amd64": ("cbor2", "cryptography")}  # nobody publishes these for a Mac with Intel any more
NOT_NEEDED = {
    "windows": ["tcl", "include", "libs", "Scripts", "DLLs/_tkinter*", "DLLs/tcl*", "DLLs/tk*"],
    "unix": [
        "include", "share", "bin/*config*", "bin/idle*", "bin/pip*", "bin/pydoc*", "lib/pkgconfig", "lib/tcl*",
        "lib/tk*", "lib/itcl*", "lib/thread*", "lib/libtcl*", "lib/libtk*",
    ],
    "library": [
        "idlelib", "tkinter", "turtledemo", "turtle.py", "test", "ensurepip", "pydoc_data", "config-*",
        "lib-dynload/_tkinter*", "site-packages/pip*", "EXTERNALLY-MANAGED",
    ],
    "postgres": [
        "include", "doc", "lib/*.a", "lib/*.lib", "lib/pkgconfig", "lib/llvmjit*", "lib/*/llvmjit*", "lib/bitcode",
        "lib/*/bitcode", "lib/libLLVM*", "lib/*/pgxs", "lib/pgxs", "bin/wx*", "bin/testplug*", "bin/libcurl*",
        "bin/libecpg*", "lib/libecpg*", "share/locale", "share/*/locale", "share/doc", "share/man",
    ],
}  # fmt: skip


def run(*words: object, **more: object) -> str:
    return subprocess.run([str(word) for word in words], check=True, stdout=subprocess.PIPE, text=True, **more).stdout


def drop(folder: Path, names: list[str]) -> None:
    for name in names:
        for path in folder.glob(name):
            shutil.rmtree(path) if path.is_dir() and not path.is_symlink() else path.unlink()


def system() -> str:
    here = {"win32": "windows"}.get(sys.platform, sys.platform)
    return f"{here}-{'arm64' if platform.machine().lower() in ('arm64', 'aarch64') else 'amd64'}"


def python(to: Path, work: Path) -> Path:
    run("uv", "python", "install", PYTHON, "--install-dir", work / "python", "--no-bin")
    there = (work / "python").glob("cpython-3*")
    found = next(path for path in there if not path.is_symlink() and path.name.count(".") > 1)
    shutil.copytree(found, to, symlinks=True)
    drop(to, NOT_NEEDED["windows" if sys.platform == "win32" else "unix"])
    library = to / "Lib" if sys.platform == "win32" else to / "lib" / f"python{PYTHON}"
    drop(library, NOT_NEEDED["library"])
    return to / "python.exe" if sys.platform == "win32" else to / "bin" / f"python{PYTHON}"


def site(to: Path, work: Path, exe: Path, here: str) -> None:
    needs = work / "needs.txt"
    needs.write_text(run("uv", "export", "--frozen", "--no-dev", "--no-emit-project", cwd=ROOT / "backend"), "utf-8")
    env = os.environ | {"MACOSX_DEPLOYMENT_TARGET": "12.0"}
    how = ["--require-hashes", "--no-deps", "--link-mode", "copy", "-r", needs]
    if ours := BUILT_HERE.get(here):
        env |= {"OPENSSL_STATIC": "1", "OPENSSL_DIR": run("brew", "--prefix", "openssl@3").strip()}
        how += [word for name in ours for word in ("--no-binary", name)]
    else:
        how += ["--only-binary", ":all:"]
    run("uv", "pip", "install", "--python", exe, "--python-platform", WHEELS[here], "--target", to, *how, env=env)
    drop(to, ["bin", "Scripts", ".lock"])


def postgres(to: Path, here: str) -> None:
    name, wanted = POSTGRES_FILES[here]
    base = f"embedded-postgres-binaries-{name}"
    address = f"https://repo1.maven.org/maven2/io/zonky/test/postgres/{base}/{POSTGRES}/{base}-{POSTGRES}.jar"
    with urllib.request.urlopen(address, timeout=300) as answer:  # noqa: S310 — a fixed https address
        jar = answer.read()
    if hashlib.sha256(jar).hexdigest() != wanted:
        raise SystemExit(f"{address}: not the file we know")
    with zipfile.ZipFile(io.BytesIO(jar)) as archive:
        inside = archive.read(next(one for one in archive.namelist() if one.endswith(".txz")))
    with tarfile.open(fileobj=io.BytesIO(inside), mode="r:xz") as archive:
        archive.extractall(to, filter="tar")
    drop(to, NOT_NEEDED["postgres"])
    if sys.platform == "darwin":  # both processors are in each file
        ours = "arm64" if here.endswith("arm64") else "x86_64"
        for path in [*to.glob("bin/*"), *to.glob("lib/**/*.dylib"), *to.glob("lib/**/*.so")]:
            if path.is_file() and not path.is_symlink() and " " in run("lipo", "-archs", path).strip():
                run("lipo", path, "-thin", ours, "-output", path)
                run("codesign", "--force", "--sign", "-", path)


def hub(to: Path) -> None:
    panel = ROOT / "frontend" / "dist"
    if not (panel / "index.html").exists():
        raise SystemExit("build the panel first: npm run build in frontend")
    skip = shutil.ignore_patterns("__pycache__", "static", "*.pyc")
    shutil.copytree(ROOT / "backend" / "src", to / "src", ignore=skip)
    shutil.copytree(ROOT / "backend" / "migrations", to / "migrations", ignore=skip)
    shutil.copy(ROOT / "backend" / "alembic.ini", to)
    shutil.copytree(panel, to / "src" / "vpnhub" / "static")


def main() -> None:
    version, out = sys.argv[1], Path(sys.argv[2]).resolve()
    here = system()
    out.mkdir(parents=True, exist_ok=True)
    work = out / f"work-{here}"
    shutil.rmtree(work, ignore_errors=True)
    top = work / "computer"
    top.mkdir(parents=True)
    exe = python(top / "python", work)
    site(top / "site", work, exe, here)
    postgres(top / "postgres", here)
    hub(top / "hub")
    (top / "VERSION").write_text(version + "\n")
    shutil.copy(Path(__file__).with_name("keeper.py"), top)
    shutil.copy(ROOT / "LICENSE", top)
    # ready to run without the first compilation; the date of a file changes on the way, so it is not looked at
    how = ("-q", "-j", "0", "--invalidation-mode", "unchecked-hash", "-x", r"[/\\](tests?|testing)[/\\]")
    run(exe, "-I", "-m", "compileall", *how, top)
    file = out / f"vpn-hub-computer-{here}.tar.zst"
    words = {zstd.CompressionParameter.compression_level: 19, zstd.CompressionParameter.window_log: 27}
    with zstd.open(file, "wb", options=words) as packed, tarfile.open(fileobj=packed, mode="w|") as archive:
        for path in sorted(top.rglob("*")):
            info = archive.gettarinfo(path, path.relative_to(top).as_posix())
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            if info.isreg():
                with path.open("rb") as content:
                    archive.addfile(info, content)
            else:
                archive.addfile(info)
    shutil.rmtree(work)
    print(file, file.stat().st_size)


if __name__ == "__main__":
    main()
