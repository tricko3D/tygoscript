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
parser.add_argument("--csv", type=pathlib.Path, required=True)
parser.add_argument("--rounds", default=13, type=int)
args = parser.parse_args()
binary = args.binary.resolve()
source = pathlib.Path(__file__).resolve().parents[1] / "examples/simulation/main.tg"
limits = (64, 256, 512, 1024, 4096, 65535)
rng = random.Random(19047)
data = []


def batch(size):
    functions = []
    calls = []
    expected = 0
    for i in range(64):
        n = size + i
        functions.append(f"function work{i}():i64{{let v=0;for(let i=0;i<{n};i++){{v+=i;}}return v;}}")
        calls.append(f"work{i}()")
        expected += n*(n-1)//2
    return "\n".join(functions) + "\nfunction main(){print(" + "+".join(calls) + ");}", expected


def workloads():
    return {
        "simulation": (source.read_text(), 23330419247),
        "adaptive": ("function main(){let v:number=0;for(let i=0;i<1000000;i++){v+=1;}print(v);}", 1000000),
        "helper": ("function square(i:i64):i64{return i*i+2;}function main(){let v=0;"
                   "for(let i=0;i<1000000;i++){v+=square(i);}print(v);}", 333332833335500000),
        "short": batch(512),
        "medium": batch(4096),
    }


def run_trial(root, name, limit, trial, expected):
    env = dict(os.environ, GOMAXPROCS="4", TYGO_HOT_LOOP=str(limit),
               TYGO_CACHE="off", TYGO_TIER="auto", TYGO_PACKED_ROWS="on")
    env.pop("TYGO_TRACE", None)
    if trial < 0:
        env["TYGO_TRACE"] = "1"
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run([binary, "run", name + ".tg"], cwd=root, env=env, text=True,
                         capture_output=True, timeout=30)
    elapsed = (time.perf_counter_ns()-start) / 1e6
    end = resource.getrusage(resource.RUSAGE_CHILDREN)
    if run.returncode or run.stdout.strip() != str(expected):
        raise ValueError((name, limit, expected, run.stdout, run.stderr))
    if trial < 0:
        tiers = [line.split()[0] for line in run.stderr.splitlines() if "tier=1" in line]
        if "cache=true" in run.stderr or "tier=0" not in run.stderr:
            raise ValueError(run.stderr)
        if name in ("simulation", "adaptive", "helper"):
            target = "simulate" if name == "simulation" else "main"
            if target not in tiers:
                raise ValueError(run.stderr)
        elif len(tiers) != (64 if limit <= (512 if name == "short" else 4096) else 0):
            raise ValueError((name, limit, tiers))
        return
    data.append((name, limit, trial, elapsed, (end.ru_utime-before.ru_utime)*1000,
                 (end.ru_stime-before.ru_stime)*1000, expected))


with tempfile.TemporaryDirectory() as work:
    root = pathlib.Path(work)
    inputs = workloads()
    for name, (program, expected) in inputs.items():
        (root / (name + ".tg")).write_text(program)
        print(name, "sha256", hashlib.sha256(program.encode()).hexdigest(), "expected", expected)
    cases = [(name, limit) for name in inputs for limit in limits]
    for trial in range(-1, args.rounds):
        rng.shuffle(cases)
        for name, limit in cases:
            run_trial(root, name, limit, trial, inputs[name][1])

with args.csv.open("w", newline="") as out:
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(["workload", "limit", "trial", "wall_ms", "user_ms", "system_ms", "checksum"])
    writer.writerows(data)
for key in sorted(cases):
    times = [r[3] for r in data if r[:2] == key]
    med = statistics.median(times)
    mad = statistics.median(abs(x-med) for x in times)
    print(f"{key[0]:10} limit={key[1]:5} n={len(times):2} median={med:8.3f} ms  MAD={mad:7.3f} ms")
