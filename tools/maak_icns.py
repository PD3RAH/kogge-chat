#!/usr/bin/env python3
"""Maakt een macOS-pictogram (.icns) uit kogge.ico: de grootste afbeelding
wordt geschaald naar de PNG-maten die macOS wil. Gebruik:
    python3 tools/maak_icns.py res/kogge.ico build/kogge.icns
"""
import io, struct, sys
from PIL import Image

src, dst = sys.argv[1], sys.argv[2]
ico = Image.open(src)
grootste = max(ico.info.get("sizes", [ico.size]))
ico.size = grootste
basis = ico.convert("RGBA")
soorten = [(b"ic07", 128), (b"ic08", 256), (b"ic09", 512), (b"ic10", 1024),
           (b"ic11", 32), (b"ic12", 64), (b"ic13", 256), (b"ic14", 512)]
delen = b""
for code, maat in soorten:
    buf = io.BytesIO()
    basis.resize((maat, maat), Image.LANCZOS).save(buf, "PNG")
    data = buf.getvalue()
    delen += code + struct.pack(">I", len(data) + 8) + data
open(dst, "wb").write(b"icns" + struct.pack(">I", len(delen) + 8) + delen)
print(dst, "van", grootste)
