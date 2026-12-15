import argparse
import csv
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
parser.add_argument("--rounds", type=int, default=20)
parser.add_argument("--functions", type=int, default=160)
args = parser.parse_args()
binary = args.binary.resolve()
rng = random.Random(82716)
rows = []


def measure(path, workload, cache, tier, expected, mode, trial):
    env = dict(os.environ, GOMAXPROCS="4", TYGO_CACHE=str(cache), TYGO_TIER=tier)
    for key in ("TYGO_TRACE", "TYGO_HOT_LOOP", "TYGO_PACKED_ROWS"):
        env.pop(key, None)
    if trial < 0:
        env["TYGO_TRACE"] = "1"
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run([binary, "run", path], cwd=path.parent, env=env, text=True,
                         capture_output=True, timeout=30)
    elapsed = (time.perf_counter_ns() - start) / 1e6
    end = resource.getrusage(resource.RUSAGE_CHILDREN)
    if run.returncode or run.stdout.strip() != str(expected):
        raise ValueError((path, expected, run.stdout, run.stderr))
    if trial < 0:
        hits = run.stderr.count("cache=true")
        misses = run.stderr.count("cache=false")
        print(f"{workload} verification {mode}: hits={hits} misses={misses}")
        if mode == "warm" and (misses or hits != args.functions + 1):
            raise ValueError("unexpected cache reuse")
        if mode != "warm" and (hits or not misses):
            raise ValueError("unexpected cache generation")
        tiers = [line.split()[1] for line in run.stderr.splitlines() if line.startswith("main tier=")]
        expected_tiers = ["tier=0", "tier=1"] if tier == "auto" else ["tier=" + tier]
        if tiers != expected_tiers or workload == "startup" and hits + misses != args.functions + 1:
            raise ValueError(run.stderr)
        return
    rows.append((workload, mode, trial, elapsed,
                 (end.ru_utime - before.ru_utime) * 1000,
                 (end.ru_stime - before.ru_stime) * 1000, expected))


def trials(path, name, modes, expected):
    for trial in range(-1, args.rounds):
        order = list(modes.items())
        rng.shuffle(order)
        for mode, (cache, tier) in order:
            if mode == "cold":
                cache = path.parent / f"cold-{name}-{trial}"
            measure(path, name, cache, tier, expected, mode, trial)


def cache_test(root):
    count = args.functions
    methods = []
    calls = []
    total = 0
    for i in range(count):
        seed = i + 1
        value = seed
        body = []
        for j in range(24):
            k = i ^ (j * 17)
            body.append(f"x=(x+{k})^{k+1};")
            value = (value+k) ^ (k+1)
        total += value
        methods.append(f"function mix{i}(x:i64):i64{{{''.join(body)}return x;}}")
        calls.append(f"mix{i}({seed})")
    path = root / "startup.tg"
    path.write_text("\n".join(methods) + "\nfunction main(){print(" + "+".join(calls) + ");}")
    warm = root / "warm"
    measure(path, "startup", warm, "1", total, "prepare", -1)
    trials(path, "startup", {"warm": (warm, "1"), "cold": ("", "1"), "off": ("off", "1")}, total)
    print(f"startup source_bytes={path.stat().st_size} bundle_bytes={sum(f.stat().st_size for f in warm.glob('*.tgc'))}")


def tier_test(root):
    cases = {
        "helper": ("function square(i:i64):i64{return i*i+2;}", "let total=0;", "total+=square(i);", "total", 333332833335500000),
        "adaptive": ("", "let total:number=0;", "total+=1;", "total", 1000000),
        "array": ("", "let xs=array<i64>(1000000);", "xs[i]=i+1;", "xs[999999]", 1000000),
        "aliased": ("class Count{n:i64;inc(){this.n+=1;}}", "let c=Count(0);let alias=c;","alias.inc();","c.n",1000000),
        "published": ("class Count{n:i64;inc(){this.n+=1;}}", "let c=Count(0);let q=channel<Count>(1);send(q,c);let alias=recv(q);","alias.inc();","c.n",1000000),
        "interface": ("interface Inc{inc();}class Count{n:i64;inc(){this.n+=1;}}", "let c=Count(0);let alias:Inc=c;","alias.inc();","c.n",1000000),
        "polymorphic": ("interface Inc{inc();}class One{n:i64;inc(){this.n+=1;}}class Two{n:i64;inc(){this.n+=2;}}",
                        "let a=One(0);let b=Two(0);let current:Inc=a;",
                        "if(i%2==0){current=a;}else{current=b;}current.inc();","a.n+b.n",1500000),
        "object": ("class Count{n:i64;inc(){this.n+=1;}}", "let c=Count(0);","c.inc();","c.n",1000000),
    }
    for name, (decl, setup, body, result, expected) in cases.items():
        path = root / (name + ".tg")
        path.write_text(f"{decl} function main(){{{setup}for(let i=0;i<1000000;i++){{{body}}}print({result});}}")
        trials(path, name, {mode: ("off", mode) for mode in ("0", "auto", "1")}, expected)


with tempfile.TemporaryDirectory() as work:
    cache_test(pathlib.Path(work))
    tier_test(pathlib.Path(work))
with args.csv.open("w", newline="") as out:
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(["workload", "mode", "trial", "wall_ms", "user_ms", "system_ms", "result"])
    writer.writerows(rows)
for key in sorted({tuple(r[:2]) for r in rows}):
    samples = [r for r in rows if r[:2] == key]
    times = [r[3] for r in samples]
    med = statistics.median(times)
    mad = statistics.median([abs(x-med) for x in times])
    print(f"{key[0]:10} {key[1]:5} n={len(times):2} median={med:8.3f} ms  MAD={mad:7.3f} ms")
