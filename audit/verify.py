import argparse
import os
import pathlib
import shlex
import shutil
import subprocess
import sys
import tempfile

parser = argparse.ArgumentParser(description="Run the Tygo validation suite from the repository root")
parser.add_argument("--full", action="store_true", help="Include both targets, extra host checks, omitted modules and long benchmarks")
parser.add_argument("--skip-bench", action="store_true", help="Run all selected correctness checks without timings")
parser.add_argument("--output", type=pathlib.Path, help="Save benchmark summaries and samples in this directory")
args = parser.parse_args()
root = pathlib.Path(__file__).resolve().parents[1]
env = {k: v for k, v in os.environ.items() if not k.startswith("TYGO_")}
go_tests = ["go", "test", "-count=1", "-timeout", "180s"]
python = [sys.executable, "-B"]


def run(*command, cwd=root, settings=None, capture=False, timeout=360):
    shown = shlex.join(str(a) for a in command).replace(str(root) + "/", "").replace(str(temp), "<temporary>")
    print("+", shown, flush=True)
    proc = subprocess.run(command, cwd=cwd, env={**env, **(settings or {})}, text=True,
                          stdout=subprocess.PIPE if capture else None, check=True, timeout=timeout)
    if capture:
        print(proc.stdout, end="", flush=True)
        return proc.stdout


def examples():
    binary = root / "tygo"
    work = temp / "examples"
    shutil.copytree(root / "examples", work)
    lock = (work / "tygo.lock").read_bytes()
    run(binary, "lock", "--offline", cwd=work)
    if lock != (work / "tygo.lock").read_bytes():
        raise ValueError("checked-in example lock differs from a fresh resolution")
    run(binary, "check", "--locked", "--offline", cwd=work)
    run(binary, "fmt", "--check", *sorted(root.glob("examples/**/*.tg")), "host/plugin.tg", "audit/kernels.tg")
    output = run(binary, "run", "main.tg", cwd=work, capture=True)
    if output != "4950\n" * 10:
        raise ValueError("unexpected sum")
    for tier in ("0", "1", "auto"):
        run(binary, "test", "--count", "10" if tier == "auto" else "1", cwd=work,
            settings={"TYGO_TIER": tier, "TYGO_CACHE": "off"})
        output = run(binary, "run", "simulation/main.tg", cwd=work, capture=True,
                     settings={"TYGO_TIER": tier, "TYGO_CACHE": "off"})
        if output != "23330419247\n":
            raise ValueError("unexpected simulation checksum")
    if not args.skip_bench:
        output = run(binary, "bench", "--warmup", "8", "--count", "9", cwd=work,
                     settings={"GOMAXPROCS": "4"}, capture=True)
        if output.count(" 4999999900000000\n") != 2:
            raise ValueError("unexpected benchmark checksum")


def targets():
    for module in ("collections", "fs", "json", "math", "string", "sync", "time"):
        run(*go_tests, "-tags", "tygo_no_" + module, ".")
    checked = {"GOEXPERIMENT": "cgocheck2"}
    run(*go_tests, "./...", settings=checked)
    for name, mode in (("cgocheck2", checked), ("race", {"TYGO_HOST_CHECK": "race"}),
                       ("sanitize", {"TYGO_HOST_CHECK": "sanitize"})):
        print("Host check", name, flush=True)
        run("./host/build", settings={**mode, "TYGO_BUILD_DIR": str(temp / name)})
    if os.uname().machine == "arm64":
        cross = {"GOARCH": "amd64", "CGO_ENABLED": "1", "CC": "clang -arch x86_64"}
        run(*go_tests, "./...", settings=cross)
        out = temp / "amd64"
        run("./host/build", settings={**cross, "TYGO_BUILD_DIR": str(out)})
        run(*python, "audit/code.py", out / "tygo", "examples/main.tg")
        run(*python, "audit/code.py", out / "tygo", "--kernels")
        run(*python, "audit/probes.py", out / "tygo")
        run(*python, "audit/regressions.py", out / "tygo")


with tempfile.TemporaryDirectory(prefix="tygo-check-") as directory:
    temp = pathlib.Path(directory)
    env.update(TYGO_CACHE=str(temp / "code"), TYGO_HOME=str(temp / "home"))
    run("go", "version")
    run("clang", "--version")
    run("go", "vet", "./...")
    run(*go_tests, "./...")
    run(*go_tests, "-tags", "minimal", "./...")
    run(*go_tests, "-race", "./...")
    run(*go_tests, "-v", "-run", "^Test(ParkedCoroutineScale|ConcurrentHeap|ArenaPublication|NativeArrayRoots|HeapRoots)$",
        ".", settings={"GOMAXPROCS": "4"})
    run("./host/build")
    run("./tygo", "--version")
    examples()
    run(*python, "audit/probes.py", "./tygo")
    run(*python, "audit/regressions.py", "./tygo")
    run(*python, "audit/code.py", "./tygo", "examples/main.tg")
    run(*python, "audit/code.py", "./tygo", "--kernels")
    run(*python, "experiments/test_archive.py")
    if args.full:
        targets()
    if not args.skip_bench:
        run("go", "test", "-run", "^$", "-bench", "^BenchmarkTier$", "-benchmem", "-benchtime=10x", "-count=3", ".")
        options = [] if args.full else ["--quick"]
        if args.output:
            options.extend(["--output", args.output.resolve()])
        run(*python, "benchmarks/run.py", *options, timeout=1800)
    print("Tygo validation passed")
