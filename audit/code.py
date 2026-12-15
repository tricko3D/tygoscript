import argparse
import hashlib
import pathlib
import re
import struct
import tempfile
import subprocess
import os

parser = argparse.ArgumentParser(description="Verify installed JIT digests, cache entries and disassembly")
parser.add_argument("binary", type=pathlib.Path)
parser.add_argument("source", nargs="?", type=pathlib.Path)
parser.add_argument("--kernels", action="store_true")
args = parser.parse_args()
if not __debug__:
    raise RuntimeError("run the code audit with Python assertions enabled")
if args.kernels and args.source:
    parser.error("choose either --kernels or the sum source")
binary = args.binary.resolve()
here = pathlib.Path(__file__).resolve().parent
source = here / "kernels.tg" if args.kernels else (args.source or here.parent / "examples/main.tg").resolve()
mode = "1" if args.kernels else "auto"
output = "499500\n6993\n3002\n3000.5\n" if args.kernels else "4950\n" * 10

def unpack(path):
    data = path.read_bytes()
    assert hashlib.sha256(path.name.encode() + data[32:]).digest() == data[:32]
    if path.suffix in (".0", ".1"):
        count, = struct.unpack_from("<I", data, 32)
        offset = 36 + count * 8
        yield "arm64", path.name, data[36:offset], data[offset:]
        return
    arch = {b"TYGOA64\x01": "arm64", b"TYGOX64\x01": "x86_64"}[data[32:40]]
    functions, = struct.unpack_from("<I", data, 40)
    offset = 44
    for _ in range(functions):
        name = data[offset:offset+32].hex()
        score, = struct.unpack_from("<I", data, offset + 32)
        offset += 36
        for tier in (0, 1):
            size, count = struct.unpack_from("<II", data, offset)
            offset += 8
            end = offset + count * 8
            if size:
                yield arch, f"{name}.{tier} score={score}", data[offset:end], data[end:end+size]
            offset = end + size
    assert offset == len(data)

with tempfile.TemporaryDirectory() as work:
    cache = pathlib.Path(work)
    trace = dict(os.environ, TYGO_CACHE=str(cache), TYGO_TRACE="1", TYGO_TIER=mode)
    for key in ("TYGO_HOT_LOOP", "TYGO_PACKED_ROWS"):
        trace.pop(key, None)
    traced = {}
    seen = set()
    for run in range(2):
        result = subprocess.run([binary, "run", source], cwd=work, env=trace, capture_output=True, text=True, check=True, timeout=30)
        print(f"Execution {run + 1}")
        print(result.stderr.strip())
        assert result.stdout == output, result.stdout
        rows = re.findall(r"^(\S+) tier=(\d) bytes=(\d+) cache=(true|false)(?: key=([0-9a-f]{64}) sha256=([0-9a-f]{64}))?$", result.stderr, re.MULTILINE)
        if args.kernels:
            expected = {(name, "1") for name in ("main", "Counter.constructor", "classLoop", "arrayLoop", "adaptiveLoop")}
        else:
            expected = {("sum", "1"), ("main", "0")}
            if run == 0:
                expected.add(("sum", "0"))
        assert len(rows) == len(expected) and {(r[0], r[1]) for r in rows} == expected
        for symbol, tier, size, hit, key, digest in rows:
            assert hit == str(run > 0).lower(), (symbol, tier, hit)
            ident = (symbol, tier)
            signature = (key, digest, int(size))
            if run == 1:
                assert traced[ident] == signature
            traced[ident] = signature
    for path in sorted(cache.iterdir()):
        if path.suffix not in (".0", ".1", ".tgc"):
            continue
        for arch, name, table, code in unpack(path):
            identity, tier = name.split()[0].rsplit(".", 1)
            digest = hashlib.sha256(code).hexdigest()
            matches = [ident for ident, (key, expected, size) in traced.items()
                       if tier == ident[1] and size == len(code) and
                       (path.suffix != ".tgc" or (key == identity and digest == expected))]
            assert len(matches) == 1, (name, matches)
            symbol = matches[0]
            assert symbol not in seen
            seen.add(symbol)
            entries = dict(struct.iter_unpack("<II", table))
            alignment = 4 if arch == "arm64" else 1
            assert entries[0] == 0 and len(table) == 8 * len(entries)
            assert all(pos % alignment == 0 and pos < len(code) for pos in entries.values())
            print(f"{arch} {symbol[0]} tier={tier} {name} sha256={digest}  {len(code)} bytes  entry offsets {dict(sorted(entries.items()))}")
            asm = cache / "dump.s"
            obj = cache / "dump.o"
            asm.write_text(".text\n_start:\n" + "".join(f".byte 0x{v:02x}\n" for v in code))
            subprocess.run(["clang", "-arch", arch, "-c", asm, "-o", obj], check=True)
            decoded = subprocess.check_output(["otool", "-tv", obj], text=True)
            instructions = decoded.split("\n", 1)[1]
            assert not re.search(r"\s(?:bl|blr|callq?)\s", instructions), "unexpected call"
            assert re.search(r"\sretq?\b", instructions), "missing leaf return"
            print(instructions.rstrip())
    assert seen == set(traced)
