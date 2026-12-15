import os
import pathlib
import subprocess
import sys
import tempfile

binary = pathlib.Path(sys.argv[1]).resolve()
counter = "class A{x:i64;inc(){this.x++;}}"
cases = [
    ("conditional assignment", counter + """
     function choose(flag:bool):i64{let a=A(1);if(flag){a=A(2);}return a.x;}
     function main(){print(choose(false));print(choose(true));}""", "1\n2", None),
    ("read then replace", counter + """
     function main(){let a=A(1);a.inc();print(a.x);a=A(2);print(a.x);}""", "2\n2", None),
    ("rebind in a loop", counter + """
     function main(){let a=A(0);for(let i=0;i<3;i++){a.inc();print(a.x);a=A(i+10);}print(a.x);}""",
     "1\n11\n12\n12", None),
    ("parameter assignment", counter + """
     function rebind(a:A,flag:bool):i64{a.inc();if(flag){a=A(4);}return a.x;}
     function main(){let obj=A(0);print(rebind(obj,false));print(rebind(obj,true));print(obj.x);}""",
     "1\n4\n2", None),
    ("class aliases", counter + """
     function main(){let a=A(0);let b=a;let c=b;for(let i=0;i<4000;i++){b.inc();a.inc();c.inc();}print(a.x);}""",
     "12000", None),
    ("struct copies", """
     struct S{x:i64;inc(){this.x++;}}
     function main(){let a=S(0);let b=a;let c=b;for(let i=0;i<4000;i++){b.inc();c.inc();}print(a.x);print(b.x);}""",
     "0\n4000", None),
    ("closure name scopes", """
     function main(){let x=2;let f=()=>{let x=5;return x;};
     let g=()=>match(Some(6)){Some(x)=>x,None=>x};print(f());print(g());}""", "5\n6", None),
    ("exact f32 conversion", """
     function main(){let i:i64=4611686293305294849;print(f32(i)==f32(number(i)));}""", "true", None),
    ("dependent constraint", """
     interface V<T>{value:T;}struct C<T>{value:T;}
     function read<T,U extends V<T>>(x:U):T{return x.value;}
     function main(){print(read(C<i16>(42)));}""", "42", None),
    ("numeric set", """
     function dot<T extends i32|f32>(a:T,b:T):T{return a*b;}
     function main(){print(dot<i32>(6,7));print(dot<f32>(6,7));}""", "42\n42", None),
    ("uninstantiated numeric", "function bad<T extends i32|f32>(v:T):T{return v&v;}", None, "integer required"),
    ("constructor continue", """
     class A{v:string;constructor(){for(let i=0;i<1;i+=len(this.v)){continue;}this.v="";}}""",
     None, "uninitialized field v"),
    ("trailing compound token", "function main(){let n=1;n++", None, "unexpected end"),
    ("invalid closure assignment", "function f(){const x=1;let y=()=>{x=2;};}", None, "assignment to constant"),
    ("old launch keyword", "function f(){}function main(){go f();}", None, "unknown binding go"),
]
failed = 0
with tempfile.TemporaryDirectory() as work:
    path = pathlib.Path(work) / "case.tg"
    for name, program, output, error in cases:
        path.write_text(program)
        modes = ["0", "1", "auto"] if error is None else ["check"]
        for mode in modes:
            env = dict(os.environ, TYGO_TIER="auto" if error else mode, TYGO_CACHE="off", GOMAXPROCS="2")
            for key in ("TYGO_TRACE", "TYGO_HOT_LOOP", "TYGO_PACKED_ROWS"):
                env.pop(key, None)
            try:
                result = subprocess.run([binary, "check" if error else "run", path.name], cwd=work, env=env,
                                        text=True, capture_output=True, timeout=4)
                if error is None:
                    valid = result.returncode == 0 and result.stdout == output + "\n"
                else:
                    valid = result.returncode == 1 and result.stderr.startswith("tygo: case.tg:") and error in result.stderr
                observed = result.stderr.strip() or result.stdout.strip()
            except subprocess.TimeoutExpired:
                valid = False
                observed = "timeout"
            failed += int(not valid)
            print(f"{'ok' if valid else 'FAIL':<5} {name:26} {mode:5} {observed!r}")
print(f"{failed} failures in {len(cases)} cases")
sys.exit(bool(failed))
