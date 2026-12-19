#!/usr/bin/env python3
# Taalcontrole bij het bouwen: elke tekst die op het scherm kan komen, moet in
# elke taal een vertaling hebben. Ontbreekt er een, dan stopt de build.
#
#   python3 tools/taalcheck.py ui en de
#
# Wat geen vertaling nodig heeft (roepnamen, eenheden, merknamen, getallen)
# staat in ui/talen-negeer.txt, één tekst per regel.
import json, os, re, subprocess, sys
from html.parser import HTMLParser

ui, talen = sys.argv[1], sys.argv[2:]
norm = lambda s: re.sub(r"\s+", " ", s).strip()

class P(HTMLParser):
    def __init__(s):
        super().__init__(); s.stapel = []; s.uit = []
    def handle_starttag(s, t, a):
        a = dict(a)
        noi = ("data-noi18n" in a) or (s.stapel and s.stapel[-1][1])
        if t not in ("br", "img", "input", "meta", "link", "hr", "source", "wbr"):
            s.stapel.append((t, noi or t in ("script", "style")))
        if not noi:
            for k in ("title", "placeholder"):
                if a.get(k): s.uit.append(norm(a[k]))
    def handle_startendtag(s, t, a):
        a = dict(a)
        if not (s.stapel and s.stapel[-1][1]):
            for k in ("title", "placeholder"):
                if a.get(k): s.uit.append(norm(a[k]))
    def handle_endtag(s, t):
        for i in range(len(s.stapel) - 1, -1, -1):
            if s.stapel[i][0] == t:
                del s.stapel[i:]; break
    def handle_data(s, d):
        if not (s.stapel and s.stapel[-1][1]) and d.strip(): s.uit.append(norm(d))

p = P(); p.feed(open(os.path.join(ui, "index.html"), encoding="utf-8").read())
teksten = set(p.uit)
# teksten die het script zelf op het scherm zet, via T() en Tf()
js = open(os.path.join(ui, "app.js"), encoding="utf-8").read()
for m in re.finditer(r'\bTf?\(\s*"((?:[^"\\]|\\.)*)"', js):
    teksten.add(norm(json.loads('"' + m.group(1) + '"')))

# alleen wat letters heeft
teksten = {t for t in teksten if re.search(r"[A-Za-zÀ-ÿ]{2}", t)
           and not re.match(r"^KOGGE (Chat|Monitor) [0-9.]+", t)}  # versieregel
negeer = set()
pn = os.path.join(ui, "talen-negeer.txt")
if os.path.exists(pn):
    negeer = {norm(r) for r in open(pn, encoding="utf-8") if r.strip() and not r.startswith("#")}

wb = json.loads(subprocess.check_output(["node", "-e", """
const fs=require('fs');const src=fs.readFileSync(process.argv[1],'utf8');
const m=src.match(/const TALEN = (\\{[\\s\\S]*?\\n\\});/);
process.stdout.write(JSON.stringify(eval('('+m[1]+')')));""", os.path.join(ui, "talen.js")]))

fout = 0
for taal in talen:
    mis = sorted(t for t in teksten if t not in negeer and t not in wb.get(taal, {}))
    for t in mis:
        print(f"  [{taal}] geen vertaling: {t[:110]}")
    fout += len(mis)
if fout:
    print(f"taalcontrole: {fout} vertaling(en) ontbreken. Vul ze aan in talen.js, of zet de tekst in talen-negeer.txt.")
    sys.exit(1)
print(f"taalcontrole: {len(teksten)} teksten, alle vertaald in {', '.join(talen)}")
