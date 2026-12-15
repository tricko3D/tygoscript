import argparse
import pathlib
import subprocess
import sys
import tempfile

root = pathlib.Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser(description="Run isolated Tygo process benchmarks and retain samples")
parser.add_argument("binary", nargs="?", type=pathlib.Path, default=root / "tygo")
parser.add_argument("--output", type=pathlib.Path)
parser.add_argument("--quick", action="store_true", help="Short smoke checks without a row comparison")
args = parser.parse_args()
binary = args.binary.resolve()


def run(output, script, label, options):
    command = [sys.executable, "-B", root / "benchmarks" / (script + ".py"), binary,
               "--csv", output / (label + ".csv"), *options]
    result = subprocess.run(command, text=True, stdout=subprocess.PIPE, check=True)
    (output / (label + ".txt")).write_text(result.stdout)
    print(result.stdout, end="", flush=True)


def suite(output):
    output.mkdir(parents=True, exist_ok=True)
    run(output, "compare", "controlled", ["--rounds", "3", "--size", "5000000"] if args.quick else [])
    run(output, "tiering", "tiering", ["--rounds", "2"] if args.quick else [])
    run(output, "simulation", "simulation", ["--rounds", "2"] if args.quick else ["--compare-rows"])
    if not args.quick:
        run(output, "promotion", "promotion", [])
        pairs = subprocess.check_output([sys.executable, "-B", root / "benchmarks/pairs.py", output], text=True)
        (output / "pairs.txt").write_text(pairs)
        print(pairs, end="", flush=True)


if args.output:
    suite(args.output)
else:
    with tempfile.TemporaryDirectory() as work:
        suite(pathlib.Path(work))
