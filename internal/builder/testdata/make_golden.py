"""Writes golden.json from the prototype. Run from the repository root:

    python3 -I internal/builder/testdata/make_golden.py planning/reference internal/builder/testdata/golden.json
"""
import json, random, sys, tempfile

ref, out = sys.argv[1], sys.argv[2]
src = open(ref + "/gen.py").read().split("def run(cases,nm)")[0]
ns = {}
with tempfile.TemporaryDirectory() as empty:
    sys.argv = ["gen.py", empty, ref + "/m.py"]
    exec(src, ns)
hx, build = ns["hx"], ns["build"]
u = random.Random(2).uniform


def bg(lo, hi): return hx(u(lo, hi), u(0, .06), u(0, 360))
def accent(dark): return hx(u(.65, .85) if dark else u(.40, .55), u(.08, .20), u(0, 360))


cases = [("1a1b26", ["7aa2f7"]), ("fbf1c7", ["b57614"]), ("282a36", ["ff79c6", "50fa7b"]),
         ("ffffff", ["0969da", "cf222e"]), ("000000", ["ff0000"])]
for lo, hi, dark, n in ((.10, .33, 1, 1), (.10, .33, 1, 2), (.88, 1, 0, 1), (.88, 1, 0, 2), (.40, .70, 1, 1)):
    cases += [(bg(lo, hi), [accent(dark) for _ in range(n)]) for _ in range(200)]
rows = []
for b, a in cases:
    P, good, _, n, dark = build(b, a)
    rows.append({"bg": b, "accents": a, "colors": [P[k] for k in (1, 2, 3, 4, 5, 6, 8, 9, 10, 11, 12, 13, 14)],
                 "text": P["fg"], "good": bool(good), "n": n, "dark": bool(dark)})
with open(out, "w") as f:
    f.write("[\n" + ",\n".join(json.dumps(r) for r in rows) + "\n]\n")
