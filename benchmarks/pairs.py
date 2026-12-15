import argparse
import csv
import pathlib
import random
import statistics

parser = argparse.ArgumentParser(description="Check raw samples and compare matched trials")
parser.add_argument("directory", type=pathlib.Path)
args = parser.parse_args()
rng = random.Random(7730956)


def samples(name, *columns):
    groups = {}
    with (args.directory / (name + ".csv")).open(newline="") as src:
        for record in csv.DictReader(src):
            key = tuple(record[column] for column in columns)
            group = groups.setdefault(key, {})
            trial = int(record["trial"])
            wall = float(record["wall_ms"])
            result = int(record.get("result", record.get("checksum")))
            if trial in group or trial < 0 or not 0 < wall < 30000:
                raise ValueError((name, key, record))
            group[trial] = (wall, result)
    if not groups:
        raise ValueError(name)
    for key, group in groups.items():
        if set(group) != set(range(len(group))) or len({v for _, v in group.values()}) != 1:
            raise ValueError((name, key))
    print(f"{name} verified {len(groups)} groups and {sum(map(len, groups.values()))} samples")
    return groups


def pair(data, label, reference, candidate):
    left, right = data[reference], data[candidate]
    if left.keys() != right.keys():
        raise ValueError((label, left.keys(), right.keys()))
    ratios = []
    for trial in sorted(left):
        a, checksum = left[trial]
        b, result = right[trial]
        if checksum != result:
            raise ValueError((label, trial, checksum, result))
        ratios.append(a/b)
    n = len(ratios)
    wins = sum(r > 1 for r in ratios)
    med = statistics.median(ratios)
    replicates = sorted(statistics.median(rng.choices(ratios, k=n)) for _ in range(5000))
    print(f"{label:34} n={n:2}  faster={wins:2}  median={med:7.3f}x  "
          f"bootstrap=[{replicates[124]:.3f},{replicates[4874]:.3f}]")


control = samples("controlled", "workload", "workers", "mode")
for workers in ("1", "2", "4"):
    pair(control, f"{workers} workers serial / parallel",
         ("sum", workers, "serial"), ("sum", workers, "parallel"))
for name in ("start-1", "start-80"):
    pair(control, name + " cold / warm", (name, "4", "cold"), (name, "4", "warm"))
tier = samples("tiering", "workload", "mode")
for mode in ("cold", "off"):
    pair(tier, f"startup {mode} / warm", ("startup", mode), ("startup", "warm"))
for workload in sorted({key[0] for key in tier} - {"startup"}):
    pair(tier, workload + " baseline / auto", (workload, "0"), (workload, "auto"))
    pair(tier, workload + " auto / optimized", (workload, "auto"), (workload, "1"))
sim = samples("simulation", "packed_rows", "workers", "tier")
pair(sim, "simulation 1 / 4 workers", ("on", "1", "auto"), ("on", "4", "auto"))
if ("off", "4", "auto") in sim:
    pair(sim, "simulation generic / packed", ("off", "4", "auto"), ("on", "4", "auto"))
if (args.directory / "promotion.csv").exists():
    promo = samples("promotion", "workload", "limit")
    for workload in sorted({key[0] for key in promo}):
        pair(promo, workload + " budget 65535 / 256", (workload, "65535"), (workload, "256"))
