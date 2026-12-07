#!/usr/bin/env python3
"""Draws .github/assets/how-it-works.svg for the README. Run: python3 tools/how-it-works.py"""
import base64, pathlib
F = pathlib.Path(__file__).resolve().parents[1]/"internal/render/fonts"
def face(fam, file, w):
    b = base64.b64encode((F/file).read_bytes()).decode()
    return f'@font-face{{font-family:"{fam}";font-weight:{w};src:url(data:font/woff2;base64,{b}) format("woff2")}}'
css = "".join([face("BS","BigShouldersDisplay-Bold.woff2",700), face("BS","BigShouldersDisplay-Black.woff2",900),
               face("IS","InstrumentSans-Regular.woff2",400), face("IS","InstrumentSans-SemiBold.woff2",600)])
NAVY, CHALK, HI, PINK, YEL, CYAN, DIM, SEC = "#0C1838","#EAF0FB","#FF5B14","#FF3D8B","#FFE14D","#1D3FA8","#56638A","#B9C3DE"
W, H = 1200, 600
o = []
a = o.append
a(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" role="img" aria-label="builderwrapped reads Claude Code, Codex, OpenCode, git repos and shell history on your computer, keeps only timestamps, counts and sizes, writes a story, sheets and numbers to ~/builderwrapped, and opens the story in your browser. No network calls.">')
a(f'<style>{css}.h{{font:700 15px BS;letter-spacing:.14em;fill:{SEC}}}.t{{font:700 25px BS;fill:{CHALK}}}.p{{font:400 15px IS;fill:{SEC}}}.b{{font:400 16px IS;fill:{CHALK}}}</style>')
a(f'<defs><pattern id="g" width="40" height="40" patternUnits="userSpaceOnUse"><path d="M40 0H0V40" fill="none" stroke="{CHALK}" stroke-opacity=".05"/></pattern>'
  f'<marker id="ar" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M0 0L10 5L0 10z" fill="{CHALK}"/></marker>'
  f'<marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M0 0L10 5L0 10z" fill="{HI}"/></marker></defs>')
a(f'<rect width="{W}" height="{H}" fill="{NAVY}"/><rect width="{W}" height="{H}" fill="url(#g)"/>')
for x,y in [(24,24),(W-24,24),(24,H-24),(W-24,H-24)]:
    a(f'<path d="M{x-14} {y}H{x+14}M{x} {y-14}V{y+14}" stroke="{CHALK}" stroke-width="2"/>')
a(f'<text class="h" x="56" y="40">WHAT BUILDERWRAPPED READS</text>')
a(f'<circle cx="{W-262}" cy="35" r="5" fill="{HI}"/><text class="h" x="{W-250}" y="40">NO NETWORK CALLS</text>')
# computer boundary
a(f'<rect x="40" y="70" width="890" height="490" fill="none" stroke="{DIM}" stroke-width="2" stroke-dasharray="10 8"/>')
a(f'<text class="h" x="60" y="98" fill="{SEC}">ON YOUR COMPUTER</text>')
# sources
src = [("Claude Code","~/.claude"),("Codex","~/.codex"),("OpenCode","~/.local/share/opencode"),
       ("git repos","~/code, ~/dev… and agent folders"),("shell history","zsh, bash, fish, PowerShell")]
cx, cy = 470, 320
for i,(t,p) in enumerate(src):
    y = 120 + i*86
    a(f'<rect x="64" y="{y}" width="300" height="68" fill="{NAVY}" stroke="{CHALK}" stroke-width="2"/>')
    a(f'<text class="t" x="82" y="{y+31}">{t}</text><text class="p" x="82" y="{y+54}">{p}</text>')
    my = y+34
    a(f'<path d="M364 {my}C410 {my} 410 {cy} {cx-6} {cy}" fill="none" stroke="{CHALK}" stroke-width="2" marker-end="url(#ar)"/>')
# core
a(f'<rect x="{cx}" y="{cy-82}" width="200" height="164" fill="{HI}"/>')
a(f'<text x="{cx+100}" y="{cy-36}" text-anchor="middle" style="font:900 27px BS;fill:{NAVY}">builderwrapped</text>')
a(f'<rect x="{cx+25}" y="{cy-24}" width="150" height="3" fill="{NAVY}"/>')
for j,l in enumerate(["keeps timestamps,","counts and sizes.","Never prompt","or code text."]):
    a(f'<text x="{cx+100}" y="{cy+6+j*20}" text-anchor="middle" style="font:{"600" if j<2 else "400"} 15px IS;fill:{NAVY}">{l}</text>')
# outputs
ox = 724
a(f'<path d="M{cx+200} {cy}H{ox-8}" stroke="{CHALK}" stroke-width="2" marker-end="url(#ar)"/>')
a(f'<text class="t" x="{ox}" y="{cy-118}">~/builderwrapped/</text>')
outs = [(CYAN,CHALK,"story",".html"),(PINK,NAVY,"sheets",".svg"),("#F4F6FB",NAVY,"numbers",".json")]
for k,(bg,ink,n,e) in enumerate(outs):
    y = cy-96 + k*66
    rot = [-2,1.5,-1][k]
    a(f'<g transform="rotate({rot} {ox+80} {y+28})"><rect x="{ox}" y="{y}" width="160" height="56" fill="{bg}"/>'
      f'<rect x="{ox+6}" y="{y+6}" width="148" height="44" fill="none" stroke="{ink}" stroke-opacity=".55" stroke-width="1.5"/>'
      f'<text x="{ox+18}" y="{y+37}" style="font:900 24px BS;fill:{ink}">{n}<tspan style="font:700 20px BS">{e}</tspan></text></g>')
a(f'<text class="p" x="{ox}" y="{cy+128}">change it with --out</text>')
# browser (outside)
bx, by = 962, cy-90
a(f'<path d="M{ox+168} {cy}H{bx-8}" stroke="{HI}" stroke-width="2.5" marker-end="url(#ah)"/>')
a(f'<rect x="{bx}" y="{by}" width="206" height="180" fill="{NAVY}" stroke="{CHALK}" stroke-width="2"/>')
a(f'<path d="M{bx} {by+28}H{bx+206}" stroke="{CHALK}" stroke-width="2"/>')
for d in range(3): a(f'<circle cx="{bx+16+d*14}" cy="{by+14}" r="4" fill="{[HI,YEL,DIM][d]}"/>')
a(f'<text class="t" x="{bx+18}" y="{by+66}">your browser</text>')
for j,l in enumerate(["Save the sheets you like","as PNG or video.","Post them yourself:","nothing is posted for you."]):
    a(f'<text class="b" x="{bx+18}" y="{by+96+j*20}" style="font-size:14.5px">{l}</text>')
a('</svg>')
(pathlib.Path(__file__).resolve().parents[1]/".github/assets/how-it-works.svg").write_text("".join(o))
