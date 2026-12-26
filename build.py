"""Build the local simulator or prepare the Mac launcher. Never starts the game."""
import argparse
import hashlib
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
WORK = ROOT / "work"
SMODS = WORK / "automods" / "smods"
LOVELY = WORK / "liblovely.dylib"
LIVE = WORK / "release-v411" / "balatro-bot-mac-arm64"
ENV = dict(os.environ, GOENV="off", GOWORK="off", GOPROXY="off", CGO_ENABLED="0",
           GOTOOLCHAIN="local", GOTELEMETRY="off")


def build_engine():
    """Also used by the mock tests. No game files are needed for compilation."""
    LIVE.parent.mkdir(exist_ok=True)
    subprocess.run(["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w",
                    "-o", str(LIVE), "."], cwd=WORK / "v411", env=ENV, check=True)
    print(hashlib.sha256(LIVE.read_bytes()).hexdigest(), LIVE.name)


def require_files(base, files):
    for name in files:
        path = base / name
        if not path.is_file() or path.is_symlink():
            raise SystemExit(f"缺少文件或文件是符号链接，请核对路径  {path}")


def prepare_mods(lovely, smods):
    # Take a local copy only. Never replace an existing third-party install.
    for src, dest in ((lovely, LOVELY), (smods, SMODS)):
        if dest.is_symlink():
            raise SystemExit(f"请先检查符号链接  {dest}")
        if src and src.resolve() != dest and dest.exists():
            raise SystemExit(f"已保留现有文件  {dest}\n直接复用时，请省略该依赖的路径参数。")
    lib = (lovely or LOVELY).expanduser().resolve()
    mods = (smods or SMODS).expanduser().resolve()
    if not lib.is_file() or lib.name != "liblovely.dylib" or not lib.stat().st_size:
        raise SystemExit("请用 --lovely 指定 macOS 版 liblovely.dylib 的路径。")
    required = ("version.lua", "src/core.lua", "lovely/core.toml", "config.lua")
    require_files(mods, required)
    if mods != SMODS:
        if SMODS.is_relative_to(mods) or any(p.is_symlink() for p in mods.rglob("*")):
            raise SystemExit("请使用独立解压的 Steamodded 源码目录，目录中不能包含符号链接。")
        with tempfile.TemporaryDirectory(prefix=".smods-", dir=SMODS.parent) as td:
            stage = Path(td) / "smods"
            shutil.copytree(mods, stage, ignore=shutil.ignore_patterns(
                ".git", ".github", "__pycache__", ".DS_Store", "*.log", "*.jkr"))
            stage.rename(SMODS)
    if lib != LOVELY:
        with LOVELY.open("xb") as out, lib.open("rb") as src:
            shutil.copyfileobj(src, out)
    require_files(SMODS, required)
    require_files(WORK, ["liblovely.dylib", "automods/isolated/lovely.toml",
                         "automods/balatrobot/balatrobot.lua"])
    print("已检查实机依赖的位置，未启动游戏。")


def main():
    parser = argparse.ArgumentParser(description="默认只构建离线模拟器。不会下载文件或启动游戏。")
    parser.add_argument("--live", action="store_true", help="准备 Apple 芯片 Mac 的实机模式")
    parser.add_argument("--lovely", type=Path, help="解压后的 liblovely.dylib 文件")
    parser.add_argument("--smods", type=Path, help="已解压且含 version.lua 的 Steamodded 目录")
    args = parser.parse_args()
    if sys.version_info < (3, 9):
        parser.error("请安装 Python 3.9 或更高版本。")
    if not shutil.which("go"):
        parser.error("未在 PATH 中找到 Go，请先安装 Go 1.22 或更高版本。")
    if args.live:
        if (platform.system(), platform.machine()) != ("Darwin", "arm64"):
            parser.error("实机启动器仅适配 Apple 芯片的 Mac，请在原生终端中运行。")
        build_engine()
        prepare_mods(args.lovely, args.smods)
        print("现在可以使用 outputs 中的自选牌组或全自动实机启动器。")
    else:
        if args.lovely or args.smods:
            parser.error("--lovely 和 --smods 需要和 --live 一起使用。")
        subprocess.run([sys.executable, WORK / "offline" / "build.py"], cwd=ROOT,
                       env=ENV, check=True)
        subprocess.run(["go", "run", "audit_offline.go"], cwd=WORK / "experiments",
                       env=ENV, check=True)
        print("离线模拟器已就绪，运行 work/release-offline-fixed/rules-runner -tags=false 可试一局。")


if __name__ == "__main__":
    main()
