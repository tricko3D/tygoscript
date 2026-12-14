import os
import pathlib
import resource
import statistics
import subprocess
import tempfile
import time

root = pathlib.Path(__file__).resolve().parents[1]
binary = root / "tygo"

def measure(cache, *args, workers=4):
    env = dict(os.environ, TYGO_CACHE=str(cache), GOMAXPROCS=str(workers))
    usage = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter()
    result = subprocess.check_output([binary, *args], cwd=root, env=env, text=True)
    wall = time.perf_counter() - start
    cpu = resource.getrusage(resource.RUSAGE_CHILDREN).ru_utime - usage.ru_utime
    return wall * 1000, cpu / wall, result

with tempfile.TemporaryDirectory() as temp:
    path = pathlib.Path(temp)
    for workers in (1, 2, 4):
        args = ("bench", "examples/bench.tg")
        measure(path, *args, workers=workers)
        samples = [measure(path, *args, workers=workers) for _ in range(3)]
        for _, _, out in samples:
            assert out.count("4999999900000000") == 2
        wall, ratio, out = sorted(samples)[1]
        print(f"{workers} workers, median process {wall:.2f} ms, user/wall {ratio:.2f}")
        print(out.strip())
    for label, src in (("tiny", root / "examples/main.tg"), ("many", path / "many.tg")):
        if label == "many":
            src.write_text("".join(f"function sample{i}():i64{{return {i}}}\n" for i in range(80)) +
                           "function main(){" + "".join(f"sample{i}();" for i in range(80)) + "}")
        cold, warm = [], []
        for i in range(15):
            cache = path / f"{label}{i}"
            cold.append(measure(cache, "run", src)[0])
            warm.append(measure(cache, "run", src)[0])
        print(f"{label} median startup through exit, cold {statistics.median(cold):.2f} ms, warm {statistics.median(warm):.2f} ms")
