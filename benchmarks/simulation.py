import argparse
import csv
import hashlib
import os
import pathlib
import random
import resource
import statistics
import subprocess
import tempfile
import time

parser = argparse.ArgumentParser()
parser.add_argument("binary", type=pathlib.Path)
parser.add_argument("--compare-rows", action="store_true")
parser.add_argument("--csv", required=True, type=pathlib.Path)
parser.add_argument("--rounds", default=9, type=int)
parser.add_argument("--hot-loop", type=int)
args = parser.parse_args()
source = pathlib.Path(__file__).resolve().parents[1] / "examples/simulation/main.tg"
binary = args.binary.resolve()
modes = ["on", "off"] if args.compare_rows else ["on"]


def reference():
    total = 0
    for i in range(4 * 4096):
        x, y = i % 97, i * 3 % 113
        dx, dy = i % 5 - 2, i % 11 - 5
        for _ in range(32):
            x += dx
            dy -= 1
            y += dy
            if y < 0:
                y, dy = -y, -dy
        total += (i + 1) * (x + 3*y + 5*dx + 7*dy)
    return total


checksum = reference()
print("16384 bodies x 32 ticks = 524288 updates, reference checksum", checksum)
print("source sha256", hashlib.sha256(source.read_bytes()).hexdigest())
rng = random.Random(938425)
cases = [(build, workers, tier) for build in modes for workers in (1, 4) for tier in ("0", "auto", "1")]
data = []
with tempfile.TemporaryDirectory() as work:
    for trial in range(-1, args.rounds):
        rng.shuffle(cases)
        for build, workers, tier in cases:
            env = dict(os.environ, TYGO_PACKED_ROWS=build, GOMAXPROCS=str(workers), TYGO_CACHE="off", TYGO_TIER=tier)
            env.pop("TYGO_TRACE", None)
            env.pop("TYGO_HOT_LOOP", None)
            if args.hot_loop is not None:
                env["TYGO_HOT_LOOP"] = str(args.hot_loop)
            usage = resource.getrusage(resource.RUSAGE_CHILDREN)
            start = time.perf_counter_ns()
            run = subprocess.run([binary, "run", source], cwd=work, env=env, text=True,
                                 capture_output=True, timeout=30)
            wall = (time.perf_counter_ns()-start) / 1e6
            end = resource.getrusage(resource.RUSAGE_CHILDREN)
            if run.returncode or run.stdout.strip() != str(checksum):
                raise ValueError((build, workers, tier, checksum, run.stdout, run.stderr))
            if trial >= 0:
                data.append((build, workers, tier, trial, wall, (end.ru_utime-usage.ru_utime)*1000,
                             (end.ru_stime-usage.ru_stime)*1000, checksum))
with args.csv.open("w", newline="") as out:
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(["packed_rows", "workers", "tier", "trial", "wall_ms", "user_ms", "system_ms", "checksum"])
    writer.writerows(data)
for key in sorted(cases):
    samples = [r for r in data if r[:3] == key]
    times = [r[4] for r in samples]
    med = statistics.median(times)
    mad = statistics.median(abs(x-med) for x in times)
    ratio = statistics.median(r[5]/r[4] for r in samples)
    print(f"packed_rows={key[0]:3} workers={key[1]} tier={key[2]:4} n={len(times):2} median={med:8.3f} ms  MAD={mad:7.3f} ms  user/wall={ratio:.2f}")
