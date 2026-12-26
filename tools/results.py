"""Recompute published tables from simulator data, optionally compare a fresh run."""
import argparse
from collections import defaultdict
import csv
import json
import math
from pathlib import Path
import statistics
import subprocess

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "docs" / "results"
RUNNER = ROOT / "work" / "release-offline-fixed" / "rules-runner"


def check(ok, reason):
    if not ok:
        raise SystemExit(f"数据核对失败  {reason}")


def read(name):
    with (DATA / name).open(encoding="utf-8", newline="") as file:
        for row in csv.DictReader(file):
            yield {k: v if k in ("batch", "deck", "stake") else int(v)
                   for k, v in row.items()}


def paired():
    groups = defaultdict(list)
    rows = list(read("paired.csv"))
    n = len(rows)
    check(n == len({r["id"] for r in rows}) == 5600, "paired.csv 的编号或行数")
    for r in rows:
        for version in ("v3", "v411"):
            check(r[version + "_win"] in (0, 1) and 1 <= r[version + "_ante"] <= 8, r["id"])
        groups[r["deck"], r["stake"]].append(r)
    check(len(groups) == 9, "对照分组")
    old = new = variance = 0
    for (deck, stake), group in groups.items():
        m = len(group)
        a = sum(r["v3_win"] for r in group)
        b = sum(r["v411_win"] for r in group)
        old += a
        new += b
        delta = [r["v411_win"] - r["v3_win"] for r in group]
        variance += m * statistics.variance(delta) / (n * n)
        print(f"{deck:10} {stake:6}  {m:4}  {a:3} → {b:3}  {(b-a)/m*100:+.2f} pp")
    diff = 100 * (new - old) / n
    half = 196 * math.sqrt(variance)
    print(f"{old}/{n} ({old/n:.2%}) → {new}/{n} ({new/n:.2%})"
          f"  {diff:+.2f} pp  95% [{diff-half:.2f}, {diff+half:.2f}] pp")
    check((old, new) == (1166, 1702), "版本对照通关数")


def openings():
    rows = list(read("openings.csv"))
    by_batch = defaultdict(list)
    for r in rows:
        stride = 1000 if r["batch"] == "mixed" else 1
        check(0 <= r["retries"] <= 3 and
              r["first_id"] + r["retries"] * stride == r["chosen_id"], r["first_id"])
        check(r["direct_win"] in (0, 1) and r["screened_win"] in (0, 1), r["first_id"])
        if r["retries"] == 0:
            check(r["direct_win"] == r["screened_win"], r["first_id"])
        by_batch[r["batch"]].append(r)
    expected = {"mixed": (3600, 1338, 1418, 5293), "fixed": (256, 242, 244, 383),
                "continuous": (256, 242, 236, 373), "mixed/CW": (400, 371, 373, 601)}
    by_batch["mixed/CW"] = [r for r in by_batch["mixed"]
                            if (r["deck"], r["stake"]) == ("CHECKERED", "WHITE")]
    check(set(by_batch) == set(expected), "标签批次")
    for name, group in by_batch.items():
        n = len(group)
        check(len({r["first_id"] for r in group}) == n, name)
        a = sum(r["direct_win"] for r in group)
        b = sum(r["screened_win"] for r in group)
        skipped = sum(r["retries"] for r in group)
        print(f"{name:12} {a}/{n} → {b}/{n}  另弃 {skipped} 次  含重开 {b/(n+skipped):.2%}")
        check((n, a, b, skipped) == expected[name], name)


def endless():
    rows = list(read("endless.csv"))
    n = len(rows)
    check(n == 256, "无尽局数")
    for i, row in enumerate(rows):
        check(row["id"] == 69278000 + 4 * i and row["retries"] == row["refusals"] == 0,
              row["id"])
        check(row["actions"] > 0 and row["win"] == int(row["peak_ante"] > 8), row["id"])
    wins = sum(r["win"] for r in rows)
    steps = sum(r["actions"] for r in rows)
    peak = max(r["peak_ante"] for r in rows)
    z = 1.96
    p = wins / n
    center = (p + z*z/(2*n)) / (1 + z*z/n)
    half = z * math.sqrt(p*(1-p)/n + z*z/(4*n*n)) / (1 + z*z/n)
    print(f"无尽  {wins}/{n} ({p:.2%})  Wilson 95% [{center-half:.2%}, {center+half:.2%}]"
          f"  最高底注 {peak}  {steps} 步")
    check((wins, steps, peak) == (239, 104170, 14), "无尽汇总")
    return rows


def compare(rows, lines):
    records = [json.loads(line) for line in lines]
    check(len(records) == len(rows), "复跑局数")
    fields = ("Seed", "Won", "PeakAnte", "Actions", "Retries", "Refusals")
    keys = ("id", "win", "peak_ante", "actions", "retries", "refusals")
    for expected, actual in zip(rows, records):
        check((actual["Deck"], actual["Stake"]) == ("CHECKERED", "WHITE"), "复跑配置")
        check(actual["LostTo"] and bool(actual["AtClear"]) == actual["Won"], actual["Seed"])
        for key, field in zip(keys, fields):
            check(expected[key] == actual[field], f"{expected['id']}  {field}")
    print(f"逐局复核通过  {len(rows)} 局，六个字段全部一致。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group()
    source.add_argument("--compare", type=Path, help="核对已有的逐局 JSON 行文件")
    source.add_argument("--replay", action="store_true", help="从头运行 256 局无尽模拟并逐行核对")
    args = parser.parse_args()
    paired()
    openings()
    baseline = endless()
    if args.compare:
        with args.compare.open(encoding="utf-8") as data:
            compare(baseline, data)
    elif args.replay:
        check(RUNNER.is_file(), "请先运行 python3 build.py")
        print("正在复跑 256 局，可能需要十几分钟。", flush=True)
        result = subprocess.run([RUNNER, "-deck", "CHECKERED", "-stake", "WHITE",
                                 "-runs", "256", "-seed", "69278000", "-tags=false", "-json"],
                                text=True, stdout=subprocess.PIPE, check=True)
        compare(baseline, result.stdout.splitlines())
