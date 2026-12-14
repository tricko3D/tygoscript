import os
import pathlib
import subprocess
import sys
import tempfile

binary = pathlib.Path(sys.argv[1]).resolve()
cases = [
    ("empty hot frame", "run", "function empty(){} function main(){let i=0;while(i<9){empty();i=i+1}print(i)}", "9"),
    ("generic retokenization", "run", "function f<T>(x:T):T{let a:Option<T>=Some(x);return a??x} function main(){print(f(2));print(f(true))}", "2\ntrue"),
    ("signed zero", "run", "function main(){print(1.0 / -0.0)}", "-Inf"),
    ("exact number minimum", "run", "function main(){let x:number=-9223372036854775808;print(x+9223372036854775807)}", "-1"),
    ("numeric equality", "run", "function main(){let x:number=9007199254740993;print(x==9007199254740992.0)}", "false"),
    ("adaptive remainder", "run", "function main(){let x:number=1;print(x%0)}", "NaN"),
    ("hexadecimal", "run", "function main(){print(0xDEAD)}", "57005"),
    ("f32 literal overflow", "check", "function main(){let x:f32=1e40}", "reject"),
    ("separated operators", "check", "function main(){assert(1 = = 1)}", "reject"),
    ("illegal type application", "check", "function main(){print<bool>(1)}", "reject"),
    ("invalid construction", "check", "function main(){new assert(true)}", "reject"),
    ("uninstantiated body", "check", "function broken<T>(x:T):i64{return undefined} function main(){}", "reject"),
    ("recursive struct", "check", "struct Cycle { v:Cycle; } function main(){}", "reject"),
    ("generic alias", "check", "function f<T>(v:T):T{return v} function main(){let x=f<i64>(false)}", "reject"),
    ("negated property", "run", "struct P{x:i64;} function main(){let p=P(5);print(-p.x)}", "-5"),
    ("empty return expression", "check", "function main(){return 1}", "reject"),
    ("struct private forgery", "check", "class A{private v:i64;}interface W{v:i64;} function main(){let x:W=A(1)}", "reject"),
    ("optional absent lazy", "run", "function main(){let x=Some(7);print(x??(1/0))}", "7"),
    ("array element literal", "check", "function main(){let x=array<i32>(3);put(x,1,7)}", "accept"),
    ("undefined binding", "check", "function fake(){ } function main(){let x=undefined}", "reject"),
    ("child failure blocked root", "run", "function fail(){assert(false)} function main(){let q=channel<i64>(0);coro fail();recv(q)}", "fault"),
    ("root failure blocked child", "run", "function wait(q:Channel<i64>){recv(q)} function main(){let q=channel<i64>(0);coro wait(q);assert(false)}", "fault"),
    ("deadlock", "run", "function main(){let q=channel<i64>(0);recv(q)}", "fault"),
    ("invalid unlock", "run", "function main(){let m=mutex();unlock(m)}", "fault"),
    ("structural interface dispatch", "run", "interface A{a:i64} struct B{b:i64;a:i64} function f(x:A):i64{return x.a} function main(){print(f(B(1,2)))}", "2"),
]
failed = 0
with tempfile.TemporaryDirectory() as work:
    root = pathlib.Path(work)
    for i, (name, action, src, want) in enumerate(cases):
        file = root / "probe.tg"
        file.write_text(src)
        env = dict(os.environ, TYGO_CACHE=str(root / str(i)), GOMAXPROCS="2")
        try:
            p = subprocess.run([binary, action, file.name], cwd=root, env=env, text=True, capture_output=True, timeout=2)
            result = p.stdout.strip() if p.returncode == 0 else p.stderr.splitlines()[0] if p.stderr else f"exit {p.returncode}"
            if want in {"reject", "fault"}:
                ok = p.returncode == 1 and result.startswith("tygo:") and "runtime error" not in result
            elif want == "accept":
                ok = p.returncode == 0
            else:
                ok = p.returncode == 0 and result == want
        except subprocess.TimeoutExpired:
            result = "TIMEOUT"
            ok = False
        print(f"{'ok' if ok else 'FAIL':<5} {name:32} expected {want!r:<12} got {result!r}", flush=True)
        failed += int(not ok)
print(f"{failed} failures in {len(cases)} probes")
sys.exit(bool(failed))
