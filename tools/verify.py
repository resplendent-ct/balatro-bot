"""Test the repository with synthetic profiles and loopback servers only."""
import argparse
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from build import ENV, WORK, build_engine

PY = sys.executable


def run(*args, cwd=ROOT, quiet=False):
    label = " ".join(str(v) for v in args)
    print(f"\n› {label}", flush=True)
    proc = subprocess.run(args, cwd=cwd, env=ENV, text=True,
                          stdout=subprocess.PIPE if quiet else None,
                          stderr=subprocess.STDOUT if quiet else None)
    if quiet:
        lines = proc.stdout.splitlines()
        if proc.returncode:
            print("\n".join(lines[-40:]))
        else:
            print("\n".join(s for s in lines if s.startswith("PASS")))
    proc.check_returncode()


def check_publication():
    for doc in [ROOT / "README.md", ROOT / "ACKNOWLEDGMENTS.md", *(ROOT / "docs").glob("*.md")]:
        contents = doc.read_text(encoding="utf-8")
        assert contents.count("```") % 2 == 0, doc
        for target in re.findall(r"\[[^\]]+\]\(([^)]+)\)", contents):
            if target.startswith(("https://", "#")):
                continue
            linked = (doc.parent / target.split("#", 1)[0]).resolve()
            assert linked.is_relative_to(ROOT) and linked.exists(), (doc.name, target)
    bb = WORK / "automods" / "balatrobot"
    entry = (bb / "balatrobot.lua").read_text(encoding="utf-8")
    endpoints = re.findall(r'"src/lua/endpoints/(\w+)\.lua"', entry)
    allowed = set("health gamestate select skip cash_out next_round reroll buy sell "
                  "rearrange use pack discard play auto_advance".split())
    assert len(endpoints) == len(allowed) and set(endpoints) == allowed
    assert {p.stem for p in (bb / "src/lua/endpoints").glob("*.lua")} == allowed
    spec = json.loads((bb / "src/lua/utils/openrpc.json").read_text(encoding="utf-8"))
    assert {m["name"] for m in spec["methods"]} == allowed - {"auto_advance"} | {"rpc.discover"}
    for source in bb.rglob("*.lua"):
        for dep in re.findall(r'SMODS\.load_file\("([^"]+)"\)', source.read_text(encoding="utf-8")):
            assert (bb / dep).is_file(), dep
    for f in (ROOT / "outputs").glob("*.command"):
        assert f.stat().st_mode & 0o111, f.name
        contents = f.read_text(encoding="utf-8")
        if contents.startswith("#!/usr/bin/env python3"):
            compile(contents, f.name, "exec")
        else:
            assert contents.startswith("#!/bin/zsh")
            if shutil.which("zsh"):
                run("zsh", "-n", f)
    print("PASS 说明中的本地链接、模组依赖、接口列表和启动器检查")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--full", action="store_true", help="增加模拟连续对局、动作切换和隐藏信息测试")
    parser.add_argument("--docs", action="store_true", help="仅检查说明、模组清单和离线结果表")
    args = parser.parse_args()
    if not __debug__ or ENV.get("PYTHONOPTIMIZE", "") not in ("", "0"):
        parser.error("测试需要启用 Python 的 assert，请关闭优化模式。")
    if args.full and args.docs:
        parser.error("请选择 --full 或 --docs 其中之一。")
    check_publication()
    run(PY, "tools/results.py")
    if args.docs:
        return
    run(PY, "build.py")
    run("go", "vet", "./...", cwd=WORK / "v411")
    run("go", "test", "-count=1", "-timeout=5m", "./...", cwd=WORK / "v411")
    run(PY, "test_auto.py", cwd=WORK)
    run(PY, "test_chooser_hold.py", cwd=WORK, quiet=True)
    run(PY, "check_loop_v4.py", cwd=WORK, quiet=True)
    lua = shutil.which("texlua") or shutil.which("lua")
    if lua:
        for test in sorted(WORK.glob("test_*.lua")):
            run(lua, test.name, cwd=WORK)
    elif args.full:
        parser.error("完整测试需要 texlua 或 Lua，请先安装。")
    else:
        print("SKIP 找不到 texlua 或 lua，未执行 Lua 脚本测试。")
    if args.full:
        build_engine()
        for suite in ("test_v4.py", "experiments/test_transitions.py"):
            run(PY, suite, cwd=WORK, quiet=True)
        run(PY, "experiments/mock_auto.py", "--default", cwd=WORK, quiet=True)
        run(PY, "experiments/mock_auto.py", cwd=WORK, quiet=True)
        run(PY, "experiments/invariants411.py", cwd=WORK)
    print("\nPASS 所有已运行的检查均通过，未启动实机。")


if __name__ == "__main__":
    main()
