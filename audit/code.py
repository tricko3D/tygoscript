import hashlib
import pathlib
import struct
import tempfile
import subprocess
import sys
import os

binary = pathlib.Path(sys.argv[1]).resolve()
source = pathlib.Path(sys.argv[2]).resolve()

def unpack(path):
    data = path.read_bytes()
    assert hashlib.sha256(path.name.encode() + data[32:]).digest() == data[:32]
    if path.suffix in (".0", ".1"):
        count, = struct.unpack_from("<I", data, 32)
        offset = 36 + count * 8
        yield path.name, data[36:offset], data[offset:]
        return
    assert data[32:40] == b"TYGOA64\x01"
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
                yield f"{name}.{tier} score={score}", data[offset:end], data[end:end+size]
            offset = end + size
    assert offset == len(data)

with tempfile.TemporaryDirectory() as work:
    cache = pathlib.Path(work)
    trace = dict(os.environ, TYGO_CACHE=str(cache), TYGO_TRACE="1", TYGO_TIER="auto")
    for run in range(2):
        result = subprocess.run([binary, "run", source], cwd=work, env=trace, capture_output=True, text=True, check=True)
        print(f"Execution {run + 1}")
        print(result.stderr.strip())
        assert result.stdout == "4950\n" * 10
        assert f"sum tier=1" in result.stderr and f"cache={str(run > 0).lower()}" in result.stderr
    for path in sorted(cache.iterdir()):
        if path.suffix not in (".0", ".1", ".tgc"):
            continue
        for name, table, code in unpack(path):
            entries = dict(struct.iter_unpack("<II", table))
            assert 0 in entries and all(pos % 4 == 0 and pos < len(code) for pos in entries.values())
            print(f"{name}  {len(code)} bytes  entry offsets {dict(sorted(entries.items()))}")
            asm = cache / "dump.s"
            obj = cache / "dump.o"
            asm.write_text(".text\n_start:\n" + "".join(f".long 0x{v:08x}\n" for v, in struct.iter_unpack("<I", code)))
            subprocess.run(["clang", "-c", asm, "-o", obj], check=True)
            decoded = subprocess.check_output(["otool", "-tv", obj], text=True)
            print(decoded.split("\n", 1)[1])
