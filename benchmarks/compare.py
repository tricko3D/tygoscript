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
parser.add_argument("--rounds", type=int, default=8)
parser.add_argument("--size", type=int, default=50_000_000)
args = parser.parse_args()
binary = args.binary.resolve()
rng = random.Random(314159)
rows = []

def measure(path, cache, workers, expected, workload, mode, trial):
    env = dict(os.environ, GOMAXPROCS=str(workers), TYGO_CACHE=str(cache), TYGO_TIER="auto")
    for key in ("TYGO_TRACE", "TYGO_HOT_LOOP", "TYGO_PACKED_ROWS"):
        env.pop(key, None)
    usage = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run([binary, "run", path], cwd=path.parent, env=env, text=True,
                         capture_output=True, timeout=30)
    elapsed = (time.perf_counter_ns() - start) / 1e6
    end = resource.getrusage(resource.RUSAGE_CHILDREN)
    if run.returncode or run.stdout.strip() != str(expected):
        raise ValueError((path, expected, run.stdout, run.stderr))
    if trial >= 0:
        rows.append((workload, workers, mode, trial, elapsed,
                     (end.ru_utime - usage.ru_utime) * 1000,
                     (end.ru_stime - usage.ru_stime) * 1000, expected))

def programs(workdir, name, src):
    path = workdir / (name + ".tg")
    path.write_text(src)
    return path

def arithmetic(workdir):
    n = args.size
    result = n * (n - 1) // 2 * 4
    kernel = """
function sum(n:i64):i64 {
  let i=0; let total=0;
  while(i<n){total=total+i; i=i+1;}
  return total;
}
"""
    serial = programs(workdir, "serial", kernel + "function main(){print(" + " + ".join([f"sum({n})"] * 4) + ")}")
    parallel = programs(workdir, "parallel", kernel + f"""
function worker(q:Channel<i64>){{ send(q,sum({n})); }}
function main(){{
  let q=channel<i64>(0);
  coro worker(q); coro worker(q); coro worker(q); coro worker(q);
  print(recv(q)+recv(q)+recv(q)+recv(q));
}}
""")
    cache = workdir / "compute"
    for path in (serial, parallel, serial, parallel):
        measure(path, cache, 4, result, "", "", -1)
    for trial in range(args.rounds):
        counts = [1, 2, 4]
        rng.shuffle(counts)
        for count in counts:
            order = [(serial, "serial"), (parallel, "parallel")]
            if (trial + count) % 2:
                order.reverse()
            for path, mode in order:
                measure(path, cache, count, result, "sum", mode, trial)

def startup(workdir):
    unavailable = workdir / "file"
    unavailable.write_bytes(b"")
    for functions in (1, 80):
        src = "".join(f"function sample{i}():i64{{return {i+1}}}\n" for i in range(functions))
        src += "function main(){print(" + "+".join(f"sample{i}()" for i in range(functions)) + ")}"
        name = f"start-{functions}"
        path = programs(workdir, name, src)
        result = functions * (functions+1) // 2
        warm = workdir / (name + "-warm")
        for _ in range(9):
            measure(path, warm, 4, result, "", "", -1)
        for trial in range(max(args.rounds, 24)):
            cold = workdir / f"{name}-cold-{trial}"
            options = [(cold, "cold"), (warm, "warm"), (unavailable / "none", "no-storage")]
            rng.shuffle(options)
            for cache, mode in options:
                measure(path, cache, 4, result, name, mode, trial)

def mixed(workdir):
    n = 50_000
    cases = {
        "methods": ("class Counter{n:i64; bump(){this.n=this.n+1}}", "let c=Counter(0)", "c.bump()", "c.n", n),
        "adaptive": ("", "let total:number=0", "total=total+1", "total", n),
        "array": ("", f"let a=array<i64>({n})", "put(a,i,i+1)", f"at(a,{n-1})", n),
        "option": ("function wrap(x:i64):i64?{return Some(x)}", "let v=0", "v=wrap(i)??0", "v", n-1),
        "channel": ("", "let q=channel<i64>(1);let v=0", "send(q,i); v=recv(q)", "v", n-1),
    }
    for name, (decl, setup, loop, expr, expected) in cases.items():
        src = f"{decl} function main(){{{setup};let i=0;while(i<{n}){{{loop};i=i+1}}print({expr})}}"
        path = programs(workdir, name, src)
        for trial in range(-9, args.rounds):
            measure(path, workdir / ("mixed-" + name), 4, expected, name, "warm", trial)

with tempfile.TemporaryDirectory() as temp:
    root = pathlib.Path(temp)
    arithmetic(root)
    startup(root)
    mixed(root)
with args.csv.open("w", newline="") as out:
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(["workload", "workers", "mode", "trial", "wall_ms", "user_ms", "system_ms", "result"])
    writer.writerows(rows)
for key in sorted({tuple(r[:3]) for r in rows}):
    samples = [r for r in rows if r[:3] == key]
    times = [r[4] for r in samples]
    med = statistics.median(times)
    mad = statistics.median([abs(x-med) for x in times])
    ratio = statistics.median([r[5]/r[4] for r in samples])
    print(f"{key[0]:10} {key[1]} {key[2]:10} n={len(times):2} median={med:8.3f} ms  MAD={mad:7.3f} ms  user/wall={ratio:.2f}")
