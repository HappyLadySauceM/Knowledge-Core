import sharp from "sharp";
const palettes = [
  ["#3867cd", "#b8e4fa", "#ffe3b5", "#689bec", "#2766ab", "#123563", "#081d38"],
  ["#ff7b53", "#ffc183", "#fff1c7", "#f48863", "#cb4853", "#732b50", "#301d3a"],
  ["#177974", "#88d2b8", "#fff1c7", "#52b9a7", "#147880", "#12475a", "#071e32"],
  ["#312850", "#8d71c7", "#f5bdbe", "#9e83c5", "#6354a4", "#393267", "#191a3f"],
];
const range = (n, fn) => Array.from({ length: n }, (_, i) => fn(i)).join("");
const gradient = (id, a, b, rotation = 0) =>
  `<linearGradient id="${id}" x2="${rotation}" y2="1"><stop stop-color="${a}"/><stop offset="1" stop-color="${b}"/></linearGradient>`;
const star = (x, y, r, c = "white") =>
  `<path transform="translate(${x} ${y})scale(${r})" fill="${c}" d="M0 -1 Q.1 -.08 1 0 Q.1 .08 0 1 Q-.1 .1 -1 0 Q-.1 -.1 0 -1"/>`;
function peaks(seed) {
  const [a, b, c, d, e, f, g] = palettes[seed % 4];
  let t = seed + 103;
  const rnd = () => {
    t = (1664525 * t + 1013904223) >>> 0;
    return t / 4294967296;
  };
  const tree = (x, y, h, color) =>
    `<g fill="${color}" transform="translate(${x} ${y}) scale(${h / 100})"><path d="M-1 0V-70H1V0Z M0-100L-9-72L-5-74L-15-54L-10-56L-19-34L-13-36L-24-12L0-16L24-12L13-36L19-34L10-56L15-54L5-74L9-72Z"/></g>`;
  const sun = seed % 2 ? 795 : 420;
  return `${gradient("sky", a, c)}${gradient("water", b, e)}<rect width="1200" height="720" fill="url(#sky)"/>
 ${range(4, (i) => `<circle cx="${sun}" cy="274" r="${201 - i * 43}" fill="${c}" opacity="${i === 3 ? 1 : 0.14}"/>`)}
 ${range(32, () => star(1200 * rnd(), 210 * rnd(), rnd() * 4))}
 ${range(8, () => `<path fill="white" opacity=".55" transform="translate(${rnd() * 1280 - 120} ${rnd() * 205 + 63}) scale(${0.5 + rnd()})" d="M0 0Q22-8 42-6 Q55-30 65-23 Q83-68 118-22 Q136-29 142-12 L220 0Z"/>`)}
 <path fill="${d}" d="M0 358L134 250L233 320L320 230L445 378L684 122L730 173L842 316L953 249L1200 361V490H0Z"/>
 <path fill="${e}" d="M684 122L716 310L828 403L970 409L799 260Z"/>
 <path fill="#f9fcfc" d="M492 328L684 122L730 173L796 257L721 202L743 256L680 179L646 257L637 233L554 310L588 248Z"/>
 <path fill="${c}" d="M320 230L372 292L322 255L287 276Z"/>
 <path fill="${e}" d="M0 289L285 375L369 360L553 415L841 363L988 296L1200 258V483H0Z"/>
 <path fill="${f}" d="M0 320L330 407L518 466H0M1200 289L877 404L734 464H1200Z"/>
 <rect y="458" width="1200" height="262" fill="url(#water)"/>
 ${range(130, () => `<rect x="${rnd() * 1200}" y="${460 + rnd() * 260}" width="${12 + rnd() * 126}" height="${1 + rnd() * 3}" fill="white" opacity=".29"/>`)}
 ${range(32, (i) => `<rect x="${sun - 55 + rnd() * 90}" y="${464 + i * 4}" width="${rnd() * 76}" height="2" fill="${c}"/>`)}
 <g transform="translate(${seed % 2 ? 450 : 720} 490)"><path fill="${g}" d="M-25 0H30L16 10H-16Z"/><path fill="#fff7da" d="M-2-66V-4H-34ZM2-58V-4H22Z"/></g>
 <path fill="${f}" d="M0 440L423 560L0 590Z M1200 450L670 620L1200 690Z"/>
 ${range(92, () => {
   const x = rnd() * 372;
   return (
     tree(x, 458 + x * 0.27, 24 + rnd() * 112, f) +
     tree(1200 - x, 473 + x * 0.3, 24 + rnd() * 92, f)
   );
 })}
 <path fill="${g}" d="M0 480L663 720H0M1200 510L429 720H1200Z"/>
 ${range(62, () => {
   const x = rnd() * 430;
   return (
     tree(x, 548 + x * 0.34, 50 + rnd() * (400 - x * 0.75), g) +
     tree(1200 - x, 552 + x * 0.32, 50 + rnd() * (390 - x * 0.7), g)
   );
 })}
 ${range(6, (i) => `<path d="M0 0Q10 -1 16 8 Q21 -5 34 -8" transform="translate(${765 + 30 * i} ${120 + 30 * Math.sin(i)})scale(${0.35 + rnd() * 0.6})" stroke="${g}" stroke-width="3" fill="none"/>`)}`;
}
function graphic(i) {
  const [a, b, c, d, e, f] = palettes[i % 4];
  const mark = [
    "{ }",
    "git",
    "&lt;/&gt;",
    "Aa",
    "⌘",
    "SQL",
    "CSS",
    "Go",
    "→_",
    "JS",
    "UI",
    "01",
  ][i];
  return `${gradient("paint", a, d, 1)}${gradient("face", "#fff", "#e0efff", 1)}
 <rect width="1200" height="720" fill="url(#paint)"/>
 <g transform="translate(600 360) rotate(-22)" opacity=".28">${range(36, (n) => `<path stroke="#fff" fill="none" d="M-850 ${n * 50 - 850}h1700M${n * 50 - 850} -850v1700"/>`)}</g>
 <circle cx="100" cy="-110" r="380" fill="${b}" opacity=".26"/><circle cx="1180" cy="740" r="280" fill="${e}" opacity=".5"/>
 <g transform="translate(600 342) rotate(-13)"><ellipse rx="492" ry="134" fill="none" stroke="white" stroke-width="3" opacity=".6"/>
 ${range(3, (n) => `<rect x="${-187 + n * 22}" y="${-214 + n * 18}" rx="82" width="390" height="390" fill="${[f, c, "url(#face)"][n]}"/>`)}
 <text x="51" y="77" text-anchor="middle" font-family="DejaVu Sans" font-size="147" font-weight="bold" fill="${a}">${mark}</text></g>
 ${star(969, 164, 60, c)}${star(246, 245, 36)}${star(860, 568, 21)}<circle cx="163" cy="480" r="35" fill="${c}"/><circle cx="1008" cy="346" r="21" fill="white"/>`;
}
const cat = `<rect width="720" height="720" fill="#ffcb62"/><circle cx="360" cy="730" r="260" fill="#2555cf"/><g stroke="#202846" stroke-width="16" stroke-linejoin="round"><path fill="#fff6df" d="M122 403L152 112L292 214Q352 192 422 214L568 104L596 397C653 677 62 644 122 403Z"/><path fill="#ff996f" d="M173 225L180 171L237 226M488 219L539 164L548 221"/><path d="M297 444Q335 506 358 442Q388 508 424 445M337 416L360 440L381 416Z" fill="#fff"/><path d="M92 360C67 5 647 0 623 360" stroke-width="33" fill="none"/><rect x="53" y="323" width="92" height="154" rx="40" fill="#527fff"/><rect x="573" y="323" width="92" height="154" rx="40" fill="#527fff"/></g><g fill="#212944"><ellipse cx="253" cy="365" rx="24" ry="35"/><ellipse cx="463" cy="365" rx="24" ry="35"/></g><g fill="#ffaf94"><ellipse cx="217" cy="428" rx="38" ry="17"/><ellipse cx="499" cy="428" rx="38" ry="17"/></g>`;
export function artwork(i) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${i < 0 ? 720 : 1200}" height="720">${i < 0 ? cat : [0, 3, 5, 8].includes(i) ? peaks(i) : graphic(i)}</svg>`;
  return sharp(Buffer.from(svg)).webp({ quality: 92 }).toBuffer();
}
