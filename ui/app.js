"use strict";
// KOGGE — gebruikersinterface. © Richard A. Hendriksen, PD3RAH (MIT)
const $ = s => document.querySelector(s), $$ = s => [...document.querySelectorAll(s)];
const WFMAX = 3000; let BW = 49;
let S = {}, cfg = null, devs = null;
let qsoLog = [], chatFreq = 1000, txFreq = 0, heardMarks = [];
// Na "Wissen" verdwijnen de wimpels van wie al gehoord was; een station dat
// daarna opnieuw gehoord wordt, krijgt weer een wimpel.
let wimpelsWeg = 0;
try { wimpelsWeg = +(sessionStorage.getItem("koggeWimpelsWeg") || 0); } catch (e) { }
function wisWimpels() {
  wimpelsWeg = Date.now();
  try { sessionStorage.setItem("koggeWimpelsWeg", String(wimpelsWeg)); } catch (e) { }
  drawOverlay();
}

// ------------------------------------------------------------ helpers
async function api(cmd, data = {}) {
  try {
    const r = await fetch("/api/cmd", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ cmd, ...data }) });
    const j = await r.json();
    // "OK:..." is een geslaagde opdracht met een mededeling erbij
    if (!j.ok && /^OK:/.test(j.msg || "")) { j.ok = true; j.msg = j.msg.slice(3); }
    if (!j.ok && j.msg) toast(j.msg, "err");
    return j;
  } catch (e) { toast("Geen verbinding met KOGGE-kern", "err"); }
}
let laatsteFout = "";
function toast(t, cls = "") {
  if (cls === "err" && t) laatsteFout = String(t);
  t = typeof T === "function" ? T(t) : t; // meldingen volgen de taal
  const d = document.createElement("div");
  d.className = "toast " + cls; d.textContent = t;
  $("#toasts").appendChild(d);
  setTimeout(() => d.remove(), 6000);
}
const esc = s => String(s).replace(/[&<>"]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const fmtUtc = u => u ? `${u.slice(0, 2)}:${u.slice(2, 4)}:${u.slice(4, 6)}` : "";
const fmtDial = hz => { if (!hz) return "--.---.---"; const s = String(Math.round(hz)).padStart(8, "0"); return `${s.slice(0, -6)}.${s.slice(-6, -3)}.${s.slice(-3)}`; };
const sgn = v => (v >= 0 ? "+" : "") + v;
function gridLL(g) {
  if (!g) return null; g = g.toUpperCase();
  if (!/^[A-R]{2}[0-9]{2}/.test(g)) return null;
  let lon = (g.charCodeAt(0) - 65) * 20 - 180 + (+g[2]) * 2, lat = (g.charCodeAt(1) - 65) * 10 - 90 + (+g[3]);
  if (/^[A-R]{2}[0-9]{2}[A-X]{2}/.test(g)) { lon += (g.charCodeAt(4) - 65) * (2 / 24) + 1 / 24; lat += (g.charCodeAt(5) - 65) / 24 + 0.5 / 24; }
  else { lon += 1; lat += 0.5; }
  return [lat, lon];
}
// Afstand in de eenheid die je in Weergave kiest. Die keuze blijft in dit
// venster staan en gaat niet langs de instellingen van de kern.
function eenheid() { try { return localStorage.getItem("koggeEenheid") === "mi" ? "mi" : "km"; } catch (e) { return "km"; } }
function fmtAfstand(km) {
  if (km == null) return "";
  const mi = eenheid() === "mi", v = mi ? km * 0.621371 : km;
  return (v < 10 ? v.toFixed(1).replace(".", ",") : Math.round(v).toLocaleString("nl-NL")) + (mi ? " mi" : " km");
}
function afstandNaar(grid) {
  const mijn = S.myGrid || (cfg && cfg.myGrid);
  const db = grid && mijn ? distBear(mijn, grid) : null;
  return db ? { tekst: fmtAfstand(db[0]), km: db[0], br: db[1] } : null;
}
function distBear(a, b) {
  const p = gridLL(a), q = gridLL(b); if (!p || !q) return null;
  const r = Math.PI / 180, f1 = p[0] * r, f2 = q[0] * r, dl = (q[1] - p[1]) * r;
  const km = 6371 * Math.acos(Math.min(1, Math.max(-1, Math.sin(f1) * Math.sin(f2) + Math.cos(f1) * Math.cos(f2) * Math.cos(dl))));
  const br = (Math.atan2(Math.sin(dl) * Math.cos(f2), Math.cos(f1) * Math.sin(f2) - Math.sin(f1) * Math.cos(f2) * Math.cos(dl)) / r + 360) % 360;
  return [Math.round(km), Math.round(br)];
}
const arrowSvg = deg => `<span class="arrow" style="transform:rotate(${deg}deg)"><svg viewBox="0 0 12 12"><path d="M6 0l4 8H7v4H5V8H2z"/></svg></span>`;
function snrColor(s) { return s >= -8 ? ["#14532d", "#86efac"] : s >= -14 ? ["#134e4a", "#5eead4"] : s >= -18 ? ["#78350f", "#fcd34d"] : ["#7f1d1d", "#fca5a5"]; }

// ------------------------------------------------------------ waterval
const wf = $("#wf"), wfx = wf.getContext("2d", { willReadFrequently: false });
const over = $("#wfOver"), ox = over.getContext("2d");
const scale = $("#wfScale"), sx = scale.getContext("2d");
const spec = $("#spec"), spx = spec.getContext("2d");
let lastRow = new Uint8Array(1024), specAvg = new Float32Array(1024);
let specSm = new Float32Array(1024), specFloor = null;
const row = document.createElement("canvas"); row.width = 1024; row.height = 1;
const rx = row.getContext("2d"); const rowImg = rx.createImageData(1024, 1);
let lut = new Uint8ClampedArray(256 * 3);
// De Elfsteden-schaal: van nachtblauw via blauw, violet en rood naar oranje
// en strogeel. De helderheid loopt over de hele schaal op (L* 9 → 95), dus
// sterker is altijd lichter, ook voor wie rood en groen slecht uit elkaar houdt.
const ELF = [[0, [11, 26, 51]], [1 / 6, [29, 95, 168]], [2 / 6, [106, 84, 184]], [3 / 6, [185, 71, 142]],
  [4 / 6, [232, 97, 12]], [5 / 6, [246, 165, 49]], [1, [253, 240, 184]]];
function elfKleur(v) {
  v = Math.min(1, Math.max(0, v));
  let k = 0; while (k < ELF.length - 2 && v > ELF[k + 1][0]) k++;
  const [p0, c0] = ELF[k], [p1, c1] = ELF[k + 1], t = (v - p0) / (p1 - p0);
  return c0.map((x, j) => Math.round(x + (c1[j] - x) * t));
}
// Kleur voor een rapport: -24 dB is blauw, +16 dB strogeel. Het donkerste
// stuk van de schaal slaan we over; dat is de kleur van de waterval zelf.
function snrKleur(snr) {
  const t = Math.min(1, Math.max(0, ((snr || 0) + 24) / 40));
  const c = elfKleur(1 / 6 + t * (5.5 / 6 - 1 / 6));
  const lum = (0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]) / 255;
  return { bg: `rgb(${c.join(",")})`, rgb: c, fg: lum > 0.45 ? "#0b1a33" : "#ffffff" };
}
// Themakleuren voor de tekenvlakken, gelezen uit de stijlplaat zodat dag en
// nacht op één plek gedefinieerd blijven.
let K = {};
function leesKleuren() {
  const cs = getComputedStyle(document.body), g = n => cs.getPropertyValue("--" + n).trim();
  K = { sunk: g("sunk"), head: g("head"), line: g("line"), line2: g("line2"), dim: g("dim"), text: g("text"),
    accf: g("accf"), oranje: g("oranje"), red: g("red"), mono: g("mono"), sans: g("sans") };
}
const alfa = (hex, a) => /^#[0-9a-f]{6}$/i.test(hex) ? hex + Math.round(a * 255).toString(16).padStart(2, "0") : hex;
leesKleuren();
function buildLut() {
  const b = +$("#wfBright").value, c = +$("#wfContrast").value / 100;
  // Zelfde kleuren als de schaal, maar de ruis (onderste derde) blijft in het
  // donkere nachtblauw; anders kleurt de hele waterval blauw en vallen zwakke
  // signalen weg.
  const stops = [[0, ELF[0][1]], [0.26, [15, 42, 88]], [0.42, ELF[1][1]], [0.54, ELF[2][1]], [0.65, ELF[3][1]],
    [0.77, ELF[4][1]], [0.88, ELF[5][1]], [1, ELF[6][1]]];
  for (let i = 0; i < 256; i++) {
    let v = Math.min(1, Math.max(0, ((i - 60) * c + 60 + b) / 255));
    let k = 0; while (k < stops.length - 2 && v > stops[k + 1][0]) k++;
    const [p0, c0] = stops[k], [p1, c1] = stops[k + 1], t = (v - p0) / (p1 - p0);
    for (let j = 0; j < 3; j++) lut[i * 3 + j] = c0[j] + (c1[j] - c0[j]) * Math.min(1, Math.max(0, t));
  }
}
buildLut();
$("#wfBright").oninput = $("#wfContrast").oninput = () => { buildLut(); localStorage.wfb = $("#wfBright").value; localStorage.wfc = $("#wfContrast").value; };
try { if (localStorage.wfb) { $("#wfBright").value = localStorage.wfb; $("#wfContrast").value = localStorage.wfc; buildLut(); } } catch (e) { }

function sizeWf() {
  const st = wf.parentElement, dpr = window.devicePixelRatio || 1;
  const w = Math.max(100, Math.round(st.clientWidth * dpr)), h = Math.max(50, Math.round(st.clientHeight * dpr));
  if (wf.width !== w || wf.height !== h) {
    const old = document.createElement("canvas"); old.width = wf.width; old.height = wf.height;
    old.getContext("2d").drawImage(wf, 0, 0);
    wf.width = w; wf.height = h; wfx.fillStyle = "#0b1a33"; wfx.fillRect(0, 0, w, h);
    wfx.drawImage(old, 0, 0, w, old.height * (w / Math.max(1, old.width)));
  }
  over.width = w; over.height = h;
  scale.width = Math.round(scale.clientWidth * dpr); scale.height = Math.round(22 * dpr);
  spec.width = Math.round(spec.clientWidth * dpr); spec.height = Math.round(58 * dpr);
  drawSpec();
  drawOverlay();
}
function wfLine(b64) {
  const bin = atob(b64), d = rowImg.data;
  for (let i = 0; i < 1024; i++) { const v = bin.charCodeAt(i) * 3; d[i * 4] = lut[v]; d[i * 4 + 1] = lut[v + 1]; d[i * 4 + 2] = lut[v + 2]; d[i * 4 + 3] = 255; lastRow[i] = bin.charCodeAt(i);
    specAvg[i] = specAvg[i] * 0.86 + lastRow[i] * 0.14; }
  drawSpec();
  rx.putImageData(rowImg, 0, 0);
  const w = wf.width, h = wf.height, dpr = window.devicePixelRatio || 1, step = Math.max(1, Math.round(dpr));
  wfx.drawImage(wf, 0, 0, w, h - step, 0, step, w, h - step);
  wfx.imageSmoothingEnabled = true;
  wfx.drawImage(row, 0, 0, 1024, 1, 0, 0, w * 1024 / 1024 * (3000 / 3000), step);
}
// Tijdens het zenden stuurt het programma geen meting (de set dempt zijn
// ontvanger, dat gaf vroeger felle strepen) maar een TX-regel: een rustige
// donkere regel met een rode markering waar jij zendt.
function wfTxLine() {
  const w = wf.width, h = wf.height, dpr = window.devicePixelRatio || 1, step = Math.max(1, Math.round(dpr));
  wfx.drawImage(wf, 0, 0, w, h - step, 0, step, w, h - step);
  wfx.fillStyle = "#081325"; wfx.fillRect(0, 0, w, step);
  const f = txFreq || chatFreq;
  if (f) {
    wfx.fillStyle = alfa(K.red, 0.85);
    wfx.fillRect(f / WFMAX * w, 0, Math.max(2, BW / WFMAX * w), step);
  }
}
// waterval wissen: beeld leeg, spectrum en ruisvloer opnieuw opbouwen
function wfWissen() {
  wfx.fillStyle = "#0b1a33"; wfx.fillRect(0, 0, wf.width, wf.height);
  specAvg.fill(0); lastRow.fill(0); specFloor = null;
  drawSpec();
}
// spectrumcurve boven de waterval, met de band waarin jij zendt eronder
function drawSpec() {
  const w = spec.width, h = spec.height, dpr = window.devicePixelRatio || 1;
  if (!w || !h) return;
  spx.fillStyle = "#0e2140"; spx.fillRect(0, 0, w, h);
  const band = (f, col) => { if (!f) return; spx.fillStyle = col; spx.fillRect(f / WFMAX * w, 0, BW / WFMAX * w, h); };
  band(chatFreq, alfa(K.oranje, 0.12));
  if (txFreq && Math.abs(txFreq - chatFreq) > 1) band(txFreq, alfa(K.red, 0.12));
  spx.strokeStyle = "#1d3558"; spx.lineWidth = 1;
  for (let f = 500; f < WFMAX; f += 500) {
    const x = Math.round(f / WFMAX * w) + .5;
    spx.beginPath(); spx.moveTo(x, 0); spx.lineTo(x, h); spx.stroke();
  }
  // over een paar naburige bins uitsmeren: de ruisvloer wordt glad en een
  // signaal blijft als bult staan
  const sm = specSm;
  for (let i = 0; i < 1024; i++) {
    let a = 0, n = 0;
    for (let k = -3; k <= 3; k++) { const j = i + k; if (j >= 0 && j < 1024) { a += specAvg[j]; n++; } }
    sm[i] = a / n;
  }
  // vaste schaal boven de ruisvloer (de mediaan): ruis blijft laag en vlak,
  // een signaal steekt er echt bovenuit
  const samp = [];
  for (let i = 0; i < 1024; i += 8) samp.push(sm[i]);
  samp.sort((a, b) => a - b);
  const med = samp[samp.length >> 1];
  specFloor = specFloor === null ? med : specFloor * 0.85 + med * 0.15;
  const base = specFloor - 5, span = 105;
  const yOf = i => h - Math.max(0, Math.min(1, (sm[i] - base) / span)) * (h - 4 * dpr);
  spx.beginPath();
  spx.moveTo(0, h);
  for (let i = 0; i < 1024; i++) spx.lineTo(i / 1024 * w, yOf(i));
  spx.lineTo(w, h); spx.closePath();
  spx.fillStyle = "#8dbbf02e"; spx.fill();
  spx.strokeStyle = "#8dbbf0"; spx.lineWidth = 1.3 * dpr;
  spx.beginPath();
  for (let i = 0; i < 1024; i++) { const x = i / 1024 * w, y = yOf(i); i ? spx.lineTo(x, y) : spx.moveTo(x, y); }
  spx.stroke();
}

function drawOverlay() {
  const w = over.width, h = over.height, dpr = window.devicePixelRatio || 1;
  ox.clearRect(0, 0, w, h);
  const mark = (f, col, fill) => {
    const x0 = f / WFMAX * w, x1 = (f + BW) / WFMAX * w;
    ox.fillStyle = fill; ox.fillRect(x0, 0, x1 - x0, h);
    ox.strokeStyle = col; ox.lineWidth = 1.5 * dpr; ox.setLineDash([5 * dpr, 4 * dpr]);
    ox.beginPath(); ox.moveTo(x0, 0); ox.lineTo(x0, h); ox.moveTo(x1, 0); ox.lineTo(x1, h); ox.stroke(); ox.setLineDash([]);
  };
  // Waar stations gehoord zijn: een zwaluwstaartwimpel met roepnaam en
  // rapport, in de kleur van dat rapport op de Elfsteden-schaal. Hoe langer
  // geleden, hoe vager.
  ox.font = `700 ${Math.round(11.5 * dpr)}px ${K.mono}`; ox.fontStretch = "semi-condensed"; ox.textBaseline = "middle";
  const wh = 19 * dpr, inkeping = 8 * dpr;
  // wimpels die elkaar zouden overlappen schuiven een rij omlaag
  const rijen = [];
  for (const m of heardMarks.filter(m => m.t > wimpelsWeg).sort((a, b) => a.freq - b.freq)) {
    const x0 = m.freq / WFMAX * w, x1 = (m.freq + BW) / WFMAX * w;
    const fade = Math.max(0.3, 1 - m.ago / 900), k = snrKleur(m.snr);
    ox.globalAlpha = fade;
    ox.fillStyle = `rgba(${k.rgb.join(",")},0.10)`; ox.fillRect(x0, 0, x1 - x0, h);
    ox.strokeStyle = k.bg; ox.lineWidth = 1.5 * dpr;
    ox.beginPath(); ox.moveTo(x0, 0); ox.lineTo(x0, h); ox.stroke();
    const lab = `${m.call} ${sgn(m.snr)}`;
    const tw = ox.measureText(lab).width + 12 * dpr + inkeping;
    let r = 0; while (rijen[r] !== undefined && rijen[r] > x0) r++;
    rijen[r] = x0 + tw + 4 * dpr;
    const y = 3 * dpr + r * (wh + 3 * dpr);
    ox.fillStyle = k.bg;
    ox.beginPath(); ox.moveTo(x0, y); ox.lineTo(x0 + tw, y); ox.lineTo(x0 + tw - inkeping, y + wh / 2);
    ox.lineTo(x0 + tw, y + wh); ox.lineTo(x0, y + wh); ox.closePath(); ox.fill();
    ox.fillStyle = k.fg; ox.fillText(lab, x0 + 7 * dpr, y + wh / 2 + 0.5 * dpr);
  }
  ox.globalAlpha = 1;
  // waar wij zenden: oranje is jouw plek, rood een afwijkende zendplek
  if (txFreq && Math.abs(txFreq - chatFreq) > 1) mark(txFreq, alfa(K.red, 0.85), alfa(K.red, 0.08));
  if (chatFreq) mark(chatFreq, "#f07a2edd", "#f07a2e1a");
  // schaal
  const sw = scale.width, sh = scale.height;
  sx.fillStyle = "#0b1a33"; sx.fillRect(0, 0, sw, sh);
  sx.strokeStyle = "#3d5a80"; sx.fillStyle = "#c8d6ea"; sx.font = `${Math.round(10 * dpr)}px ${K.mono}`; sx.textBaseline = "top";
  for (let f = 0; f <= WFMAX; f += 100) {
    const x = Math.round(f / WFMAX * sw) + .5, big = f % 500 === 0;
    sx.beginPath(); sx.moveTo(x, sh); sx.lineTo(x, sh - (big ? 9 : 5) * dpr); sx.stroke();
    if (big && f > 0 && f < WFMAX) sx.fillText(f, x + 3 * dpr, 2 * dpr);
  }
  if (chatFreq) { sx.fillStyle = K.oranje; sx.fillRect(chatFreq / WFMAX * sw, sh - 4 * dpr, BW / WFMAX * sw, 4 * dpr); }
  if (txFreq && Math.abs(txFreq - chatFreq) > 1) { sx.fillStyle = K.red; sx.fillRect(txFreq / WFMAX * sw, sh - 4 * dpr, BW / WFMAX * sw, 4 * dpr); }
}
function wfFreq(ev) { const r = over.getBoundingClientRect(); return Math.round((ev.clientX - r.left) / r.width * WFMAX / 5) * 5; }
over.addEventListener("click", e => {
  const f = Math.max(300, Math.min(2400, wfFreq(e) - BW / 2));
  chatFreq = f; drawOverlay();
  api("chatFreq", { f }); toast(`Jouw CQ-frequentie: ${Math.round(f)} Hz`, "ok");
});
over.addEventListener("mousemove", e => { over.title = `${wfFreq(e)} Hz`; });
new ResizeObserver(sizeWf).observe($(".wfstack"));

// ------------------------------------------------------------ logboek
function renderLog() {
  $("#logBody").innerHTML = qsoLog.slice().reverse().map(q => `<tr><td>${esc(q.utc.slice(11))}</td><td><b>${esc(q.call)}</b></td><td>${esc(q.grid)}</td><td>${esc(q.sent)}</td><td>${esc(q.rcvd)}</td><td>${esc(q.band)}</td></tr>`).join("");
}

// ------------------------------------------------------------ status
let lastQsoDx = null;
// Voortgang van de uitzending: de server geeft begin en lengte, het venster
// laat de balk zelf vloeiend vollopen tot de volgende statusupdate.
let txVoort = null;
function zetTxVoortgang(tx, s) {
  if (!tx || !s.txDuur) {
    txVoort = null;
    $("#txBalk").classList.add("hidden");
    return;
  }
  const nieuw = !txVoort;
  txVoort = { begin: s.txBegin, duur: s.txDuur, tune: !!s.tuning };
  $("#txBalk").classList.remove("hidden");
  if (nieuw) requestAnimationFrame(tekenTxVoortgang);
}
function tekenTxVoortgang() {
  if (!txVoort) return;
  const ms = Math.max(0, Date.now() - txVoort.begin);
  const f = Math.min(1, ms / txVoort.duur);
  const pct = (f * 100).toFixed(1) + "%";
  $("#txBalkVul").style.width = pct;
  const rest = Math.max(0, Math.ceil((txVoort.duur - ms) / 1000));
  $("#txBalkTxt").textContent = Tf(txVoort.tune ? "Afstemmen · nog {0} s" : "Zenden · {0} van {1} s · nog {2} s",
    ...(txVoort.tune ? [rest] : [Math.min(Math.round(ms / 1000), Math.round(txVoort.duur / 1000)), Math.round(txVoort.duur / 1000), rest]));
  requestAnimationFrame(tekenTxVoortgang);
}

function onState(s) {
  toonGeenAudio(s);
  S = s;
  $("#clock").textContent = s.utc;
  if (s.bw && s.bw !== BW) { BW = s.bw; drawOverlay(); }
  $$("#widthSeg button").forEach(b => b.classList.toggle("on", b.dataset.m === s.mode));
  $("#widthChip").textContent = s.mode;
  const tx = s.transmitting || s.tuning;
  document.body.classList.toggle("zendt", !!tx);
  const lamp = $("#txLamp");
  lamp.className = "rxlamp" + (tx ? " on" : "");
  lamp.textContent = s.tuning ? "TUNE" : s.transmitting ? T("ZENDEN") : "RX";
  // Het streepje bovenaan is een zendlampje: vol en pulserend zolang er
  // wordt uitgezonden. De voortgang zelf staat in de balk onder de waterval.
  $("#progFill").classList.toggle("tx", tx);
  $("#progFill").style.width = tx ? "100%" : "0%";
  zetTxVoortgang(tx, s);
  const dtxt = fmtDial(s.dialHz).replace(/^0/, "");
  $("#dial").textContent = dtxt;
  $("#dial").classList.toggle("long", dtxt.length > 10); // 23 cm past anders niet
  const pill = $("#rigPill");
  // Drie standen, niet twee. Groen betekent: de set heeft geantwoord.
  // Oranje: de poort is open maar er komt (nog) niets terug - dat is precies
  // het geval waarin je NIET wilt lezen dat je verbonden bent.
  const wacht = !s.rigOK && !s.demo && !!s.rigStatus && s.rigStatus !== "geen CAT";
  $("#rigStatus").textContent = s.demo ? "demo-modus"
    : s.rigOK ? Tf("{0} verbonden", s.rigModel || "transceiver")
    : (s.rigStatus || "geen CAT");
  pill.classList.toggle("off", s.demo || (!s.rigOK && !wacht));
  pill.classList.toggle("wacht", wacht);
  const lv = Math.max(0, Math.min(100, (s.level + 60) / 60 * 100));
  $("#lvl").style.width = lv + "%"; $("#lvl").classList.toggle("hoog", lv > 85); $("#lvlTxt").textContent = (s.level > -100 ? s.level.toFixed(0) : "--") + " dB";
  $("#myCall").textContent = s.myCall || "—";
  if (document.activeElement !== $("#autoALC")) $("#autoALC").checked = !!s.autoALC;
  const aa = $("#autoALC");
  aa.disabled = s.rigOK && !s.rigALC;
  aa.closest("label").title = aa.disabled ? T("Deze set geeft geen ALC-meter via CAT; stel het zendniveau met de hand in") : "";
  const ai = $("#alcInfo");
  if (s.autoALC && s.alcInfo) { ai.textContent = s.alcInfo; ai.classList.remove("hidden"); }
  else ai.classList.add("hidden");
  $("#myGrid").textContent = s.myGrid || "";
  $("#identLine").textContent = `${T("actief:")} ${s.mode} · ${Math.round(s.bw)} Hz` +
    (chatState.state === "verbonden" ? ` · ${T("niveau")} ${chatState.level}`
      : chatState.state === "uitzenden" ? " · " + T("testuitzending bezig")
        : " · " + T("niet verbonden")) + bakenTekst(s.baken);
  if (s.post) {
    const bal = $("#postTel");
    bal.textContent = s.post.wacht;
    bal.classList.toggle("hidden", !s.post.wacht);
    vulWachtpaneel(s);
  }
  if (s.baken) {
    const b = s.baken;
    $("#bakenStand").textContent = !b.aan ? T("staat uit")
      : `${b.aantal} ${b.aantal === 1 ? T("baken deze sessie") : T("bakens deze sessie")}${b.laatste ? " · " + b.laatste : ""}`;
  }
  $("#demoBadge").classList.toggle("hidden", !s.demo);
  toonUpdate(s.update); toonNieuws(s.update);
  const verNaam = "KOGGE Chat " + s.versie + (s.fase ? " " + s.fase : "");
  if (s.versie && $("#verTxt").textContent !== verNaam) {
    $("#verTxt").textContent = verNaam;
  }
  $("#bandTxt").textContent = s.band || "—";
  const niet = s.bandNiet || [];
  $$("#bandRow button").forEach(b => {
    b.classList.toggle("on", b.dataset.b === s.band);
    // een band die de set weigerde: grijs, met uitleg bij de muis
    const n = niet.includes(b.dataset.b);
    b.classList.toggle("niet", n);
    b.title = n ? T("Deze band nam de transceiver niet aan") : b.dataset.b;
  });
  $("#btnTune").classList.toggle("on", s.tuning);
  if (document.activeElement !== $("#txLevel")) $("#txLevel").value = Math.round(s.txLevel * 100);
  toonRF(s.rf);
  $("#txLevelTxt").textContent = Math.round(s.txLevel * 100) + "%";
  drawMeters(s.meters || {}, tx);
  if (!knobDrag) knobAngle = ((s.dialHz || 0) % 1000) / 1000 * 360;
  $("#kmark").setAttribute("transform", `rotate(${knobAngle} 60 60)`);
}

// --- meters van de transceiver -------------------------------------------
// Na het zenden vallen PO, SWR, ALC en Id terug naar nul, en dan zie je nooit
// wat de set deed. Daarom blijft de laatste uitzending staan, vager, met de
// tijd erbij.
let laatsteTX = null;
function drawMeters(m, tx) {
  if (tx && m.OK) laatsteTX = { m: { ...m }, t: new Date() };
  const oud = !tx && !!laatsteTX;
  $("#meterBars").classList.toggle("oud", oud);
  $("#meterTijd").textContent = oud ? T("laatste uitzending") + " " +
    laatsteTX.t.toISOString().slice(11, 16) + " UTC" : "";
  const sv = m.OK ? (m.S || 0) + (m.Over || 0) / 60 * 9 : 0;   // S9+60dB = schaaleinde
  const frac = Math.max(0, Math.min(1, sv / 18));
  $("#needle").style.transform = `rotate(${-65 + frac * 130}deg)`;
  $("#sUnit").textContent = !m.OK ? "—" : (m.Over > 1 ? "S9+" + Math.round(m.Over / 10) * 10 : "S" + Math.round(m.S || 0));
  const bar = (id, vid, v, max, txt, hot) => {
    $(id).style.width = Math.max(0, Math.min(100, v / max * 100)) + "%";
    $(id).classList.toggle("hot", !!hot);
    $(vid).textContent = txt;
  };
  const sm = m;
  if (oud) m = laatsteTX.m;
  if (!m.OK) {
    for (const [i, v] of [["#barPO", "#valPO"], ["#barSWR", "#valSWR"], ["#barALC", "#valALC"], ["#barId", "#valId"]])
      bar(i, v, 0, 1, "--");
    $("#vdTxt").textContent = "Vd --";
    return;
  }
  bar("#barPO", "#valPO", m.PO || 0, 100, Math.round(m.PO || 0) + "%");
  bar("#barSWR", "#valSWR", (m.SWR || 1) - 1, 2, (m.SWR || 1).toFixed(1), (m.SWR || 1) > 2);
  bar("#barALC", "#valALC", m.ALC || 0, 100, Math.round(m.ALC || 0) + "%", (m.ALC || 0) > 85);
  bar("#barId", "#valId", m.Id || 0, m.IdMax || 25, (m.Id || 0).toFixed(1) + " A");
  $("#vdTxt").textContent = "Vd " + (sm.Vd || m.Vd || 0).toFixed(1) + " V";
  meterWaarschuwing(sm);
}

// Bij een digitale mode hoort de ALC NIET uit te slaan. Slaat hij wel uit,
// dan knijpt de set het signaal af: dat verbreedt je uitzending en maakt het
// aan de andere kant juist slechter leesbaar. Het staat in de handleiding,
// maar niemand leest die tijdens het zenden - dus zegt het programma het.
let alcHoogSinds = 0;
function meterWaarschuwing(m) {
  const w = $("#meterWaarschuwing");
  if (!w) return;
  const alc = m.ALC || 0, swr = m.SWR || 1;
  let tekst = "";
  // 15 % moet boven alcDoel in autoalc.go blijven (nu 10 %); een test bewaakt dat.
  if (alc > 15) {
    // even aanhouden voordat we er iets van zeggen; een enkele piek bij het
    // inschakelen zegt niets
    if (!alcHoogSinds) alcHoogSinds = Date.now();
    if (Date.now() - alcHoogSinds > 1500) {
      tekst = Tf("ALC slaat uit ({0}%). Zet het USB-ingangsniveau van de set lager tot de ALC net niet meer beweegt, en regel het vermogen met RF PWR.", Math.round(alc));
    }
  } else {
    alcHoogSinds = 0;
  }
  if (!tekst && swr >= 2) {
    tekst = Tf("SWR {0} - de set knijpt boven ongeveer 1,5 zijn vermogen terug. Antenne of tuner nakijken.", swr.toFixed(1));
  }
  w.textContent = tekst;
  w.classList.toggle("hidden", !tekst);
}

// schaalstreepjes van de S-meter en de tickjes op de knop
(function drawScales() {
  let g = "";
  for (let i = 0; i <= 18; i += 1) {
    const a = (-65 + i / 18 * 130) * Math.PI / 180, big = i % 2 === 1 || i > 9;
    const r1 = 92, r2 = big ? 80 : 86;
    const x = 130 + Math.sin(a) * r1, y = 104 - Math.cos(a) * r1;
    const x2 = 130 + Math.sin(a) * r2, y2 = 104 - Math.cos(a) * r2;
    g += `<line x1="${x.toFixed(1)}" y1="${y.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}"/>`;
    if (big) {
      const lab = i <= 9 ? (i % 2 ? String(i) : "") : (i % 3 === 0 ? "+" + ((i - 9) / 9 * 60).toFixed(0) : "");
      if (lab) {
        const xt = 130 + Math.sin(a) * 70, yt = 104 - Math.cos(a) * 70;
        g += `<text x="${xt.toFixed(1)}" y="${(yt + 3).toFixed(1)}" text-anchor="middle"${i > 9 ? ' class="red"' : ""}>${lab}</text>`;
      }
    }
  }
  $("#sticks").innerHTML = g;
  let k = "";
  for (let i = 0; i < 36; i++) {
    const a = i * 10 * Math.PI / 180;
    k += `<line x1="${(60 + Math.sin(a) * 52).toFixed(1)}" y1="${(60 - Math.cos(a) * 52).toFixed(1)}" x2="${(60 + Math.sin(a) * 47).toFixed(1)}" y2="${(60 - Math.cos(a) * 47).toFixed(1)}"/>`;
  }
  $("#kticks").innerHTML = k;
})();

// --- afstemknop -----------------------------------------------------------
const STEPS = [1, 10, 100, 1000, 5000];
let stepIx = 1, knobAngle = 0, knobDrag = false;
function stepHz() { return STEPS[stepIx]; }
function showStep() { $("#stepTxt").textContent = stepHz() >= 1000 ? (stepHz() / 1000) + " kHz" : stepHz() + " Hz"; }
showStep();
$("#stepDn").onclick = () => { stepIx = Math.max(0, stepIx - 1); showStep(); };
$("#stepUp").onclick = () => { stepIx = Math.min(STEPS.length - 1, stepIx + 1); showStep(); };
function tuneBy(n) {
  if (!S.dialHz) return;
  knobAngle = (knobAngle + n * 9) % 360;
  $("#kmark").setAttribute("transform", `rotate(${knobAngle} 60 60)`);
  const hz = S.dialHz + n * stepHz();
  S.dialHz = hz;
  $("#dial").textContent = fmtDial(hz).replace(/^0/, "");
  api("dial", { hz });
}
$("#vfoKnob").addEventListener("wheel", e => { e.preventDefault(); tuneBy(e.deltaY > 0 ? -1 : 1); }, { passive: false });
$("#vfoKnob").addEventListener("pointerdown", e => {
  knobDrag = true; let y0 = e.clientY, acc = 0;
  $("#vfoKnob").setPointerCapture(e.pointerId);
  const mv = ev => { acc += (y0 - ev.clientY); y0 = ev.clientY; while (Math.abs(acc) >= 6) { tuneBy(acc > 0 ? 1 : -1); acc -= acc > 0 ? 6 : -6; } };
  const up = () => { knobDrag = false; $("#vfoKnob").removeEventListener("pointermove", mv); document.removeEventListener("pointerup", up); };
  $("#vfoKnob").addEventListener("pointermove", mv); document.addEventListener("pointerup", up);
});
// Afstemmen op de grote frequentie in de kopbalk: scrollen of slepen, net
// als met de oude knop. De stapgrootte staat boven de waterval.
(() => {
  const d = $("#dial");
  d.addEventListener("wheel", e => { e.preventDefault(); tuneBy(e.deltaY > 0 ? -1 : 1); }, { passive: false });
  d.addEventListener("pointerdown", e => {
    knobDrag = true; let y0 = e.clientY, acc = 0;
    d.setPointerCapture(e.pointerId);
    const mv = ev => { acc += (y0 - ev.clientY); y0 = ev.clientY; while (Math.abs(acc) >= 6) { tuneBy(acc > 0 ? 1 : -1); acc -= acc > 0 ? 6 : -6; } };
    const up = () => { knobDrag = false; d.removeEventListener("pointermove", mv); document.removeEventListener("pointerup", up); };
    d.addEventListener("pointermove", mv); document.addEventListener("pointerup", up);
  });
})();
$("#qsySet").onclick = () => {
  const k = parseFloat($("#qsyKHz").value.replace(",", "."));
  if (!isFinite(k)) { toast("Vul een frequentie in kHz in", "err"); return; }
  api("dial", { hz: Math.round(k * 1000) });
};
$("#qsyKHz").addEventListener("keydown", e => { if (e.key === "Enter") $("#qsySet").click(); });

// ------------------------------------------------------------ bediening
$$("#widthSeg button").forEach(b => b.onclick = () => {
  if (b.dataset.m !== S.mode) { api("mode", { text: b.dataset.m }); toast({ "CHAT-N": "Smalle band: 187,5 Hz", "CHAT-M": "Middenband: 300 Hz" }[b.dataset.m] || "Brede band: 480 Hz", "ok"); }
});
$("#btnHalt").onclick = () => api("halt");
$("#btnTune").onclick = () => api("tune", { on: !S.tuning });
$("#btnAlcInstellen").onclick = () => api("alcInstellen", {});
$("#autoALC").onchange = e => api("autoALC", { on: e.target.checked });
// Het vermogen van de set (RF PWR) in watt. De schuif volgt de knop op de set;
// verschuif je hem hier, dan zet het programma de knop via CAT.
let rfMax = 100, rfBezig = 0;
function wattTekst(w) { return (w < 10 ? (Math.round(w * 2) / 2).toLocaleString(taalCode()) : Math.round(w)) + " W"; }
function taalCode() { try { return document.documentElement.lang || "nl"; } catch (e) { return "nl"; } }
const vt = s => typeof T === "function" ? T(s) : s;
function toonRF(rf) {
  const rij = $("#rfRij"), kan = !!(rf && rf.kan);
  rij.classList.toggle("hidden", !kan);
  $("#rfUitleg").textContent = kan
    ? vt("Vermogen zet de RF PWR-knop van de set. Audio is alleen het niveau van het KOGGE-geluid naar de set (drive); Auto-ALC houdt dat goed.")
    : vt("Vermogen regel je op de set (RF PWR). Audio is het niveau van het KOGGE-geluid naar de set; Auto-ALC houdt dat goed.");
  if (!kan) return;
  rfMax = rf.max || 100;
  const sl = $("#rfPwr");
  sl.max = rfMax; sl.step = rfMax <= 20 ? 0.5 : 1;
  if (document.activeElement !== sl && Date.now() - rfBezig > 3000) sl.value = rf.pct * rfMax / 100;
  if (Date.now() - rfBezig > 3000) $("#rfPwrTxt").textContent = wattTekst(rf.pct * rfMax / 100);
}
let rfT;
$("#rfPwr").oninput = e => {
  rfBezig = Date.now();
  const w = +e.target.value;
  $("#rfPwrTxt").textContent = wattTekst(w);
  clearTimeout(rfT);
  rfT = setTimeout(async () => {
    await api("rfPwr", { f: w * 100 / rfMax });
  }, 250);
};

let lvlT; $("#txLevel").oninput = e => { clearTimeout(lvlT); lvlT = setTimeout(() => api("txLevel", { f: e.target.value / 100 }), 120); };
$("#btnClearRx").onclick = () => { chatLog().innerHTML = ""; padPeer = ""; padSnrs = []; tekenPad(); wisWimpels(); };
$("#btnLogNow").onclick = () => { api("chatLogNow"); };
$("#btnLogTab").onclick = () => { renderLog(); $("#logDlg").classList.remove("hidden"); };
$("#logClose").onclick = $("#logOk").onclick = () => $("#logDlg").classList.add("hidden");
document.addEventListener("keydown", e => {
  if (e.key === "Escape") {
    if (!$("#wizard").classList.contains("hidden")) return; // instelronde eerst afmaken
    if (!$("#radioCheck").classList.contains("hidden")) return; // eerst de set bevestigen
    if (!$("#settings").classList.contains("hidden")) closeSettings();
    else if (!$("#logDlg").classList.contains("hidden")) $("#logDlg").classList.add("hidden");
    else api("halt");
  }
});

// --- de bovenbalk ----------------------------------------------------------
// Alleen wat je tijdens het werken nodig hebt: welke set er staat, of hij
// antwoordt, en de knoppen. Alle instellingen staan onder Instellingen.
let hdrCfg = null;
function fillHeader(c, d) {
  hdrCfg = c;
  $("#hdrRig").textContent = c.demoMode ? "demo" : (c.rigModel || "geen set");
  // Demo-knop: oranje als de demo aanstaat, anders een gewone knop. Het
  // programma start altijd zonder demo; deze knop zet hem aan of uit.
  $("#btnDemo").classList.toggle("off", !c.demoMode);
  $("#btnDemo").textContent = c.demoMode ? T("Demo aan") : T("Demo");
}
function loadHeader() {
  Promise.all([fetch("/api/config").then(r => r.json()), fetch("/api/devices").then(r => r.json())])
    .then(([c, d]) => {
      devs = d; fillHeader(c, d);
      // de zinnen achter F3 tot en met F8 meteen laden, niet pas als je
      // Instellingen opent: anders doen die toetsen na de start niets (19-12-2026)
      zetMacros(c.macros);
    });
}
$("#btnDemo").onclick = () => {
  if (!hdrCfg) return;
  const aan = !hdrCfg.demoMode;
  // de rapporten van het demostation horen niet bij de echte band (en andersom)
  padPeer = ""; padSnrs = []; tekenPad();
  // alleen de demo omzetten; nooit alle instellingen terugsturen, want deze
  // kopie kan verouderd zijn
  hdrCfg.demoMode = aan;
  fillHeader(hdrCfg);
  api("demo", { on: aan }).then(j => {
    if (j && j.ok) toast(aan ? T("Demo-modus aan: er gaat niets de lucht in") : T("Demo-modus uit: de set is weer actief"), "ok");
    loadHeader();
  });
};
$("#btnWfWis").onclick = () => { wfWissen(); wisWimpels(); };

// ------------------------------------------------------------ instellingen
function openSettings(first) {
  Promise.all([fetch("/api/config").then(r => r.json()), fetch("/api/devices").then(r => r.json())]).then(([c, d]) => {
    cfg = c; devs = d; fillSettings(); $("#welcome").classList.toggle("hidden", !first);
    $("#settings").classList.remove("hidden");
  });
}
function closeSettings() { $("#settings").classList.add("hidden"); if (taalHerladen) { taalHerladen = false; herlaadNaTaal(); } }
$("#btnSettings").onclick = () => openSettings(false);
$("#setClose").onclick = $("#setCancel").onclick = closeSettings;
$$(".stab").forEach(t => t.onclick = () => toonTab(t.dataset.s));
// toonTab zet één tabblad van het instellingenvenster open
function toonTab(naam) {
  $$(".stab").forEach(x => x.classList.toggle("active", x.dataset.s === naam));
  // Alleen de tabbladen van Instellingen (id begint met "s-"). Eerder stond
  // hier ".sbody" kaal, en dan ging ook de inhoud van de postbus, de
  // proefuitzending en het logboek onzichtbaar zodra je één tabblad aanklikte.
  $$('.sbody[id^="s-"]').forEach(b => b.classList.toggle("hidden", b.id !== "s-" + naam));
}
function opts(sel, list, val, blank) {
  const l = [...list]; if (val && !l.includes(val)) l.unshift(val);
  sel.innerHTML = (blank ? `<option value="">${blank}</option>` : "") + l.map(v => `<option>${esc(v)}</option>`).join("");
  sel.value = val || "";
}
function fillSettings() {
  if (!$("#enqCall").value) $("#enqCall").value = cfg.myCall || "";
  $("#cfgCall").value = cfg.myCall; $("#cfgGrid").value = cfg.myGrid;
  opts($("#cfgIn"), d_(devs.ins), cfg.audioIn, "Windows-standaard"); opts($("#cfgOut"), d_(devs.outs), cfg.audioOut, "Windows-standaard");
  $("#cfgDemo").checked = cfg.demoMode;
  const brands = [...new Set(devs.rigs.map(r => r.brand))];
  const cur = devs.rigs.find(r => r.model === cfg.rigModel) || devs.rigs.find(r => r.protocol === "none");
  $("#cfgBrand").innerHTML = brands.map(b => `<option>${b}</option>`).join(""); $("#cfgBrand").value = cur.brand;
  fillModels(cur.model);
  $("#cfgProto").value = cfg.rigProtocol || "none";
  opts($("#cfgPort"), d_(devs.ports), cfg.port, "—"); opts($("#cfgPttPort"), d_(devs.ports), cfg.pttPort, "zelfde als CAT-poort");
  $("#cfgMaxW").value = cfg.maxW || "";
  $("#cfgBaud").value = String(cfg.baud || 19200); $("#cfgStop").value = String(cfg.stopBits || 1);
  $("#cfgCiv").value = (cfg.civAddr || 0).toString(16).toUpperCase().padStart(2, "0");
  $("#cfgSource").value = cfg.rigSource || "civ";
  $("#cfgRigHost").value = cfg.rigctldHost || "127.0.0.1";
  $("#cfgRigPort").value = String(cfg.rigctldPort || 4532);
  $("#cfgPtt").value = cfg.pttMethod || "vox";
  { const t = String(cfg.tuneSec || 15), sel = $("#cfgTuneSec");
    // een waarde die niet in de lijst staat (met de hand in het bestand gezet) toch tonen
    if (![...sel.options].some(o => o.value === t)) sel.add(new Option(t + " s", t));
    sel.value = t; }
  $("#cfgData").checked = cfg.dataMode; $("#cfgSetMode").checked = cfg.setMode;
  $("#cfgBlanker").checked = cfg.blanker; $("#cfgNotch").checked = cfg.notch;
  $("#cfgBeacon").checked = cfg.chatBeacon;
  $("#cfgAutoProfile").checked = cfg.autoProfile !== false;
  $("#cfgVolgBand").checked = cfg.volgBand !== false;
  $("#cfgThema").value = themaNaam(cfg.thema); $("#cfgTaal").value = cfg.taal || "nl";
  $("#cfgEqsl").checked = !!cfg.eqslAan; $("#cfgEqslCall").value = cfg.eqslCall || "";
  $("#cfgEqslPass").value = cfg.eqslPass || ""; $("#cfgEqslNick").value = cfg.eqslNick || "";
  $("#cfgQrz").checked = !!cfg.qrzAan; $("#cfgQrzKey").value = cfg.qrzKey || "";
  $("#cfgLotw").checked = !!cfg.lotwAan; $("#cfgTqslPad").value = cfg.tqslPad || "";
  $("#cfgTqslLoc").value = cfg.tqslLoc || "";
  $("#cfgGt").checked = !!cfg.gtAan; $("#cfgGtHost").value = cfg.gtHost || "127.0.0.1";
  $("#cfgGtPoort").value = cfg.gtPoort || 2237; $("#cfgGtMode").value = cfg.gtMode || "KOGGE";
  zetMacros(cfg.macros);
  tekenMacroRijen(MACROS);
  $("#cfgUpdate").checked = cfg.updateKijken !== false;
  $("#cfgUpdateURL").value = cfg.updateURL || "";
  $("#cfgBaken").checked = !!cfg.bakenAan;
  $("#cfgBakenMin").value = String(cfg.bakenMin || 10);
  $("#bakenBanden").innerHTML = (cfg.bands || []).map(b =>
    `<label><input type="checkbox" value="${esc(b.name)}"${(cfg.bakenBanden || []).includes(b.name) ? " checked" : ""}> ${esc(b.name)}</label>`).join("");
  $("#cfgMelden").checked = !!cfg.melden; $("#cfgMeldURL").value = cfg.meldURL || "";
  $("#cfgToonActief").checked = cfg.toonActief !== false;
  $("#cfgMeldSleutel").value = cfg.meldSleutel || ""; $("#cfgLevel").value = String(cfg.chatLevel ?? -1);
  $("#cfgChatFreq").value = Math.round(cfg.chatFreq || 1000);
  $("#bandBody").innerHTML = cfg.bands.map((b, i) => `<tr><td>${esc(b.name)}</td><td><input type="number" step="0.1" data-i="${i}" value="${(b.dialHz / 1000).toFixed(1)}"></td></tr>`).join("");
  $("#logPath2").textContent = devs.logPath;
  protoFields(); $("#testRes").textContent = "";
}
const d_ = a => a || [];
function fillModels(sel) {
  const b = $("#cfgBrand").value;
  const ms = devs.rigs.filter(r => r.brand === b);
  // de waarde blijft de naam uit de lijst; alleen wat je ziet wordt vertaald
  $("#cfgModel").innerHTML = ms.map(r => `<option value="${esc(r.model)}">${esc(T(r.model))}</option>`).join("");
  $("#cfgModel").value = sel && ms.some(r => r.model === sel) ? sel : ms[0].model;
  $("#rigNote").textContent = (devs.rigs.find(r => r.model === $("#cfgModel").value) || {}).note || "";
}
$("#cfgBrand").onchange = () => { fillModels(); applyPreset(); };
$("#cfgModel").onchange = applyPreset;
function applyPreset() {
  const r = devs.rigs.find(x => x.model === $("#cfgModel").value); if (!r) return;
  $("#rigNote").textContent = r.note || "";
  $("#cfgProto").value = r.protocol;
  // de Hamlib-ingang is gewoon een regel in de modellenlijst
  $("#cfgSource").value = r.source === "rigctld" ? "rigctld" : "civ";
  if (r.baud) $("#cfgBaud").value = String(r.baud);
  $("#cfgStop").value = String(r.stopBits || 1);
  if (r.civ) $("#cfgCiv").value = r.civ.toString(16).toUpperCase();
  const noCatPtt = /Geen CAT-PTT/.test(r.note || "");
  $("#cfgPtt").value = r.protocol === "none" ? "vox" : noCatPtt ? "rts" : "cat";
  protoFields();
}
function protoFields() {
  const p = $("#cfgProto").value;
  const bron = $("#cfgSource").value;
  // het protocolveld is bij Hamlib verborgen, maar bepaalt nog wel of CAT
  // aanstaat; op "Geen CAT" laten staan zou een onzichtbare valkuil zijn
  if (bron === "rigctld" && $("#cfgProto").value === "none") $("#cfgProto").value = "icom";
  // bij Hamlib regelt rigctld de poort en de baudrate zelf, dus die velden
  // horen daar niet te staan; ze zouden alleen maar verwarren
  $$(".p-icom").forEach(e => e.classList.toggle("hidden", p !== "icom" || bron !== "civ"));
  $$(".p-civ").forEach(e => e.classList.toggle("hidden", bron !== "civ"));
  $$(".p-rigctld").forEach(e => e.classList.toggle("hidden", bron !== "rigctld"));
  const serieel = bron === "civ";
  [["#cfgPort", 1], ["#cfgBaud", 1], ["#cfgStop", 1]].forEach(([sel]) => {
    const l = $(sel).closest("label");
    if (l) l.classList.toggle("hidden", !serieel);
  });
}
$("#cfgProto").onchange = protoFields;
$("#cfgSource").onchange = protoFields;
$("#refreshPorts").onclick = () => fetch("/api/devices").then(r => r.json()).then(d => { devs = d; opts($("#cfgPort"), d_(d.ports), $("#cfgPort").value, "—"); opts($("#cfgPttPort"), d_(d.ports), $("#cfgPttPort").value, "zelfde als CAT-poort"); });
function gather() {
  const c = { ...cfg };
  c.myCall = $("#cfgCall").value.trim().toUpperCase(); c.myGrid = $("#cfgGrid").value.trim();
  c.audioIn = $("#cfgIn").value; c.audioOut = $("#cfgOut").value; c.demoMode = $("#cfgDemo").checked;
  c.rigModel = $("#cfgModel").value; c.rigProtocol = $("#cfgProto").value; c.port = $("#cfgPort").value;
  const pre = devs.rigs.find(x => x.model === c.rigModel);
  if (pre && pre.digits) c.yaesuDigits = pre.digits;
  c.maxW = Math.max(0, Math.min(2000, parseInt($("#cfgMaxW").value, 10) || 0));
  c.baud = +$("#cfgBaud").value; c.stopBits = +$("#cfgStop").value; c.civAddr = parseInt($("#cfgCiv").value || "0", 16) || 0;
  c.rigSource = $("#cfgSource").value;
  c.rigctldHost = $("#cfgRigHost").value.trim() || "127.0.0.1";
  c.rigctldPort = +$("#cfgRigPort").value || 4532;

  c.tuneSec = +$("#cfgTuneSec").value || 15;
  c.pttMethod = $("#cfgPtt").value; c.pttPort = $("#cfgPttPort").value; c.dataMode = $("#cfgData").checked; c.setMode = $("#cfgSetMode").checked;
  c.blanker = $("#cfgBlanker").checked; c.notch = $("#cfgNotch").checked;
  c.chatBeacon = $("#cfgBeacon").checked; c.autoProfile = $("#cfgAutoProfile").checked; c.volgBand = $("#cfgVolgBand").checked;
  c.thema = $("#cfgThema").value; c.taal = $("#cfgTaal").value;
  c.eqslAan = $("#cfgEqsl").checked; c.eqslCall = $("#cfgEqslCall").value.trim().toUpperCase();
  c.eqslPass = $("#cfgEqslPass").value; c.eqslNick = $("#cfgEqslNick").value.trim();
  c.qrzAan = $("#cfgQrz").checked; c.qrzKey = $("#cfgQrzKey").value.trim();
  c.lotwAan = $("#cfgLotw").checked; c.tqslPad = $("#cfgTqslPad").value.trim();
  c.tqslLoc = $("#cfgTqslLoc").value.trim();
  c.gtAan = $("#cfgGt").checked; c.gtHost = $("#cfgGtHost").value.trim() || "127.0.0.1";
  c.gtPoort = +$("#cfgGtPoort").value || 2237; c.gtMode = $("#cfgGtMode").value.trim() || "KOGGE";
  c.macros = leesMacroRijen();
  c.updateKijken = $("#cfgUpdate").checked; c.updateURL = $("#cfgUpdateURL").value.trim();
  c.bakenAan = $("#cfgBaken").checked; c.bakenMin = +$("#cfgBakenMin").value || 10;
  c.bakenBanden = $$("#bakenBanden input:checked").map(i => i.value);
  c.melden = $("#cfgMelden").checked; c.meldURL = $("#cfgMeldURL").value.trim();
  c.toonActief = $("#cfgToonActief").checked;
  c.meldSleutel = $("#cfgMeldSleutel").value.trim(); c.chatLevel = +$("#cfgLevel").value;
  c.chatFreq = +$("#cfgChatFreq").value || 1000;
  c.bands = cfg.bands.map((b, i) => ({ name: b.name, dialHz: Math.round(+$(`#bandBody input[data-i="${i}"]`).value * 1000) }));
  return c;
}
$("#setSave").onclick = async () => {
  const c = gather();
  if (c.myCall && !/^[A-Z0-9/]{3,11}$/.test(c.myCall)) { toast("Roepnaam: 3–11 tekens (A–Z, 0–9, /)", "err"); return; }
  if (c.myGrid && !/^[A-Ra-r]{2}[0-9]{2}([A-Xa-x]{2})?$/.test(c.myGrid)) { toast("Locator ongeldig (bijv. JO22 of JO22nk)", "err"); return; }
  // bij Hamlib opent rigctld de poort zelf, dus dan hoort hier geen COM-poort
  if (!c.demoMode && c.rigSource === "civ" && c.rigProtocol !== "none" && !c.port) { toast("Kies een COM-poort voor de transceiver", "err"); return; }
  if (!c.demoMode && c.rigSource === "rigctld" && !c.rigctldHost) { toast("Vul het adres van rigctld in (meestal 127.0.0.1)", "err"); return; }
  const j = await fetch("/api/config", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(c) })
    .then(r => r.json()).catch(() => ({ ok: false, msg: "geen antwoord van het programma" }));
  zetMacros(c.macros);   // de knoppenrij meteen bijwerken
  // lukt het wegschrijven niet, dan werken de instellingen nu wel, maar zijn ze
  // na een herstart weg: dat moet de gebruiker zien, en het venster blijft open
  if (!j || !j.ok) { toast((j && j.msg) || "geen antwoord van het programma", "err"); loadHeader(); return; }
  toast("Instellingen opgeslagen", "ok"); closeSettings(); loadBands();
  loadHeader();
};
$("#testCat").onclick = async () => {
  const r = $("#testRes"); r.className = "muted"; r.textContent = "Bezig…";
  const j = await fetch("/api/testcat", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(gather()) }).then(r => r.json());
  r.className = j.ok ? "ok" : "err"; r.textContent = j.msg;
};
function loadBands() {
  fetch("/api/config").then(r => r.json()).then(c => {
    cfg = c;
    $("#bandRow").innerHTML = (c.bands || []).map(b =>
      `<button data-b="${esc(b.name)}" title="${esc(b.name)}">${esc(/cm$/.test(b.name) ? b.name.replace(/cm$/, " cm") : b.name.replace(/m$/, ""))}</button>`).join("");
    $$("#bandRow button").forEach(b => {
      b.onclick = () => api("band", { text: b.dataset.b });
      // de rij wordt opnieuw opgebouwd nadat de eerste status binnen was,
      // dus de actieve band hier meteen weer aanzetten
      b.classList.toggle("on", b.dataset.b === S.band);
    });
    if (wzNodig(c)) openWizard();
    else fetch("/api/devices").then(r => r.json()).then(d => { devs = d; openRadioCheck(c); });
    // let op: openRadioCheck vraagt zelf maar één keer per start; loadBands()
    // draait ook na het opslaan van instellingen, en dan hoeft het niet weer
    setTheme(c.thema);
    if (typeof zetTaal === "function") {
      // nog nooit een taal gekozen: die van Windows nemen (en bewaren)
      const t = c.taal || standaardTaal();
      zetTaal(t); $("#hdrTaal").value = TAALNU;
      if (!c.taal) kiesTaal(TAALNU);
    }
  });
}

// ------------------------------------------------------------ verbinding
function connect() {
  // meteen één keer ophalen, anders staat het scherm tot de eerste
  // SSE-melding op streepjes (band, frequentie, meters)
  fetch("/api/state").then(r => r.json()).then(onState).catch(() => {});
  const es = new EventSource("/events");
  es.addEventListener("state", e => onState(JSON.parse(e.data)));
  es.addEventListener("wf", e => { const m = JSON.parse(e.data); if (m.tx) wfTxLine(); else wfLine(m.b); });
  es.addEventListener("logged", e => { const q = JSON.parse(e.data); qsoLog.push(q); renderLog(); toast(Tf("Contact met {0} gelogd", q.call), "ok"); });
  es.addEventListener("notice", e => toast(JSON.parse(e.data).text));
  es.addEventListener("chatmsg", e => onChatMsg(JSON.parse(e.data)));
  // wat er al in het gesprek stond terughalen, anders is het venster leeg
  // terwijl de verbinding gewoon loopt
  fetch("/api/chatmsgs").then(r => r.json()).then(d => (d.msgs || []).forEach(onChatMsg)).catch(() => {});
  es.addEventListener("chatcq", e => {
    const c = JSON.parse(e.data);
    chatSys(`${c.call} roept CQ (${sgn(c.snr)} dB${c.grid ? ", " + c.grid : ""})`);
    pollChat();
  });
  es.addEventListener("chatev", e => {
    const v = JSON.parse(e.data);
    if (v.kind === "progress") {
      markMine(v);
      const p = $("#chatProg");
      p.classList.toggle("hidden", v.pct >= 100 || v.pct <= 0);
      $("#chatProgFill").style.width = v.pct + "%";
      $("#chatProgTxt").textContent = `${v.text} ${v.pct}%`;
      return;
    }
    if (v.kind === "connect") padZet(v.call, v.snr);
    if (v.kind === "connect") chatSys(`verbonden met ${v.call}${v.grid ? " (" + v.grid + ")" : ""} · ${sgn(v.snr)} dB`);
    else if (v.kind === "disconnect") chatSys(v.text || "verbinding verbroken");
    else if (v.kind === "status") { if (v.done) markMine(v); else chatSys(v.text); }
    else if (v.kind === "tx") $("#chatProgTxt").textContent = T("zenden:") + " " + v.text;
    pollChat();
  });
  es.onerror = () => { $("#statusMsg").textContent = "verbinding met KOGGE-kern verbroken… opnieuw proberen"; };
  es.onopen = () => { $("#statusMsg").textContent = ""; };
}
fetch("/api/recent").then(r => r.json()).then(j => { qsoLog = j.log || []; renderLog(); });
loadBands();
loadHeader(); // de bovenbalk hoort de echte instellingen te tonen, niet de standaardwaarden uit de pagina
connect();
sizeWf();

// ------------------------------------------------------------ chatmodus
let chatState = {};
const chatLog = () => $("#chatLog");


// --- ontvangstvenster: doorlopende tekst, zoals in MMTTY en fldigi ---------
// Het nieuwste staat bovenaan, zodat je nooit hoeft te scrollen om het
// laatste te zien (wens van 19-12-2026). Staat de lijst al bovenaan, dan
// blijft hij daar; heeft de gebruiker naar beneden gescrold om iets terug te
// lezen, dan blijft wat hij leest op zijn plek staan.
// De melding "nieuw bericht" staat altijd als eerste in het gespreksvak en
// blijft bovenaan zichtbaar (sticky) zolang je verder terugleest.
function nieuwMelding() {
  const L = chatLog();
  let m = L.querySelector(".nieuwmelding");
  if (!m) {
    m = document.createElement("button");
    m.className = "nieuwmelding hidden";
    m.onclick = () => { L.scrollTop = 0; m.classList.add("hidden"); };
    L.prepend(m);
  }
  return m;
}
function rxLine(cls, html) {
  const L = chatLog();
  const bovenaan = L.scrollTop < 60;
  const hoogte = L.scrollHeight;
  const d = document.createElement("div");
  d.className = "rxline " + cls;
  d.innerHTML = html;
  const m = nieuwMelding();
  m.after(d);
  if (bovenaan) L.scrollTop = 0;
  else {
    L.scrollTop += L.scrollHeight - hoogte;
    if (cls !== "sys") { m.textContent = "↑ " + T("Nieuw bericht"); m.classList.remove("hidden"); }
  }
  while (L.children.length > 500) L.lastChild.remove();
  return d;
}
chatLog().addEventListener("scroll", () => {
  if (chatLog().scrollTop < 60) { const m = chatLog().querySelector(".nieuwmelding"); if (m) m.classList.add("hidden"); }
});
// vulWachtpaneel laat rechtsonder zien wat er klaarstaat: berichten die nog
// afgeleverd moeten worden en wanneer het volgende baken de lucht in gaat.
function vulWachtpaneel(s) {
  const L = $("#wachtLijst");
  const rijen = [];
  for (const it of (s.post && s.post.items) || []) {
    const st = it.status === "bezig" ? T("bezig")
      : it.pogingen ? `${T("wacht")} · ${it.pogingen}×` : T("wacht");
    rijen.push(`<div class="wr"><span class="aan">${esc(it.aan)}</span>` +
      `<span class="tk">${esc(it.tekst)}</span><span class="st">${st}</span></div>`);
  }
  if (s.baken && s.baken.aan) {
    const m = Math.round(s.baken.over / 60);
    rijen.push(`<div class="bk">${T("Baken")}: ${s.baken.over < 60 ? s.baken.over + " s" : m + " min"}` +
      `${s.baken.band ? " · " + esc(s.baken.band) : ""}` +
      `${s.baken.aantal ? " · " + s.baken.aantal + "×" : ""}</div>`);
  }
  if (s.post && s.post.laatste) {
    rijen.push(`<div class="bk">${esc(s.post.laatste)}</div>`);
  }
  L.innerHTML = rijen.join("");
  $("#wachtHint").classList.toggle("hidden", rijen.length > 0);
}

// bakenTekst maakt het stukje "baken: over 7 min op 20m" voor onder de titel
function bakenTekst(b) {
  if (!b || !b.aan) return "";
  const m = Math.round(b.over / 60);
  const wanneer = b.over < 60 ? `${b.over} s` : `${m} min`;
  return ` · ${T("baken over")} ${wanneer}${b.band ? " " + T("op") + " " + b.band : ""}`;
}

function utcNow() { return new Date().toISOString().slice(11, 19); }
// Regels die het programma zelf in het gesprek zet, in de taal van het scherm.
const SYSREGELS = [
  [/^(\S+) roept CQ \((.*)\)$/, "$1 calls CQ ($2)", "$1 ruft CQ ($2)"],
  [/^verbinding opbouwen met (\S+)$/, "connecting to $1", "Verbindung zu $1 wird aufgebaut"],
  [/^verbonden met (.*)$/, "connected to $1", "verbunden mit $1"],
  [/^snelheid niveau (\d+) \((\d+) bytes per blok\)$/, "speed level $1 ($2 bytes per block)", "Geschwindigkeit Stufe $1 ($2 Bytes pro Block)"],
  [/^geen antwoord, poging (\d+)$/, "no answer, attempt $1", "keine Antwort, Versuch $1"],
  [/^geen antwoord meer, verbinding gesloten$/, "no more answer, connection closed", "keine Antwort mehr, Verbindung geschlossen"],
  [/^verbinding verbroken$/, "disconnected", "Verbindung getrennt"],
  [/^tegenstation heeft de verbinding verbroken$/, "the other station disconnected", "Gegenstation hat die Verbindung getrennt"],
  [/^kanaal te lang bezet, niet uitgezonden$/, "channel busy too long, not transmitted", "Kanal zu lange belegt, nicht gesendet"],
  [/^audio-uitgang reageert niet, verbinding gesloten$/, "audio output not responding, connection closed", "Audioausgang reagiert nicht, Verbindung geschlossen"],
  [/^CQ wordt uitgezonden: (.*)$/, "sending: $1", "wird gesendet: $1"],
  [/^CQ wordt uitgezonden$/, "sending CQ", "CQ wird gesendet"],
  [/^proefuitzending gestart…$/, "test transmission started…", "Probeaussendung gestartet…"],
  [/^proefuitzending niet gestart: (.*)$/, "test transmission not started: $1", "Probeaussendung nicht gestartet: $1"],
  [/^testuitzending: (.*) naar allen$/, "test transmission: $1 to all", "Probeaussendung: $1 an alle"],
  [/^testuitzending gestopt$/, "test transmission stopped", "Probeaussendung gestoppt"],
  [/^testuitzending klaar$/, "test transmission finished", "Probeaussendung fertig"],
  [/^(.*) afgeleverd$/, "$1 delivered", "$1 zugestellt"],
];
function trSys(t) {
  const k = TAALNU === "en" ? 1 : TAALNU === "de" ? 2 : 0;
  if (!k || typeof t !== "string") return t;
  for (const r of SYSREGELS) if (r[0].test(t)) return t.replace(r[0], r[k]);
  return T(t);
}
function chatSys(t) { rxLine("sys", `<span class="t">${utcNow().slice(0, 5)}</span> ${esc(trSys(t))}`); }
const kortUtc = u => (u || utcNow()).slice(0, 5);

const myLines = {};        // id -> regel van een eigen bericht

// Het pad: het rapport van elk bericht dat van het tegenstation binnenkomt,
// als staafjes van oud naar nieuw. Zo zie je of de verbinding wegzakt
// voordat de blokken het gaan opgeven.
let padPeer = "", padSnrs = [];
const PADMAX = 10;
function padZet(call, snr) {
  call = (call || "").toUpperCase();
  if (call !== padPeer) { padPeer = call; padSnrs = []; }
  if (typeof snr === "number" && isFinite(snr)) padSnrs.push(snr);
  while (padSnrs.length > PADMAX) padSnrs.shift();
  tekenPad();
}
function tekenPad() {
  const el = $("#padBars"); if (!el) return;
  let html = "";
  for (let i = 0; i < PADMAX - padSnrs.length; i++) html += '<span class="leeg"></span>';
  padSnrs.forEach((v, i) => {
    const k = snrKleur(v), hgt = Math.round(18 + Math.min(1, Math.max(0, (v + 24) / 40)) * 82);
    html += `<span${i === padSnrs.length - 1 ? ' class="nu"' : ""} style="height:${hgt}%;background:${k.bg}" title="${sgn(v)} dB"></span>`;
  });
  el.innerHTML = html;
  if (!padSnrs.length) { $("#padTxt").textContent = T("nog niets ontvangen"); return; }
  const n = padSnrs.length, laatst = padSnrs[n - 1];
  const trend = n >= 3 ? laatst - padSnrs[n - 3] : 0;
  $("#padTxt").textContent = `${T("Rapport per ontvangen bericht")}, ${padPeer}: ` +
    (n > 1 ? `${sgn(padSnrs[0])} → ${sgn(laatst)} dB` : `${sgn(laatst)} dB`) + (trend >= 3 ? " ↑" : trend <= -3 ? " ↓" : "");
}

function onChatMsg(m) {
  const t = `<span class="t">${esc(kortUtc(m.utc))}</span>`;
  if (m.mine) {
    const who = `<span class="c">${esc(S.myCall || (cfg && cfg.myCall) || "ik")}</span>`;
    const st = m.test ? "uitzenden" : "verzenden";
    // al afgeleverd (bewaard bericht, na herladen of taalwissel): meteen zo tonen
    if (m.klaar) {
      rxLine("me", `<div class="rk">${who}${t}<span class="st ok">${m.test ? T("uitgezonden") : T("afgeleverd") + " ✓"}</span></div>` +
        `<div class="m">${esc(m.text)}</div>`);
      return;
    }
    myLines[m.id] = rxLine("me", `<div class="rk">${who}${t}<span class="st">${T(st)}…</span></div>` +
      `<div class="m">${esc(m.text)}</div>`);
    // onthouden dat dit een uitzending zonder tegenstation was; de
    // voortgangstekst overschrijft het woord anders
    if (m.test) myLines[m.id].dataset.uit = "1";
    return;
  }
  const who = `<span class="c">${esc(m.from)}</span>`;
  // KOGGE kent alleen tekst; iets anders melden we kort en laten we verder liggen
  const tekst = m.kind === "text" ? esc(m.text) : "[onbekend berichtsoort ontvangen]";
  rxLine("them", `<div class="rk">${who}<span class="t">${esc(kortUtc(m.utc))} · ${sgn(m.snr)} dB</span></div>` +
    `<div class="m">${tekst}</div>`);
  padZet(m.from, m.snr);
}

// voortgang en aflevering in de regel zelf bijwerken
function markMine(d) {
  const b = myLines[d.done || d.id];
  if (!b) return;
  const st = b.querySelector(".st");
  if (!st) return;
  const uit = b.dataset.uit === "1";
  if (d.done) {
    // een testuitzending wordt door niemand bevestigd; dan is "uitgezonden"
    // het juiste woord en niet "afgeleverd"
    st.textContent = uit ? T("uitgezonden") : T("afgeleverd") + " ✓";
    st.className = "st ok"; delete myLines[d.done];
  }
  else if (d.pct >= 0) st.textContent = `${uit ? T("uitzenden") : T("verzenden")}… ${Math.round(d.pct)}%`;
}

function renderHeard(list) {
  const T = $("#chatHeard");
  $("#sigEmpty").classList.toggle("hidden", !!(list && list.length));
  if (!list || !list.length) { T.innerHTML = ""; heardMarks = []; drawOverlay(); return; }
  const peer = padPeer;
  // sterkste station bovenaan; bij gelijke sterkte het meest recente eerst
  list = [...list].sort((a, b) => (b.snr - a.snr) || (a.ago - b.ago));
  T.innerHTML = list.map(h => {
    const k = snrKleur(h.snr), ago = h.ago < 60 ? h.ago + " s" : Math.floor(h.ago / 60) + " m";
    const af = afstandNaar(h.grid);
    const plek = [h.grid, af ? af.tekst : "", h.freq ? Math.round(h.freq) + " Hz" : ""].filter(Boolean).join(" · ");
    return `<div class="hrd${(h.call || "").toUpperCase() === peer ? " peer" : ""}" data-call="${esc(h.call)}" title="${esc(ago)}">
      <span class="wimpel" style="background:${k.bg};color:${k.fg}">${sgn(h.snr)}</span>
      <span class="hwie"><b class="call">${esc(h.call)}</b><span class="plek">${esc(plek)}</span></span>
      <span class="spacer"></span><span class="ago">${esc(ago)}</span></div>`; }).join("");
  const nu = Date.now();
  heardMarks = list.filter(h => h.freq > 0).map(h => ({ call: h.call, freq: h.freq, snr: h.snr, ago: h.ago, t: nu - h.ago * 1000 }));
  drawOverlay();
}
$("#chatHeard").addEventListener("click", e => {
  const c = e.target.closest("[data-call]");
  if (c && c.dataset.call) { $("#chatCall").value = c.dataset.call; api("chatConnect", { text: c.dataset.call }); }
});
// klik op een onderstreepte roepnaam in het ontvangstvenster
$("#chatLog").addEventListener("click", e => {
  const c = e.target.closest(".c");
  if (!c) return;
  const call = c.textContent.trim().toUpperCase();
  if (!call || call === (S.myCall || "").toUpperCase()) return;
  $("#chatCall").value = call;
  if (chatState.state !== "verbonden") api("chatConnect", { text: call });
});

async function pollChat() {
  try {
    const s = await fetch("/api/chatstatus").then(r => r.json());
    chatState = s;
    volgVerbinding(s);
    // de regel onder de titel hangt van deze toestand af; hier meteen
    // bijwerken, anders staat er na het openen even "niet verbonden"
    if (S.mode) {
      $("#identLine").textContent = `${T("actief:")} ${S.mode} · ${Math.round(S.bw)} Hz` +
        (s.state === "verbonden" ? ` · ${T("niveau")} ${s.level}`
          : s.state === "uitzenden" ? " · " + T("testuitzending bezig")
            : " · " + T("niet verbonden"));
    }
    $("#chatPeer").textContent = s.peer || "—";
    const vw = $("#verbWimpel");
    const vt = s.state === "verbonden" && s.peer ? T("verbonden met") + " " + s.peer
      : s.state === "verbinden" && s.peer ? T("verbinden met") + " " + s.peer
      : s.state === "uitzenden" ? T("testuitzending bezig") : "";
    vw.textContent = vt; vw.classList.toggle("hidden", !vt);
    vw.classList.toggle("verbonden", s.state === "verbonden");
    $("#gesprekKop").textContent = s.state === "verbonden" && s.peer ? T("Gesprek met") + " " + s.peer : T("Ontvangen");
    const lvlTxt = s.state === "verbonden" ? `${T("niveau")} ${s.level}` : `${T("niveau")} —`;
    $("#chatLvl").textContent = lvlTxt;
    $("#chatWait").classList.toggle("hidden", !s.waiting);
    // aftellen: zo lang wacht de uitzending nog hoogstens op een gat
    const nog = s.waiting ? (s.wachtNog || 0) : 0;
    $("#chatWaitNog").textContent = nog > 0 ? Tf("(nog {0} s)", nog) : "";
    const pk = $("#chatProef");
    if (s.state === "uitzenden" && nog > 0) {
      pk.textContent = Tf("Wacht {0} s", nog);
    } else if (pk.dataset.wacht) {
      pk.textContent = T("Proef…");
    }
    if (s.state === "uitzenden" && nog > 0) pk.dataset.wacht = "1"; else delete pk.dataset.wacht;
    $("#chatBw").textContent = Math.round(s.bw) + " Hz";
    if (s.txFreq !== txFreq) { txFreq = s.txFreq || 0; drawOverlay(); }
    const ft = (txFreq && Math.abs(txFreq - chatFreq) > 1)
      ? `TX ${Math.round(txFreq)} Hz` : `${Math.round(chatFreq)} Hz`;
    $("#chatFreqTag").textContent = ft; $("#wfTag").textContent = ft;
    if (s.freq && Math.abs(s.freq - chatFreq) > 1 && document.activeElement !== $("#cfgChatFreq")) {
      chatFreq = s.freq; drawOverlay();
    }
    $("#chatDot").className = "dot " + (s.state === "verbonden" ? "ok"
      : s.state === "verbinden" || s.state === "uitzenden" ? "err" : "");
    $("#peerSnrTxt").textContent = s.state === "verbonden" ? sgn(s.peerSnr) + " dB" : "—";
    $("#mySnrTxt").textContent = s.state === "verbonden" ? sgn(s.snr) + " dB" : "—";
    $("#blkTxt").textContent = s.blocksOK != null ? `${s.blocksOK} ${T("goed")} / ${s.blocksBad || 0} ${T("fout")}` : "—";
    $("#qCall").value = s.peer || "";
    $("#qGrid").value = s.peerGrid || "";
    const afp = s.peer ? afstandNaar(s.peerGrid) : null;
    $("#chatAfstand").textContent = afp ? `${afp.tekst} · ${afp.br}°` : "—";
    $("#qSnt").value = s.state === "verbonden" ? sgn(s.snr) : "";
    $("#qRcv").value = s.state === "verbonden" ? sgn(s.peerSnr) : "";
    $("#btnLogNow").disabled = s.state !== "verbonden";
    const conn = s.state === "verbonden";
    $("#chatSend").classList.toggle("dim", !conn);
    $("#chatSend").title = T(conn ? "Versturen (Enter)" : "Maak eerst verbinding met een station");
    $("#chatProef").disabled = conn;
    $("#chatProef").title = T(conn
      ? "Kan niet tijdens een verbinding: eerst verbreken"
      : "Proefuitzending naar allen, zonder tegenstation");
    // tijdens een testuitzending is dezelfde knop de stopknop
    const uit = s.state === "uitzenden";
    $("#chatDisconnect").textContent = uit ? T("Stop uitzending") : T("Verbreken");
    $("#chatDisconnect").disabled = s.state === "vrij" || s.state === "uit";
    renderHeard(s.heard);
  } catch (e) { }
}
// meteen één keer ophalen, zodat het scherm bij het openen al klopt en niet
// anderhalve seconde "niet verbonden" toont terwijl het QSO gewoon loopt
pollChat();
setInterval(pollChat, 1500);

$("#chatConnect").onclick = () => {
  const c = $("#chatCall").value.trim().toUpperCase();
  if (!c) { toast("Vul een roepnaam in", "err"); return; }
  api("chatConnect", { text: c });
};
$("#chatDisconnect").onclick = () => api("chatDisconnect");
// wat er uitgaat (roepnaam en locator), zodat je ziet wat er de lucht in gaat
const cqRegel = r => r.msg ? "CQ wordt uitgezonden: " + r.msg : "CQ wordt uitgezonden";
$("#chatCQ").onclick = () => api("chatCQ").then(r => { if (r && r.ok) chatSys(cqRegel(r)); });

function sendChatText() {
  const t = $("#chatText").value.trim();
  if (!t) return;
  if (chatState.state !== "verbonden") { toast("Eerst verbinden met een station", "err"); return; }
  api("chatSend", { text: t }).then(r => {
    if (r && r.ok) {
      $("#chatText").value = "";
    }
  });
}
$("#chatSend").onclick = sendChatText;
$("#chatText").addEventListener("keydown", e => {
  if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); sendChatText(); }
});

// --- macroknoppen, zoals de macrorij in fldigi -----------------------------
// %C% = roepnaam tegenstation, %M% = eigen roepnaam, %L% = eigen locator,
// %R% = ontvangen rapport, %S% = de set die in Instellingen gekozen is.
// De zinnen staan in de instellingen (tabblad Toetsen) en komen met de
// configuratie mee. Deze lijst is alleen wat er staat voordat die binnen is.
let MACROS = [
  { f: "F1", k: "CQ", act: "cq", t: "CQ roepen" },
  { f: "F2", k: "Verbind", act: "conn", t: "Verbinden met het ingevulde station" },
  { f: "F3", k: "Groet", txt: "" }, { f: "F4", k: "Rapport", txt: "" },
  { f: "F5", k: "QTH", txt: "" }, { f: "F6", k: "Rig", txt: "" },
  { f: "F7", k: "Set?", txt: "" }, { f: "F8", k: "73", txt: "" },
];
const MACROTITELS = { F1: "CQ roepen", F2: "Verbinden met het ingevulde station" };

// zetMacros neemt over wat er in de instellingen staat en tekent de rij opnieuw.
function zetMacros(lijst) {
  if (!Array.isArray(lijst) || !lijst.length) return;
  MACROS = lijst.map(m => ({ f: m.f, k: m.k, act: m.act || "", txt: m.txt || "",
    t: MACROTITELS[m.f] }));
  buildMacros();
}
function fillMacro(tpl) {
  // de standaardzinnen gaan in de taal van het scherm de lucht in
  return T(tpl).replace(/%C%/g, chatState.peer || "OM")
    .replace(/%M%/g, S.myCall || "")
    .replace(/%L%/g, S.myGrid || "")
    .replace(/%R%/g, (chatState.snr > -40 ? sgn(chatState.snr) : "?"))
    .replace(/%S%/g, setNaam());
}
// setNaam: merk en model van de gekozen set, voor %S% in de F-toetsen.
// "Geen CAT" en Hamlib zeggen niets over de set zelf; dan een vraag in de
// plaats, zodat je het ziet voordat het de lucht in gaat.
function setNaam() {
  const m = (hdrCfg && hdrCfg.rigModel) || "";
  if (!m || /[()]/.test(m) || (hdrCfg && hdrCfg.demoMode)) return T("(kies je set in Instellingen, Transceiver)");
  const merk = { IC: "Icom", FT: "Yaesu", FTDX: "Yaesu", TS: "Kenwood", K: "Elecraft", KX: "Elecraft", X: "Xiegu", G: "Xiegu", FLEX: "FlexRadio" };
  const vk = (m.match(/^[A-Za-z]+/) || [""])[0].toUpperCase();
  const b = merk[vk];
  return b && !m.startsWith(b) ? b + " " + m : m;
}
function runMacro(m) {
  if (m.act === "cq") api("chatCQ").then(r => { if (r && r.ok) chatSys(cqRegel(r)); });
  else if (m.act === "conn") $("#chatConnect").click();
  else if (m.txt) {
    // staat het venster van de proefuitzending open, dan gaat de zin daarin
    const proef = !$("#proefDlg").classList.contains("hidden");
    const t = proef ? $("#proefTekst") : $("#chatText");
    t.value = (t.value ? t.value.replace(/\s*$/, " ") : "") + fillMacro(m.txt);
    t.focus();
  }
}
function buildMacros() {
  const bar = $("#macroBar");
  bar.innerHTML = "";
  MACROS.forEach((m, i) => {
    const b = document.createElement("button");
    b.innerHTML = `<span class="fk">${m.f}<span class="fkalt"> · Alt ${i + 1}</span></span><span class="fn">${esc(T(m.k))}</span>`;
    // het ballonnetje pas maken bij het aanwijzen: dan in de taal van dat
    // moment en met de roepnaam en het rapport van nu (19-12-2026)
    const ballon = () => (T(m.t || "") || fillMacro(m.txt) || T(m.k)) + ` — ${m.f} / Alt+${i + 1}`;
    b.title = ballon();
    b.addEventListener("mouseenter", () => { b.title = ballon(); });
    b.addEventListener("focus", () => { b.title = ballon(); });
    b.onclick = () => runMacro(m);
    bar.appendChild(b);
  });
}
buildMacros();

// De toetsen. Let op: dit venster is een Edge- of Chrome-venster, en een
// browser houdt een paar functietoetsen voor zichzelf. F1 opent daar hulp en
// F6 verspringt de focus; die toetsen worden niet eens aan de pagina
// doorgegeven, dus preventDefault komt er niet aan te pas. Daarom heeft elke
// macro er een tweede toets bij die geen enkele browser opeist: Alt+1 tot en
// met Alt+8, in dezelfde volgorde als de knoppenrij. Alt+9 verstuurt en
// Alt+0 stopt het zenden.
//
// e.code in plaats van e.key, want met Alt erbij levert e.key op sommige
// toetsindelingen een heel ander teken op.
function toetsAf(e) {
  if (e.ctrlKey || e.metaKey) return;
  if (e.altKey) {
    const m = e.code.match(/^(?:Digit|Numpad)([0-9])$/);
    if (!m) return;
    const n = +m[1];
    if (n >= 1 && n <= MACROS.length) { e.preventDefault(); runMacro(MACROS[n - 1]); return; }
    if (n === 9) { e.preventDefault(); sendChatText(); return; }
    if (n === 0) { e.preventDefault(); api("halt"); }
    return;
  }
  const m = MACROS.find(x => x.f === e.key);
  if (m) { e.preventDefault(); runMacro(m); return; }
  if (e.key === "F9") { e.preventDefault(); sendChatText(); }
  if (e.key === "F10") { e.preventDefault(); api("halt"); }
}
// capture: true, zodat een invoerveld de toets niet eerst wegvangt.
window.addEventListener("keydown", toetsAf, true);

// --- dag en nacht ----------------------------------------------------------
// Twee standen van dezelfde huisstijl. Dag is licht en de standaard; nacht
// is donker, voor wie 's avonds in de shack zit. Thema's van voor 3.3 worden
// omgezet: licht en donkerblauw worden dag, de donkere kleurthema's nacht.
const THEMAS = ["dag", "nacht"];
function themaNaam(naam) {
  if (THEMAS.includes(naam)) return naam;
  return ["rood", "groen", "paars", "zwart"].includes(naam) ? "nacht" : "dag";
}
function setTheme(naam) {
  naam = themaNaam(naam);
  const b = document.body.classList;
  b.remove("dag", "nacht", "light", "thema-rood", "thema-groen", "thema-paars", "thema-zwart");
  b.add(naam);
  if (naam === "dag") b.add("light");
  try { localStorage.setItem("koggeThema", naam); } catch (e) { }
  const sel = $("#cfgThema"); if (sel) sel.value = naam;
  leesKleuren(); drawOverlay(); drawSpec(); tekenPad();
}
try { setTheme(localStorage.getItem("koggeThema") || "dag"); } catch (e) { }
// De knop in de kopbalk wisselt en bewaart alleen het thema. Bewust niet via
// /api/config: dat stopt een lopende uitzending en zet de set opnieuw op.
$("#btnDagNacht").onclick = () => {
  const nieuw = document.body.classList.contains("nacht") ? "dag" : "nacht";
  setTheme(nieuw);
  // op afstand is het thema een keuze van deze browser; het scherm in de
  // shack blijft zoals het is
  if (typeof OPAFSTAND !== "undefined" && OPAFSTAND) return;
  fetch("/api/thema", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ thema: nieuw }) }).catch(() => {});
};

// --- postbus ---------------------------------------------------------------
// Een bericht voor een station dat nu niet in de lucht is. Het programma
// levert het zelf af zodra het die roepnaam hoort.
const postAPI = (body) =>
  fetch("/api/postbus", body ? { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body) } : {}).then(r => r.json()).catch(() => null);

function postTekening(items) {
  const L = $("#postLijst");
  if (!items || !items.length) {
    L.innerHTML = `<div class="leeg">${T("De postbus is leeg.")}</div>`;
    return;
  }
  const woord = { wacht: T("wacht op"), bezig: T("bezig met"), afgeleverd: T("afgeleverd"),
    verlopen: T("verlopen"), gestopt: T("opgegeven") };
  L.innerHTML = items.map(it => `<div class="postrij${it.status === "afgeleverd" ? " af" : ""}">
      <span class="aan">${esc(it.aan)}</span>
      <span class="tk">${esc(it.tekst)}</span>
      <span class="st">${esc(woord[it.status] || it.status)}${it.laatste ? " · " + esc(it.laatste) : ""}</span>
      <button class="ghost small" data-postweg="${it.id}">${T("Weg")}</button>
    </div>`).join("");
  $$("#postLijst button[data-postweg]").forEach(b => {
    b.onclick = async () => {
      const r = await postAPI({ actie: "weg", id: +b.dataset.postweg });
      if (r && r.items) postTekening(r.items);
      if (r && !r.ok && r.msg) toast(r.msg, "err");
    };
  });
}

$("#btnPostOpen").onclick = () => $("#chatPost").click();
$("#chatPost").onclick = async () => {
  $("#postDlg").classList.remove("hidden");
  $("#postRes").textContent = "";
  const r = await postAPI(null);
  if (r && r.ok) postTekening(r.items);
};
$("#postClose").onclick = $("#postKlaar").onclick = () => $("#postDlg").classList.add("hidden");
$("#postZet").onclick = async () => {
  const res = $("#postRes");
  const r = await postAPI({ actie: "zet", aan: $("#postAan").value, tekst: $("#postTekst").value });
  if (!r || !r.ok) {
    res.className = "err"; res.textContent = (r && r.msg) || T("opslaan mislukt");
    return;
  }
  res.className = "ok"; res.textContent = T("In de postbus gelegd.");
  $("#postTekst").value = "";
  postTekening(r.items);
};

// proefuitzending: een regel tekst zonder tegenstation, om met een online
// ontvanger te horen of je doorkomt
function proefStandaard() {
  return "PROEF " + (S.myCall || "") + " " + (S.myGrid || "").slice(0, 6);
}
$("#chatProef").onclick = () => {
  if (!$("#proefTekst").value.trim()) $("#proefTekst").value = proefStandaard().trim();
  proefEta();
  $("#proefDlg").classList.remove("hidden");
};
$("#proefClose").onclick = $("#proefCancel").onclick = () => $("#proefDlg").classList.add("hidden");
$("#proefNiveau").onchange = $("#proefHerhaal").onchange = $("#proefID").onchange = () => proefEta();
$("#proefTekst").oninput = () => proefEta();

let proefBezig = false, proefNogeens = false;
async function proefEta() {
  if (proefBezig) { proefNogeens = true; return; }
  proefBezig = true;
  const r = await fetch("/api/proef", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kijken: true, tekst: $("#proefTekst").value,
      niveau: +$("#proefNiveau").value, herhaal: +$("#proefHerhaal").value,
      id: $("#proefID").value === "1" })
  }).then(r => r.json()).catch(() => null);
  proefBezig = false;
  if (proefNogeens) { proefNogeens = false; proefEta(); return; }
  if (!r || !r.ok) { $("#proefEta").textContent = (r && r.msg) || "—"; return; }
  const sec = Math.round(r.seconden);
  $("#proefEta").textContent = Tf("{0} bytes · {1} pakketjes in {2} uitzendingen · {3} zendtijd", r.bytes, r.blokken, r.bursts,
    sec < 90 ? Tf("{0} seconden", sec) : Tf("{0} minuten", Math.round(sec / 60)));
}

$("#proefSend").onclick = async () => {
  if (chatState.state === "verbonden") { toast("Verbreek eerst de verbinding", "err"); return; }
  if (chatState.state === "uitzenden") { toast("Er loopt al een uitzending; stop die eerst", "err"); return; }
  const tekst = $("#proefTekst").value.trim();
  if (!tekst) { toast("Vul eerst een tekst in", "err"); return; }
  $("#proefDlg").classList.add("hidden");
  chatSys("proefuitzending gestart…");
  let r = null, fout = "";
  try {
    r = await fetch("/api/proef", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tekst, niveau: +$("#proefNiveau").value,
        herhaal: +$("#proefHerhaal").value, id: $("#proefID").value === "1" })
    }).then(r => r.json());
  } catch (e) { fout = String(e && e.message || e); }
  if (!r || !r.ok) {
    const msg = (r && r.msg) || fout || "proefuitzending mislukt";
    toast(msg, "err");
    chatSys("proefuitzending niet gestart: " + msg);
  }
};

// --- verplichte instelronde bij de eerste start ---------------------------
// Zonder roepnaam en zonder gekozen set heeft zenden geen zin; daarom moet
// dit eerst af. Alles wat hier staat is later ook te wijzigen onder
// Instellingen, maar een keer moet het bewust gekozen zijn.
let wzStap = 1;
const wzNodig = c => !c.setupDone || !c.myCall;

function openWizard() {
  Promise.all([fetch("/api/config").then(r => r.json()), fetch("/api/devices").then(r => r.json())])
    .then(([c, d]) => {
      cfg = c; devs = d;
      $("#wzCall").value = c.myCall || ""; $("#wzGrid").value = c.myGrid || "";
      const merken = [...new Set(devs.rigs.map(r => r.brand))];
      $("#wzBrand").innerHTML = merken.map(b => `<option>${esc(b)}</option>`).join("");
      const cur = devs.rigs.find(r => r.model === c.rigModel) || devs.rigs[0];
      $("#wzBrand").value = cur.brand; wzModellen(cur.model);
      opts($("#wzPort"), d_(devs.ports), c.port, "—");
      $("#wzBaud").value = String(c.baud || 19200);
      $("#wzCiv").value = (c.civAddr || 0).toString(16).toUpperCase().padStart(2, "0");
      // bij een eerdere instelronde telt de eigen keuze; de eerste keer
      // beslist de voorinstelling van het model
      if (c.setupDone && c.pttMethod) $("#wzPtt").value = c.pttMethod;
      $("#wzRigHost").value = c.rigctldHost || "127.0.0.1";
      $("#wzRigPort").value = String(c.rigctldPort || 4532);
      $("#wzDemo").checked = !!c.demoMode;
      $("#wzMelden").checked = !!c.melden;
      opts($("#wzIn"), d_(devs.ins), c.audioIn, "Windows-standaard");
      opts($("#wzOut"), d_(devs.outs), c.audioOut, "Windows-standaard");
      wzStap = 1; wzToon();
      $("#wizard").classList.remove("hidden");
      $("#wzCall").focus();
    });
}
function wzPreset() { return devs.rigs.find(r => r.model === $("#wzModel").value) || {}; }
function wzModellen(sel) {
  const ms = devs.rigs.filter(r => r.brand === $("#wzBrand").value);
  $("#wzModel").innerHTML = ms.map(r => `<option value="${esc(r.model)}">${esc(T(r.model))}</option>`).join("");
  $("#wzModel").value = sel && ms.some(r => r.model === sel) ? sel : ms[0].model;
  wzToepassen();
}
function wzToepassen() {
  const r = wzPreset();
  $("#wzNote").textContent = r.note || "";
  if (r.baud) $("#wzBaud").value = String(r.baud);
  if (r.civ) $("#wzCiv").value = r.civ.toString(16).toUpperCase();
  $("#wzPtt").value = r.protocol === "none" ? "vox" : "cat";
  const hamlib = r.source === "rigctld", geen = r.protocol === "none";
  $$(".w-civ").forEach(e => e.classList.toggle("hidden", r.protocol !== "icom" || hamlib));
  $$(".w-rigctld").forEach(e => e.classList.toggle("hidden", !hamlib));
  [["#wzPort"], ["#wzBaud"]].forEach(([s]) => {
    const l = $(s).closest("label"); if (l) l.classList.toggle("hidden", hamlib);
  });
  $("#wzTestRes").textContent = "";
}
// thema en taal werken meteen, nog voor je opslaat
$("#cfgThema").onchange = e => setTheme(e.target.value);
$("#btnMeldTest").onclick = async () => {
  const el = $("#meldStand"); el.className = "muted"; el.textContent = T("Bezig…");
  // eerst opslaan, anders proeft hij met de oude instellingen
  await fetch("/api/config", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...cfg, melden: true, meldURL: $("#cfgMeldURL").value.trim(), meldSleutel: $("#cfgMeldSleutel").value.trim() }) });
  // melden staat nu aan, dus het vinkje ook; anders zet Opslaan het weer uit
  $("#cfgMelden").checked = true;
  const j = await fetch("/api/cmd", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cmd: "meldTest" }) }).then(r => r.json()).catch(() => ({ ok: false, msg: "geen antwoord" }));
  if (!j.ok && /^OK:/.test(j.msg || "")) { j.ok = true; j.msg = j.msg.slice(3); }
  el.className = j.ok ? "ok" : "err";
  el.textContent = j.msg || (j.ok ? T("Gelukt — de melding is aangekomen") : "");
};
// de taal werkt meteen en wordt meteen bewaard, ook zonder op Opslaan te drukken
function kiesTaal(code) {
  zetTaal(code);
  buildMacros(); // knopnamen en ballonnetjes van F1-F8 in de nieuwe taal
  tekenPad();    // het onderschrift van het pad in de nieuwe taal
  haalActief();  // en de lijst "Nu in de lucht" (die tekst staat er al en wordt anders niet terugvertaald)
  for (const o of [cfg, hdrCfg]) if (o) o.taal = TAALNU;
  $("#cfgTaal").value = TAALNU; $("#hdrTaal").value = TAALNU;
  fetch("/api/cmd", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cmd: "taal", text: TAALNU }) }).catch(() => {});
}
$("#cfgTaal").onchange = e => { kiesTaal(e.target.value); taalHerladen = true; };
$("#hdrTaal").onchange = e => { kiesTaal(e.target.value); herlaadNaTaal(); };
$("#cfgEenheid").value = eenheid();
$("#cfgEenheid").onchange = e => {
  try { localStorage.setItem("koggeEenheid", e.target.value); } catch (x) { }
  pollChat();
};

$("#wzBrand").onchange = () => wzModellen();
$("#wzModel").onchange = wzToepassen;
// kiest iemand een echte poort, dan is demo-modus niet meer bedoeld
$("#wzPort").onchange = () => { if ($("#wzPort").value) $("#wzDemo").checked = false; };
$("#wzPorts").onclick = () => fetch("/api/devices").then(r => r.json()).then(d => {
  devs = d; opts($("#wzPort"), d_(d.ports), $("#wzPort").value, "—");
});
// wat de instelronde bij elkaar heeft gesprokkeld, als configuratie
function wzConfig() {
  const r = wzPreset();
  const c = { ...cfg };
  c.myCall = $("#wzCall").value.trim().toUpperCase();
  c.myGrid = $("#wzGrid").value.trim();
  c.demoMode = $("#wzDemo").checked;
  c.melden = $("#wzMelden").checked;
  c.rigModel = $("#wzModel").value;
  c.rigProtocol = r.protocol || "none";
  c.rigSource = r.source === "rigctld" ? "rigctld" : "civ";
  if (r.digits) c.yaesuDigits = r.digits;
  c.port = $("#wzPort").value;
  c.baud = +$("#wzBaud").value || 19200;
  c.stopBits = r.stopBits || 1;
  c.civAddr = parseInt($("#wzCiv").value || "0", 16) || 0;
  c.pttMethod = $("#wzPtt").value;
  c.rigctldHost = $("#wzRigHost").value.trim() || "127.0.0.1";
  c.rigctldPort = +$("#wzRigPort").value || 4532;
  c.audioIn = $("#wzIn").value; c.audioOut = $("#wzOut").value;
  return c;
}
function wzToon() {
  $$(".wstep").forEach(e => e.classList.toggle("hidden", +e.dataset.w !== wzStap));
  $("#wizStap").textContent = Tf("stap {0} van 3", wzStap);
  $("#wzTerug").classList.toggle("hidden", wzStap === 1);
  $("#wzVerder").textContent = wzStap === 3 ? "Klaar" : "Verder";
  if (wzStap === 3) {
    const c = wzConfig(), r = wzPreset();
    const cat = c.demoMode ? "demo-modus, geen set"
      : c.rigSource === "rigctld" ? `${r.model} ${T("via rigctld op")} ${c.rigctldHost}:${c.rigctldPort}`
      : c.rigProtocol === "none" ? "geen CAT; frequentie met de hand"
      : `${r.model} op ${c.port || "(geen poort!)"} · ${c.baud} Bd · PTT ${c.pttMethod.toUpperCase()}`;
    $("#wzSamen").innerHTML = `<b>${esc(c.myCall || "—")}</b> in <b>${esc(c.myGrid || "—")}</b><br>${esc(cat)}`;
  }
}
$("#wzTerug").onclick = () => { if (wzStap > 1) { wzStap--; wzToon(); } };
$("#wzTest").onclick = async () => {
  const r = $("#wzTestRes"); r.className = "muted"; r.textContent = "Bezig…";
  const j = await fetch("/api/testcat", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(wzConfig()) }).then(r => r.json());
  r.className = j.ok ? "ok" : "err"; r.textContent = j.msg;
};
$("#wzVerder").onclick = async () => {
  if (wzStap === 1) {
    const call = $("#wzCall").value.trim().toUpperCase();
    if (!/^[A-Z0-9/]{3,11}$/.test(call)) { toast("Vul je roepnaam in (3–11 tekens)", "err"); $("#wzCall").focus(); return; }
    const grid = $("#wzGrid").value.trim();
    if (grid && !/^[A-Ra-r]{2}[0-9]{2}([A-Xa-x]{2})?$/.test(grid)) { toast("Locator ongeldig (bijv. JO22 of JO22ns)", "err"); return; }
    wzStap = 2; wzToon(); return;
  }
  if (wzStap === 2) {
    const r = wzPreset(), c = wzConfig();
    if (!c.demoMode && r.protocol !== "none" && r.source !== "rigctld" && !c.port) {
      toast("Kies de COM-poort van je set, of vink demo-modus aan", "err"); return;
    }
    wzStap = 3; wzToon(); return;
  }
  const c = wzConfig(); c.setupDone = true;
  await fetch("/api/config", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(c) });
  cfg = c;
  $("#wizard").classList.add("hidden");
  toast("Klaar — veel plezier op de band", "ok");
  loadBands(); loadHeader();
};

// --- logboek doorsturen ----------------------------------------------------
// Testen en opsturen werken met de opgeslagen instellingen, dus eerst
// opslaan: anders kijkt het programma naar de vorige sleutel.
const logAPI = (actie, waar) =>
  fetch("/api/log", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ actie, waar }) }).then(r => r.json()).catch(() => null);

function logMelding(r) {
  const el = $("#logRes");
  if (!r) { el.className = "err"; el.textContent = T("geen antwoord van het programma"); return; }
  el.className = r.ok ? "ok" : "err";
  el.textContent = r.msg || (r.ok ? T("gelukt") : T("mislukt"));
}
async function logKnop(knop, actie, waar, vraag) {
  if (vraag && !confirm(vraag)) return;
  const oud = knop.textContent;
  knop.disabled = true; knop.textContent = T("bezig…");
  $("#logRes").className = "muted"; $("#logRes").textContent = T("bezig…");
  logMelding(await logAPI(actie, waar));
  knop.disabled = false; knop.textContent = oud;
}
$$("[data-logtest]").forEach(b => b.onclick = () => logKnop(b, "test", b.dataset.logtest));
$$("[data-logup]").forEach(b => b.onclick = () => logKnop(b, "upload", b.dataset.logup,
  T("Het hele logboek opsturen? Contacten die er al staan worden overgeslagen of bijgewerkt.")));
$("#btnGtProef").onclick = () => logKnop($("#btnGtProef"), "gtproef");

// --- nieuwe versie: een balk onderin, eenmaal per versie ---------------------
function toonUpdate(u) {
  // Geen balk meer die over het scherm zweeft: alleen een rustig knopje in de
  // kopbalk. Wie erop klikt, krijgt een venster met de uitleg en de knoppen.
  const pil = $("#updatePil"), dlg = $("#updateDlg");
  if (!pil) return;
  const stand = $("#updateStand");
  if (stand && u) {
    stand.textContent = u.fout ? " Laatste poging: " + u.fout
      : u.gekeken ? " Laatst gekeken: " + u.gekeken + " UTC." : "";
  }
  if (!u || !u.versie || u.weg) { pil.classList.add("hidden"); return; }
  pil.textContent = `${T("Update")} ${u.versie} ${T("klaar")}`;
  pil.classList.remove("hidden");
  const taal = (typeof TAALNU === "string" ? TAALNU : "nl");
  const nieuw = u.nieuw ? (u.nieuw[taal] || u.nieuw.nl || u.nieuw.en || "") : "";
  $("#updateTekst").textContent = `KOGGE Chat ${u.versie}${u.fase ? " " + u.fase : ""} ${T("staat klaar")}` +
    (nieuw ? ": " + nieuw : ".");
  const link = $("#updateLink");
  link.href = u.bestand || u.pagina || "https://koggemode.org/";
  link.textContent = vt(u.kanBijwerken ? "Zelf ophalen" : "Ophalen");
  const knop = $("#btnBijwerken"), st = $("#bijStand"), b = u.bij || {};
  // de knop alleen weghalen als er echt niets te doen is; niet heen en weer
  // laten springen terwijl het venster open staat
  // let op: zonder !! is dit soms undefined, en dan wisselt toggle() bij elke
  // statusmelding - daardoor sprong de oude updatebalk op en neer
  const weg = !!(!u.kanBijwerken || b.bezig || b.klaar);
  if (dlg.classList.contains("hidden") || weg) knop.classList.toggle("hidden", weg);
  if (b.bezig) st.textContent = vt("Ophalen…") + " " + (b.pct || 0) + " %";
  else if (b.klaar) st.textContent = vt("Gecontroleerd. De installer start; KOGGE Chat sluit af.");
  else if (b.fout) st.textContent = vt("Bijwerken lukte niet:") + " " + b.fout;
  else st.textContent = "";
}
$("#updatePil").onclick = () => $("#updateDlg").classList.remove("hidden");
$("#updateClose").onclick = () => $("#updateDlg").classList.add("hidden");
// Eerst een tweede klik vragen: het programma sluit af, ook midden in een
// verbinding.
let bijVraag = 0;
$("#btnBijwerken").onclick = async () => {
  const knop = $("#btnBijwerken");
  if (Date.now() - bijVraag > 6000) {
    bijVraag = Date.now();
    knop.textContent = vt("Zeker? KOGGE Chat sluit af – klik nogmaals");
    setTimeout(() => { if (Date.now() - bijVraag >= 6000) knop.textContent = vt("Nu bijwerken"); }, 6100);
    return;
  }
  bijVraag = 0;
  knop.textContent = vt("Nu bijwerken");
  knop.classList.add("hidden");
  $("#bijStand").textContent = vt("Ophalen…");
  await api("bijwerken");
};
$("#updateWeg").onclick = async () => {
  $("#updateDlg").classList.add("hidden");
  $("#updatePil").classList.add("hidden");
  await api("updateWeg");
};
$("#btnUpdateNu").onclick = async () => {
  const stand = $("#updateStand");
  if (stand) stand.textContent = " Even kijken…";
  const r = await api("updateNu");
  if (stand && r && r.ok === false) stand.textContent = " " + (r.err || "het lukte niet");
};

// --- de zinnen achter F1 tot en met F8 -------------------------------------
function tekenMacroRijen(lijst) {
  const vak = $("#macroRijen");
  if (!vak) return;
  vak.innerHTML = "";
  for (const m of lijst) {
    const r = document.createElement("div");
    r.className = "macrorij";
    // De standaardzinnen staan in het Nederlands opgeslagen en worden bij
    // gebruik vertaald. Hier tonen we ze dus ook vertaald; wie niets aan een
    // veld verandert, houdt de opgeslagen (taalvolgende) tekst - zie
    // leesMacroRijen. Eigen zinnen hebben geen vertaling en blijven zoals ze zijn.
    const k = m.k || "", tx = m.txt || "";
    r.innerHTML = `<span class="fnaam">${esc(m.f)}</span>` +
      `<input data-mk="${esc(m.f)}" maxlength="12" value="${esc(T(k))}" data-orig="${esc(k)}" placeholder="${esc(T("knop"))}">` +
      (m.act
        ? `<input value="${esc(T(m.act === "cq" ? "roept CQ" : "verbindt met het ingevulde station"))}" disabled>`
        : `<input data-mt="${esc(m.f)}" maxlength="300" value="${esc(T(tx))}" data-orig="${esc(tx)}" placeholder="${T("de zin die in het invoerveld komt")}">`);
    vak.appendChild(r);
  }
}
// Staat er in een veld nog precies de vertaling van wat er opgeslagen was,
// dan blijft het opgeslagen origineel staan (zodat het de taal blijft volgen).
function macroVeld(el, terug) {
  if (!el) return terug;
  const orig = el.dataset.orig;
  if (orig !== undefined && el.value === T(orig)) return orig;
  return el.value;
}
function leesMacroRijen() {
  return MACROS.map(m => ({
    f: m.f,
    k: macroVeld($(`[data-mk="${m.f}"]`), m.k) || m.k,
    act: m.act || "",
    txt: m.act ? "" : (macroVeld($(`[data-mt="${m.f}"]`), "") || ""),
  }));
}
$("#btnMacroStandaard").onclick = () => {
  tekenMacroRijen([
    { f: "F1", k: "CQ", act: "cq" },
    { f: "F2", k: "Verbind", act: "conn" },
    { f: "F3", k: "Groet", txt: "Goedemiddag %C%, bedankt voor de verbinding. Hier %M% in %L%." },
    { f: "F4", k: "Rapport", txt: "Je komt hier binnen met %R% dB. Hoe ben ik bij jou?" },
    { f: "F5", k: "QTH", txt: "Mijn QTH is %L%. Hoe is het weer bij jou?" },
    { f: "F6", k: "Rig", txt: "Mijn set is een %S%." },
    { f: "F7", k: "Set?", txt: "Wat voor set en antenne gebruik je daar?" },
    { f: "F8", k: "73", txt: "Bedankt voor het QSO %C%, 73 en tot ziens. %M% sluit af." },
  ]);
};

// --- feedback: op- en aanmerkingen -------------------------------------
$("#enqSend").onclick = async () => {
  const tekst = $("#enqTekst").value.trim();
  const res = $("#enqRes");
  if (!tekst) { res.className = "err"; res.textContent = T("Er staat nog niets in het bericht."); return; }
  res.className = "muted"; res.textContent = T("bezig…");
  $("#enqSend").disabled = true;
  const r = await fetch("/api/enquete", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ soort: $("#enqSoort").value, tekst,
      call: $("#enqCall").value.trim().toUpperCase(), email: $("#enqMail").value.trim(),
      systeem: $("#enqSysteem").checked ? "" : "-",
      transceiver: $("#enqRig").value.trim(), computer: $("#enqPc").value.trim(),
      os: $("#enqOs").value.trim(), foutcode: $("#enqFout").value.trim(),
      bijlage: enqBijlage || "" })
  }).then(r => r.json()).catch(() => null);
  $("#enqSend").disabled = false;
  if (r && r.ok) {
    res.className = "ok"; res.textContent = T("Verzonden. Dank je wel — ik lees het en reageer zo snel mogelijk.");
    $("#enqTekst").value = ""; $("#enqFout").value = ""; zetBijlage("");
  } else {
    res.className = "err";
    res.textContent = (r && r.msg ? r.msg : T("versturen mislukt")) + " · " +
      T("kopieer de tekst en mail hem naar feedback@koggemode.org");
  }
};
$("#enqKopie").onclick = () => {
  const t = `[${$("#enqSoort").value}] ${$("#enqCall").value} — KOGGE Chat ${S.versie || ""}\n` +
    `Transceiver: ${$("#enqRig").value}\nComputer: ${$("#enqPc").value}\n` +
    `Besturingssysteem: ${$("#enqOs").value}\nFoutmelding: ${$("#enqFout").value}\n\n` +
    $("#enqTekst").value;
  navigator.clipboard.writeText(t).then(
    () => toast(T("Tekst gekopieerd"), "ok"),
    () => toast(T("kopiëren lukt niet"), "err"));
};

// --- poort vrijmaken -------------------------------------------------------
// Een COM-poort gaat maar bij één programma tegelijk open. Dit venster laat
// zien wat er draait, sluit het desnoods af, en kan de poort ook van deze
// kant loslaten zodat een ander programma erbij kan.
const poortAPI = (actie, extra = {}) =>
  fetch("/api/poort", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ actie, ...extra }) }).then(r => r.json()).catch(() => null);

function poortMelding(r) {
  const st = $("#poortStatus");
  if (!r) { st.textContent = T("geen antwoord van het programma"); st.className = "note err"; return; }
  st.textContent = r.msg || (r.ok ? T("gelukt") : T("mislukt"));
  st.className = "note " + (r.ok ? "ok" : "err");
}

async function poortLijst() {
  const r = await poortAPI("programmas");
  const L = $("#poortLijst");
  if (!r || !r.kan) {
    L.innerHTML = `<div class="leeg">${T("Programma's afsluiten kan alleen op Windows.")}</div>`;
    return;
  }
  const p = r.progs || [];
  if (!p.length) { L.innerHTML = `<div class="leeg">${T("Geen bekende CAT-programma's actief.")}</div>`; return; }
  L.innerHTML = p.map(x => `<div class="pr" data-pid="${x.pid}">
      <span class="nm">${esc(x.naam)}${x.zelf ? " (" + T("dit programma") + ")" : ""}</span>
      <span class="ti">${esc(x.titel || "")}</span>
      <button class="ghost small" data-sluit="${x.pid}">${T("Afsluiten")}</button></div>`).join("");
  $$("#poortLijst button[data-sluit]").forEach(b => {
    b.onclick = async () => {
      const pid = +b.dataset.sluit;
      const zelf = p.find(x => x.pid === pid && x.zelf);
      if (zelf && !confirm(T("Dit is KOGGE Chat zelf. Toch afsluiten?"))) return;
      b.disabled = true; b.textContent = T("bezig…");
      let r = await poortAPI("sluit", { pid });
      if (r && !r.ok && /forceren/i.test(r.msg || "")) {
        if (confirm(r.msg)) r = await poortAPI("sluit", { pid, force: true });
      }
      poortMelding(r);
      await poortLijst();
      if (r && r.ok) poortMelding(await poortAPI("test"));
    };
  });
}

async function openPoortDlg() {
  $("#poortDlg").classList.remove("hidden");
  $("#poortStatus").textContent = T("bezig…");
  poortMelding(await poortAPI("test", { poort: $("#cfgPort").value, baud: +$("#cfgBaud").value || 0 }));
  poortLijst();
}
$("#btnPoort").onclick = openPoortDlg;
$("#poortClose").onclick = $("#poortKlaar").onclick = () => $("#poortDlg").classList.add("hidden");
$("#poortTest").onclick = async () =>
  poortMelding(await poortAPI("test", { poort: $("#cfgPort").value, baud: +$("#cfgBaud").value || 0 }));
$("#poortLos").onclick = async () => { poortMelding(await poortAPI("los")); poortLijst(); };
$("#poortPak").onclick = async () => { poortMelding(await poortAPI("pak")); poortLijst(); };

// --- bevestigen welke set je gebruikt --------------------------------------
// Bij elke start één vraag: is dit nog de set waarmee je werkt? Het kost een
// klik en voorkomt dat je zendt met de poort of het CI-V-adres van gisteren.
let rcGevraagd = false;   // één keer per start, niet na elke opgeslagen instelling
function openRadioCheck(c) {
  if (rcGevraagd) return;
  rcGevraagd = true;
  let regel;
  if (c.demoMode) regel = "demo-modus — er gaat niets de lucht in";
  else if (c.rigSource === "rigctld") regel = `${c.rigModel || "via Hamlib"} · ${T("rigctld op")} ${c.rigctldHost}:${c.rigctldPort}`;
  else if (!c.rigProtocol || c.rigProtocol === "none") regel = T("geen CAT — frequentie met de hand, PTT via") + " " + (c.pttMethod || "VOX").toUpperCase();
  else regel = `${c.rigModel} · ${c.port || "geen poort"} · ${c.baud} Bd · PTT ${(c.pttMethod || "cat").toUpperCase()}` +
    (c.rigProtocol === "icom" ? ` · CI-V ${(c.civAddr || 0).toString(16).toUpperCase()}` : "");
  // de set in de kop, zodat je met één blik ziet waar het over gaat
  const setNaam = c.demoMode ? T("demo-modus")
    : (c.rigModel || (c.rigSource === "rigctld" ? "Hamlib" : T("geen CAT")));
  $("#rcTitel").textContent = setNaam + " — " + T("klopt dat?");
  $("#rcSamen").innerHTML = `<b>${esc(c.myCall || "—")}</b> in <b>${esc(c.myGrid || "—")}</b><br>${esc(regel)}`;
  $("#rcStatus").textContent = "";
  $("#rcStatus").classList.add("hidden");
  $("#radioCheck").classList.remove("hidden");
  $("#rcOk").focus();
  // de stand van de CAT-verbinding erbij, zodra die bekend is
  if (!c.demoMode && c.rigProtocol && c.rigProtocol !== "none") {
    fetch("/api/state").then(r => r.json()).then(s => {
      $("#rcStatus").textContent = s.rigOK ? T("CAT antwoordt:") + " " + (s.rigStatus ? T(s.rigStatus) : T("verbonden"))
        : "CAT: " + (s.rigStatus ? T(s.rigStatus) : T("nog geen antwoord van de set"));
      $("#rcStatus").classList.remove("hidden");
    }).catch(() => { });
  }
}
$("#rcOk").onclick = () => $("#radioCheck").classList.add("hidden");
$("#rcAnders").onclick = () => { $("#radioCheck").classList.add("hidden"); openSettings(); setTimeout(() => toonTab("rig"), 60); };

// --- beeldvullend ------------------------------------------------------------
// Zonder Windows-balken, zoals de Spot-kaart. Esc of F11 brengt je terug. Een
// browser staat dit alleen toe na een klik of toets, daarom een knop.
function volAanUit() {
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  else document.documentElement.requestFullscreen({ navigationUI: "hide" }).catch(() => {});
}
document.getElementById("btnVol").onclick = volAanUit;
document.addEventListener("keydown", e => {
  if (e.key === "F11") { e.preventDefault(); volAanUit(); }
});
document.addEventListener("fullscreenchange", () => {
  const vol = !!document.fullscreenElement;
  document.body.classList.toggle("vol", vol);
  const tt = x => typeof T === "function" ? T(x) : x;
  document.getElementById("btnVol").title = tt(vol ? "Terug naar het venster (Esc)" : "Beeldvullend (F11 of Esc terug)");
  window.dispatchEvent(new Event("resize"));
});

// Steunen: het hartje in de bovenbalk
$("#btnSteun").onclick = () => $("#steunDlg").classList.remove("hidden");
$("#steunClose").onclick = $("#steunLater").onclick = $("#steunPaypal").onclick =
  () => $("#steunDlg").classList.add("hidden");

// --- feedback: apparatuur, foutmelding en schermafdruk ----------------------
let enqBijlage = "";
function zetBijlage(url) {
  enqBijlage = url;
  $("#enqVoorbeeld").classList.toggle("hidden", !url);
  $("#enqImg").src = url || "";
  $("#enqGrootte").textContent = url ? Math.round(url.length * 0.75 / 1024) + " kB" : "";
}
// verkleinen tot hooguit 1920 pixels breed; PNG als dat klein blijft, anders JPEG
function leesAfbeelding(bestand) {
  if (!bestand || !/^image\//.test(bestand.type)) return;
  const img = new Image();
  img.onload = () => {
    const f = Math.min(1, 1920 / img.naturalWidth);
    const c = document.createElement("canvas");
    c.width = Math.round(img.naturalWidth * f); c.height = Math.round(img.naturalHeight * f);
    c.getContext("2d").drawImage(img, 0, 0, c.width, c.height);
    let url = c.toDataURL("image/png");
    for (let q = 0.88; url.length > 1500000 && q >= 0.4; q -= 0.12) url = c.toDataURL("image/jpeg", q);
    if (url.length > 3000000) { toast(T("de schermafdruk is te groot"), "err"); return; }
    zetBijlage(url);
    URL.revokeObjectURL(img.src);
  };
  img.src = URL.createObjectURL(bestand);
}
$("#enqKies").onclick = () => $("#enqBestand").click();
$("#enqBestand").onchange = e => { leesAfbeelding(e.target.files[0]); e.target.value = ""; };
$("#enqWeg").onclick = () => zetBijlage("");
document.addEventListener("paste", e => {
  if ($("#s-zeg").classList.contains("hidden") || $("#settings").classList.contains("hidden")) return;
  for (const it of (e.clipboardData && e.clipboardData.items) || []) {
    if (it.type.startsWith("image/")) { e.preventDefault(); leesAfbeelding(it.getAsFile()); return; }
  }
});
// velden vooraf invullen met wat het programma weet; alleen lege velden
function vulEnquete() {
  fetch("/api/systeeminfo").then(r => r.json()).then(i => {
    if (!$("#enqRig").value && i.transceiver) $("#enqRig").value = i.transceiver;
    if (!$("#enqPc").value && i.computer) $("#enqPc").value = i.computer;
    if (!$("#enqOs").value && i.os) $("#enqOs").value = i.os;
  }).catch(() => {});
  const rs = ($("#rigStatus") && $("#rigStatus").textContent) || "";
  const fout = /mislukt|fout|error|kan niet|cannot/i.test(rs) ? rs : laatsteFout;
  if (!$("#enqFout").value && fout && $("#enqSoort").value === "fout") $("#enqFout").value = fout;
}
$("#enqSoort").addEventListener("change", vulEnquete);
$$('.stab[data-s="zeg"]').forEach(t => t.addEventListener("click", vulEnquete));
// de knop in de bovenbalk: meteen naar het tabblad Feedback
$("#btnFeedback").onclick = () => {
  openSettings(false);
  setTimeout(() => { toonTab("zeg"); vulEnquete(); }, 150);
};


// ============================================================ 3.5
// --- Nu in de lucht ---------------------------------------------------------
// De stations die de stationskaart het afgelopen halfuur zag. Klik erop en het
// programma zet band, modus en frequentie zo dat je dat station hoort.
let actiefData = [];
async function haalActief() {
  let d;
  try { d = await fetch("/api/actief").then(r => r.json()); } catch (e) { return; }
  $("#actiefPanel").classList.toggle("hidden", !!d.uit);
  if (d.uit) return;
  actiefData = d.stations || [];
  const L = $("#actiefLijst");
  L.innerHTML = actiefData.map((s, i) => `
    <div class="ar${s.geleden < 180 ? " vers" : ""}" data-i="${i}" title="${esc(T("Klik: band, modus en frequentie van dit station instellen") + (s.grid ? " · " + s.grid : "") + (s.snr != null ? " · " + s.snr + " dB" : ""))}">
      <b>${esc(s.call)}</b><span>${esc(s.band)}</span>
      <span class="fq">${(s.freq / 1000).toFixed(1)} kHz</span><span>${esc((s.mode || "").replace("CHAT-", ""))}</span>
      <span class="st">${s.geleden < 60 ? T("nu") : Math.round(s.geleden / 60) + " min"}</span>
    </div>`).join("");
  $("#actiefHint").textContent = d.fout ? T("Stationskaart niet bereikbaar")
    : T("Nog niemand gezien in het afgelopen halfuur.");
  $("#actiefHint").classList.toggle("hidden", actiefData.length > 0 && !d.fout);
  for (const r of L.querySelectorAll(".ar")) r.onclick = () => stemAf(actiefData[+r.dataset.i]);
}

// stemAf zet band, modus en (zo nodig) de dial zo dat het station in de
// waterval valt, en zet daar de chatfrequentie neer.
async function stemAf(s) {
  if (!s) return;
  await api("band", { text: s.band });
  if (s.mode && s.mode !== S.mode) await api("mode", { text: s.mode });
  const c = await fetch("/api/config").then(r => r.json()).catch(() => null);
  const b = c && (c.bands || []).find(x => x.name === s.band);
  let dial = b ? b.dialHz : 0, toon = s.freq - dial;
  if (!dial || toon < 300 || toon > 2400) {
    // valt buiten het doorlaatgebied: de dial zo zetten dat het station op 1000 Hz ligt
    dial = s.freq - 1000; toon = 1000;
    await api("dial", { hz: dial });
  }
  await api("chatFreq", { f: toon });
  chatFreq = toon; drawOverlay();
  $("#chatCall") && ($("#chatCall").value = s.call);
  toast(`${s.call}: ${s.band} · ${(s.freq / 1000).toFixed(1)} kHz · ${(s.mode || "").replace("CHAT-", "")}`, "ok");
}
$("#btnActiefVers").onclick = () => { haalActief(); };
haalActief();
setInterval(haalActief, 60000);

// --- Geen audio -------------------------------------------------------------
function toonGeenAudio(s) {
  const g = s.geenAudio || "";
  $("#geenAudio").classList.toggle("hidden", !g);
  if (!g) return;
  $("#geenAudioKop").textContent = g === "fout" ? T("De audio-ingang werkt niet")
    : g === "geen" ? T("Er komt geen audio binnen") : T("De audio-ingang is stil");
  $("#geenAudioTxt").textContent = g === "stil"
    ? T("Staat de squelch (SQL) dicht? Draai hem helemaal open: bij een dichte squelch komt er alleen geluid als er een sterk signaal is. Klopt de audio-ingang onder Instellingen → Audio?")
    : T("Staat de set aan en is de USB-kabel erin? Klopt de audio-ingang onder Instellingen → Audio?");
}
$("#geenAudioIn").onclick = () => { openSettings(); setTimeout(() => toonTab("audio"), 300); };

// --- Skeds ------------------------------------------------------------------
let skeds = [];
const skedGemeld = new Set();
function skedTijd(k) { return new Date(k.utc).getTime(); }
function fmtMs(ms) { const d = new Date(ms); return d.toISOString().slice(0, 16).replace("T", " "); }
async function laadSkeds() {
  try { skeds = (await fetch("/api/skeds").then(r => r.json())).skeds || []; } catch (e) { skeds = []; }
  toonSkeds();
}
async function bewaarSkeds() {
  const r = await fetch("/api/skeds", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ skeds }) })
    .then(x => x.json()).catch(() => ({ ok: false, msg: "geen antwoord van het programma" }));
  if (r && r.ok === false) toast(r.msg || "geen antwoord van het programma", "err");
  toonSkeds();
}
function toonSkeds() {
  const nu = Date.now();
  // afgelopen skeds (langer dan een half uur geleden) verdwijnen vanzelf
  const voor = skeds.length;
  skeds = skeds.filter(k => skedTijd(k) > nu - 30 * 60000).sort((a, b) => skedTijd(a) - skedTijd(b));
  if (skeds.length !== voor) bewaarSkeds();
  $("#skedLijst").innerHTML = skeds.map(k => {
    const t = skedTijd(k), m = Math.round((t - nu) / 60000);
    const wanneer = m > 0 ? (m < 120 ? `${T("over")} ${m} min` : fmtMs(t) + " UTC") : T("nu");
    return `<div class="wr${m <= 5 ? " nu" : ""}"><span class="aan">Sked ${esc(k.call)}</span>
      <span class="tk">${esc(k.band)}${k.khz ? " · " + esc(k.khz) + " kHz" : ""}${k.notitie ? " · " + esc(k.notitie) : ""}</span>
      <span class="st">${wanneer}</span></div>`;
  }).join("");
  $("#skedRijen").innerHTML = skeds.map((k, i) => `<div class="sr"><b>${fmtMs(skedTijd(k))} UTC</b>
    <span>${esc(k.call)} · ${esc(k.band)}${k.khz ? " · " + esc(k.khz) + " kHz" : ""}</span>
    <button class="sbtn wg" data-i="${i}">${T("Verwijderen")}</button></div>`).join("")
    || `<div class="muted small">${T("Nog geen skeds.")}</div>`;
  for (const b of $$("#skedRijen .wg")) b.onclick = () => { skeds.splice(+b.dataset.i, 1); bewaarSkeds(); };
}
function piep() {
  try {
    const a = new AudioContext(), o = a.createOscillator(), g = a.createGain();
    o.frequency.value = 880; g.gain.value = 0.08; o.connect(g); g.connect(a.destination);
    o.start(); o.stop(a.currentTime + 0.25);
  } catch (e) {}
}
async function controleerSkeds() {
  const nu = Date.now();
  for (const k of skeds) {
    const t = skedTijd(k), id = k.utc + k.call;
    if (t - nu <= 5 * 60000 && t - nu > 0 && !skedGemeld.has(id + "v")) {
      skedGemeld.add(id + "v"); piep();
      toast(`${T("Over")} ${Math.round((t - nu) / 60000)} min: sked ${k.call} · ${k.band}${k.khz ? " · " + k.khz + " kHz" : ""}`, "ok");
    }
    if (t <= nu && nu - t < 10 * 60000 && !skedGemeld.has(id + "n")) {
      skedGemeld.add(id + "n"); piep();
      const khz = parseFloat(String(k.khz || "").replace(",", "."));
      if (k.band) await api("band", { text: k.band });
      if (isFinite(khz) && khz > 1000) {
        await stemAf({ call: k.call, band: k.band, freq: Math.round(khz * 1000), mode: "" });
      }
      $("#chatCall") && ($("#chatCall").value = k.call);
      toast(`Sked ${k.call}: ${T("band staat klaar")}`, "ok");
    }
  }
  toonSkeds();
}
$("#btnSkedOpen").onclick = () => {
  const bands = (cfg && cfg.bands) || [];
  $("#skedBand").innerHTML = bands.map(b => `<option${b.name === S.band ? " selected" : ""}>${esc(b.name)}</option>`).join("");
  const d = new Date(Date.now() + 60 * 60000);
  $("#skedDatum").value = d.toISOString().slice(0, 10);
  $("#skedTijd").value = d.toISOString().slice(11, 13) + ":00";
  toonSkeds();
  $("#skedDlg").classList.remove("hidden");
};
for (const id of ["#skedClose", "#skedKlaar"]) $(id).onclick = () => $("#skedDlg").classList.add("hidden");
$("#skedBewaar").onclick = () => {
  const call = $("#skedCall").value.trim().toUpperCase();
  const dt = $("#skedDatum").value, tm = $("#skedTijd").value;
  if (!call || !dt || !tm) { toast(T("Vul roepnaam, datum en tijd in"), "err"); return; }
  const utc = `${dt}T${tm}:00Z`;
  if (isNaN(new Date(utc).getTime())) { toast(T("Vul roepnaam, datum en tijd in"), "err"); return; }
  skeds.push({ utc, call, band: $("#skedBand").value, khz: $("#skedKHz").value.trim(), notitie: $("#skedNotitie").value.trim() });
  $("#skedCall").value = ""; $("#skedKHz").value = ""; $("#skedNotitie").value = "";
  bewaarSkeds();
  toast(T("Sked bewaard"), "ok");
};
laadSkeds();
setInterval(controleerSkeds, 15000);

// --- Verslag na een verbinding --------------------------------------------
// Tijdens een verbinding verzamelen we per ontvangen blok de rapporten en het
// snelheidsniveau; als de verbinding eindigt, komt er een kort verslag.
let qv = null, qvVorige = "";
function volgVerbinding(s) {
  const verb = s.state === "verbonden" && s.peer;
  if (verb) {
    if (!qv || qv.peer !== s.peer) {
      qv = { peer: s.peer, grid: s.peerGrid || "", start: Date.now(), band: S.band || "", mode: S.mode || "",
        hier: [], daar: [], niveaus: new Set(), ok: 0, fout: 0, blokken: -1 };
    }
    const n = (s.blocksOK || 0) + (s.blocksBad || 0);
    if (n !== qv.blokken) {
      qv.blokken = n;
      if (s.snr != null) qv.hier.push(s.snr);
      if (s.peerSnr != null) qv.daar.push(s.peerSnr);
    }
    if (s.level) qv.niveaus.add(s.level);
    qv.ok = s.blocksOK || 0; qv.fout = s.blocksBad || 0;
    if (s.peerGrid) qv.grid = s.peerGrid;
  } else if (qvVorige === "verbonden" && qv) {
    const duur = (Date.now() - qv.start) / 1000;
    if (duur >= 20) toonVerslag(qv, duur);
    qv = null;
  }
  qvVorige = s.state;
}
function gem(a) { return a.length ? a.reduce((x, y) => x + y, 0) / a.length : null; }
let verslagTekst = "";
function toonVerslag(v, duur) {
  const f = x => x == null ? "—" : (x > 0 ? "+" : "") + x.toFixed(1) + " dB";
  const mm = x => x.length ? `${f(Math.min(...x))} … ${f(Math.max(...x))}` : "—";
  const niv = [...v.niveaus].sort((a, b) => a - b);
  const totaal = v.ok + v.fout;
  const rijen = [
    [T("Station"), `${v.peer}${v.grid ? " (" + v.grid + ")" : ""}`],
    [T("Band en modus"), `${v.band} · ${v.mode}`],
    [T("Duur"), `${Math.floor(duur / 60)} min ${Math.round(duur % 60)} s`],
    [T("Hier ontvangen, gemiddeld"), f(gem(v.hier))],
    [T("Hier ontvangen, laagste … hoogste"), mm(v.hier)],
    [T("Jouw rapport daar, gemiddeld"), f(gem(v.daar))],
    [T("Snelheidsniveaus"), niv.length ? niv.join(", ") : "—"],
    [T("Blokken goed / fout"), `${v.ok} / ${v.fout}`],
    [T("Herhaalde blokken"), totaal ? `${v.fout} (${Math.round(100 * v.fout / totaal)} %)` : "—"],
    [T("Datum en tijd (UTC)"), fmtMs(v.start)],
  ];
  $("#qsoRapKop").textContent = `${T("Verslag van de verbinding met")} ${v.peer}`;
  $("#qsoRapTabel").innerHTML = rijen.map(r => `<tr><td>${esc(r[0])}</td><td>${esc(r[1])}</td></tr>`).join("");
  verslagTekst = `KOGGE Chat ${S.versie || ""} — ${T("Verslag van de verbinding met")} ${v.peer}\n` +
    rijen.map(r => `${r[0]}: ${r[1]}`).join("\n") + `\n${T("Set")}: ${(hdrCfg && hdrCfg.rigModel) || "—"}`;
  $("#qsoRapDlg").classList.remove("hidden");
}
for (const id of ["#qsoRapClose", "#qsoRapSluit"]) $(id).onclick = () => $("#qsoRapDlg").classList.add("hidden");
$("#qsoRapKopie").onclick = () => {
  navigator.clipboard.writeText(verslagTekst).then(() => toast(T("Gekopieerd"), "ok"), () => toast(verslagTekst));
};

// --- nieuws van de website -------------------------------------------------
// Staat er in het versiebestand een bericht dat je nog niet geopend hebt, dan
// kleurt de knop Nieuws oranje. Geen venster, geen geluid: alleen de kleur.
// Een klik opent de pagina in de browser; daarna is de knop weer gewoon.
let nieuwsNu = null;
function toonNieuws(u) {
  const k = document.getElementById("btnNieuws");
  if (!k) return;
  const n = u && u.nieuws;
  if (!n || !n.url) { k.hidden = true; return; }
  nieuwsNu = n;
  k.hidden = false;
  k.href = n.url;
  const kop = (n.kop && (n.kop[TAALNU] || n.kop.en || n.kop.nl)) || "";
  k.title = kop ? kop + " (" + n.datum + ")" : n.datum;
  k.classList.toggle("nieuw", !!n.nieuw);
}
document.getElementById("btnNieuws").addEventListener("click", () => {
  const k = document.getElementById("btnNieuws");
  k.classList.remove("nieuw");
  if (nieuwsNu) nieuwsNu.nieuw = false;
  fetch("/api/cmd", { method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cmd: "nieuwsGezien" }) }).catch(() => {});
});

// --- taalwissel: het scherm opnieuw laden ---------------------------------
// Niet elke tekst op het scherm wordt bij een taalwissel opnieuw opgebouwd;
// sommige worden gemaakt als er iets binnenkomt. Daarom laadt het programma
// na een taalwissel zichzelf opnieuw, zoals F5 (19-12-2026). Met de keuze
// bovenin meteen; binnen Instellingen pas bij het sluiten, zodat andere
// wijzigingen daar niet verloren gaan. Wat er in het invoerveld stond, blijft.
let taalHerladen = false;
function herlaadNaTaal() {
  try {
    const t = document.getElementById("chatText");
    if (t && t.value) sessionStorage.setItem("koggeInvoer", t.value);
  } catch (e) { }
  setTimeout(() => location.reload(), 300); // even tijd om de keuze te bewaren
}
try {
  const v = sessionStorage.getItem("koggeInvoer");
  if (v !== null) {
    sessionStorage.removeItem("koggeInvoer");
    const t = document.getElementById("chatText");
    if (t) t.value = v;
  }
} catch (e) { }

// linkerkolom in- en uitklappen; de stand wordt onthouden
(function () {
  const k = $("#btnLinksKlap");
  if (!k) return;
  const zet = dicht => {
    document.body.classList.toggle("linksdicht", dicht);
    k.textContent = dicht ? "▶" : "◀";
    try { localStorage.setItem("koggeLinksDicht", dicht ? "1" : ""); } catch (e) { }
  };
  let begin = false;
  try { begin = localStorage.getItem("koggeLinksDicht") === "1"; } catch (e) { }
  zet(begin);
  k.onclick = () => zet(!document.body.classList.contains("linksdicht"));
})();

// waterval hoger of lager slepen; de hoogte wordt onthouden
(function () {
  const g = $("#wfGreep"), w = $("#wfWrap");
  if (!g || !w) return;
  const zet = h => {
    if (h) document.documentElement.style.setProperty("--wfh", h + "px");
    else document.documentElement.style.removeProperty("--wfh");
    try { localStorage.setItem("koggeWfHoogte", h ? String(h) : ""); } catch (e) { }
  };
  try { const h = +localStorage.getItem("koggeWfHoogte"); if (h > 0) zet(h); } catch (e) { }
  g.addEventListener("pointerdown", e => {
    e.preventDefault();
    const y0 = e.clientY, h0 = w.getBoundingClientRect().height;
    g.setPointerCapture(e.pointerId);
    const beweeg = ev => {
      const max = Math.round(window.innerHeight * 0.6);
      zet(Math.max(90, Math.min(max, Math.round(h0 + ev.clientY - y0))));
    };
    const los = () => { g.removeEventListener("pointermove", beweeg); g.removeEventListener("pointerup", los); };
    g.addEventListener("pointermove", beweeg);
    g.addEventListener("pointerup", los);
  });
  g.addEventListener("dblclick", () => zet(0));
})();

// lettergrootte van het gesprek (A− / A+); wordt onthouden
(function () {
  let f = 1;
  try { f = +localStorage.getItem("koggeLetter") || 1; } catch (e) { }
  const zet = v => {
    f = Math.max(0.85, Math.min(1.6, Math.round(v * 100) / 100));
    document.documentElement.style.setProperty("--chatschaal", f);
    try { localStorage.setItem("koggeLetter", String(f)); } catch (e) { }
  };
  zet(f);
  $("#btnLetterKlein").onclick = () => zet(f - 0.1);
  $("#btnLetterGroot").onclick = () => zet(f + 0.1);
})();

// Gehoord leegmaken (ook in het programma, anders komt de lijst bij de
// volgende verversing terug); de wimpels in de waterval gaan mee
$("#btnGehoordWis").onclick = () => api("chatGehoordWis").then(() => { renderHeard([]); wisWimpels(); });

// --- bediening op afstand (3.6) -------------------------------------------
// Op het eigen scherm: het tabblad "Op afstand" in Instellingen.
// Op een apparaat op afstand: een oranje balk bovenin, een grote Stop-knop,
// en de knoppen voor dingen die alleen in de shack kunnen, zijn weg.
let OPAFSTAND = false;
fetch("/api/wie").then(r => r.json()).then(w => {
  if (!w || !w.afstand) return;
  OPAFSTAND = true;
  document.body.classList.add("afstand");
  document.documentElement.classList.add("afstand");
  $("#afBalk").classList.remove("hidden");
  $("#afNaam").textContent = w.naam || "";
  // Hartslag: zolang dit apparaat er is, mag het blijven zenden. Valt de
  // verbinding weg (of slaapt de telefoon), dan stopt KOGGE Chat in de shack
  // binnen een kwart minuut met zenden wat dit apparaat heeft gestart.
  const hart = () => fetch("/api/hartslag", { method: "POST" }).catch(() => { });
  hart(); setInterval(hart, 5000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) hart(); });
}).catch(() => {});
// sessie verlopen of afgemeld: terug naar inloggen
const _fetch = window.fetch;
window.fetch = async (...a) => {
  const r = await _fetch(...a);
  if (r.status === 401 && OPAFSTAND) location.href = "/inloggen";
  return r;
};
$("#btnNood").onclick = () => api("halt");

function afTeken(st) {
  if (!st) return;
  $("#afAan").checked = !!st.aan;
  $("#afPoort").value = st.poort || 47450;
  $("#afWw").placeholder = st.wachtwoord ? T("laat leeg om het huidige te houden") : T("minstens 8 tekens");
  let s;
  if (st.fout) s = "⚠ " + st.fout;
  else if (st.draait) s = T("Aan.") + " " + (st.verbonden ? T("Nu verbonden: {0} apparaat(en).").replace("{0}", st.verbonden) : T("Nu geen apparaat verbonden."));
  else s = st.wachtwoord ? T("Uit.") : T("Uit. Kies eerst een wachtwoord.");
  $("#afStatus").textContent = s;
  const lijst = (st.adressen || []).map(a => typeof a === "string" ? { ip: a } : a);
  const url = a => `https://${a.ip}:${st.poort}/`;
  const soortTxt = { thuis: T("thuisnetwerk"), vpn: T("VPN (onderweg)"), virtueel: T("virtueel, werkt meestal niet"), anders: T("ander netwerk") };
  $("#afAdresBlok").classList.toggle("hidden", !st.draait || !lijst.length);
  const eerste = lijst[0], rest = lijst.slice(1);
  let h = "";
  if (eerste) h += `<a href="#" class="afhoofd" data-u="${esc(url(eerste))}">${esc(url(eerste))}</a>
    <div class="muted small">${esc(eerste.naam || "")}${eerste.soort ? " · " + esc(soortTxt[eerste.soort] || "") : ""}${eerste.voorkeur ? " · <b>" + T("waarschijnlijk het goede adres") + "</b>" : ""}</div>`;
  if (rest.length) {
    h += `<p class="small afnogmeer">${T("Lukt het niet met dit adres? Deze pc heeft er meer; probeer dan een van deze (klik erop voor de QR-code):")}</p>`;
    h += rest.map(a => `<a href="#" class="afander" data-u="${esc(url(a))}">${esc(url(a))}</a>
      <span class="muted small">${esc(a.naam || "")}${a.soort ? " · " + esc(soortTxt[a.soort] || "") : ""}</span>`).join("");
  }
  $("#afAdressen").innerHTML = h;
  $$("#afAdressen a").forEach(a => a.onclick = ev => {
    ev.preventDefault(); afQr(a.dataset.u);
    $$("#afAdressen a").forEach(x => x.classList.toggle("gekozen", x === a));
  });
  if (eerste) { afQr(url(eerste)); const a0 = $("#afAdressen a"); if (a0) a0.classList.add("gekozen"); }
  $("#afQrVoor") && ($("#afQrVoor").textContent = "");
  $("#afVinger").textContent = st.vingerafdruk || "—";
  // tweestapsinlog
  $("#afTotpStatus").textContent = st.totp ? T("Aan: bij het inloggen is naast het wachtwoord een code uit de app nodig.")
    : T("Uit. Op het thuisnetwerk mag dat; via internet is tweestapsinlog verplicht.");
  $("#afTotpStart").textContent = st.totp ? T("Opnieuw instellen (nieuwe telefoon)") : T("Tweestapsinlog instellen");
  $("#afTotpUit").classList.toggle("hidden", !st.totp);
  // via internet
  if (document.activeElement !== $("#afDomein")) $("#afDomein").value = st.domein || "";
  $("#afLE").checked = !!st.letsencrypt;
  const thuis = lijst.find(a => a.soort === "thuis") || lijst[0];
  let n = "";
  if (st.domein) {
    n += T("Adres van buiten:") + ` <b>https://${esc(st.domein)}/</b><br>`;
    n += T("Zet in je router poort 443 door naar") + ` <b>${esc(thuis ? thuis.ip : "?")}</b>, ` + T("poort") + ` <b>${st.poort}</b>.<br>`;
    if (st.letsencrypt) {
      if (st.leTot) n += "✓ " + T("Certificaat van Let's Encrypt geldig tot") + " " + esc(st.leTot) + ".";
      else if (st.leFout) n += "⚠ " + T("Certificaat nog niet gelukt:") + " " + esc(st.leFout);
      else n += T("Certificaat wordt aangevraagd…");
    }
  }
  if (st.dicht) n += (n ? "<br>" : "") + "⚠ " + T("Te veel foute pogingen van buitenaf: inloggen van buiten is dicht tot") + " " + esc(st.dicht) + ".";
  $("#afNetStatus").innerHTML = n;
  $("#afNetStatus").classList.toggle("hidden", !n);
  const ap = st.apparaten || [];
  $("#afApparaten").innerHTML = ap.length ? ap.map(a => `<div class="afapp"><b>${esc(a.naam || "?")}</b>
    <span class="muted small">${T("laatst")} ${new Date(a.laatst).toLocaleString()}${a.ip ? " · " + esc(a.ip) : ""}</span><span class="spacer"></span>
    <button class="sbtn" data-id="${esc(a.id)}">${T("Afmelden")}</button></div>`).join("") : T("Nog geen.");
  $$("#afApparaten button").forEach(b => b.onclick = () => afPost({ afmelden: b.dataset.id }));
}
function afQr(u) {
  try {
    const q = qrcode(0, "M"); q.addData(u); q.make();
    $("#afQr").innerHTML = q.createSvgTag({ cellSize: 4, margin: 0 });
  } catch (e) { $("#afQr").textContent = ""; }
}
async function afPost(body) {
  const r = await fetch("/api/afstand", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) })
    .then(r => r.json()).catch(() => null);
  if (!r) return;
  if (!r.ok && r.msg) toast(r.msg, "err");
  afTeken(r.stand || r);
}
function afLaad() { if (!OPAFSTAND) fetch("/api/afstand").then(r => r.json()).then(afTeken).catch(() => {}); }
$$('.stab[data-s="afstand"]').forEach(t => t.addEventListener("click", afLaad));
$("#afBewaar").onclick = async () => {
  const ww = $("#afWw").value;
  await afPost({ aan: $("#afAan").checked, poort: +$("#afPoort").value || 0, wachtwoord: ww });
  $("#afWw").value = "";
};
$("#afAllesUit").onclick = () => afPost({ afmelden: "alle" });
$("#afDubbelWis").onclick = () => afPost({ afmelden: "dubbel" });
$("#afBewaar2").onclick = () => afPost({ domein: $("#afDomein").value.trim(), letsencrypt: $("#afLE").checked });
$("#afTotpStart").onclick = async () => {
  const r = await fetch("/api/afstand", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ totpStart: true }) })
    .then(r => r.json()).catch(() => null);
  if (!r || !r.ok) { if (r && r.msg) toast(r.msg, "err"); return; }
  $("#afTotpBlok").classList.remove("hidden");
  $("#afTotpSleutel").textContent = r.geheim.replace(/(.{4})/g, "$1 ").trim();
  try { const q = qrcode(0, "M"); q.addData(r.uri); q.make(); $("#afTotpQr").innerHTML = q.createSvgTag({ cellSize: 4, margin: 0 }); } catch (e) { }
  $("#afTotpCode").value = ""; $("#afTotpCode").focus();
};
$("#afTotpBevestig").onclick = async () => {
  const r = await fetch("/api/afstand", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ totpBevestig: $("#afTotpCode").value }) })
    .then(r => r.json()).catch(() => null);
  if (!r) return;
  if (!r.ok) { toast(r.msg || "?", "err"); return; }
  $("#afTotpBlok").classList.add("hidden"); $("#afTotpQr").innerHTML = ""; $("#afTotpSleutel").textContent = "";
  toast(T("Tweestapsinlog staat aan."));
  afTeken(r.stand);
};
$("#afTotpUit").onclick = () => afPost({ totpUit: true });
