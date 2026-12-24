// The delivery route: a small illustrated street whose stops line up with the
// six order stages. It shows progress, not GPS; the official H5 page has none.

const LAST_STAGE = 5;
const FAR_AWAY = 3000; // metres at which the scooter starts the final stretch

// journeyStage places the rider on the 0–5 stage axis, with fractions between
// stops. With a distance on the page the scooter closes in on the door.
export function journeyStage(order) {
  if (!order || order.stage < 0) return 0;
  if (order.stage >= LAST_STAGE) return LAST_STAGE;
  if (order.stage === 2) return order.status_key === 'picking_up' ? 2.8 : 2.4;
  if (order.stage === 4) {
    if (!(order.distance_m > 0)) return 4.3;
    return 4 + .55 * (1 - Math.min(order.distance_m, FAR_AWAY) / FAR_AWAY);
  }
  return order.stage;
}

export function skyFor(date = new Date()) {
  const hour = date.getHours();
  if (hour >= 6 && hour < 17) return 'day';
  if (hour >= 17 && hour < 19) return 'dusk';
  return 'night';
}

export const SCOOTER = `
<svg class="scooter" viewBox="0 0 76 60" aria-hidden="true">
  <g class="scooter-puffs"><circle cx="1" cy="47" r="2.6"/><circle cx="1" cy="47" r="2.6"/><circle cx="1" cy="47" r="2.6"/></g>
  <path class="scooter-beam" d="M66 27 L112 18 V54 L66 32z"/>
  <g class="scooter-wheel"><circle cx="18" cy="50" r="8.2" fill="#2f374a"/><circle cx="18" cy="50" r="3.6" fill="#d7dce6"/><path d="M18 43.5v3.4M18 53.1v3.4M11.5 50h3.4M21.1 50h3.4" stroke="#8d97aa" stroke-width="1.5"/></g>
  <g class="scooter-wheel"><circle cx="60" cy="50" r="8.2" fill="#2f374a"/><circle cx="60" cy="50" r="3.6" fill="#d7dce6"/><path d="M60 43.5v3.4M60 53.1v3.4M53.5 50h3.4M63.1 50h3.4" stroke="#8d97aa" stroke-width="1.5"/></g>
  <g class="scooter-body">
    <path d="M59 27 L61.5 47" stroke="#aeb6c5" stroke-width="3.4" stroke-linecap="round"/>
    <path d="M7 46 C7 37.5 12 34.5 20 34.5 H35 C39 34.5 39.5 38 40 42.5 H49.5 L53.5 24.5 C54 22.6 58.4 22.6 58.6 25 L56.4 44 C56.1 47.4 54.6 48.8 51.6 48.8 H28.6 A10.8 10.8 0 0 0 7.4 48.8z" fill="#fff6ed"/>
    <path d="M28.6 48.8 H51.6 C54.6 48.8 56.1 47.4 56.4 44 L56.6 42.6 H40 C39.9 41.6 39.8 40.6 39.6 39.6 H9 C7.7 41.2 7 43.3 7 46 L7.4 48.8 A10.8 10.8 0 0 1 28.6 48.8z" fill="#f6d9c2"/>
    <path d="M52 44 a10.6 10.6 0 0 1 17.6 1.4" fill="none" stroke="#fff6ed" stroke-width="3.6" stroke-linecap="round"/>
    <rect x="15" y="30.8" width="22" height="5" rx="2.5" fill="#2f374a"/>
    <path d="M31 31.5 L43 33 L43.6 43" fill="none" stroke="#5b6680" stroke-width="5.6" stroke-linecap="round" stroke-linejoin="round"/>
    <path d="M42.6 43.6 h5" stroke="#2f374a" stroke-width="3.6" stroke-linecap="round"/>
    <path d="M30 29 L35.5 18.5" stroke="#ff7a2f" stroke-width="10.5" stroke-linecap="round"/>
    <path d="M36 19 L44 26.4 L53 22.6" fill="none" stroke="#e85a12" stroke-width="4.4" stroke-linecap="round" stroke-linejoin="round"/>
    <path d="M51 20.6 l6.4 1.6" stroke="#2f374a" stroke-width="3" stroke-linecap="round"/>
    <circle cx="39.4" cy="9.6" r="5.4" fill="#f9cfae"/>
    <path d="M31.8 10.2 a7.6 7.6 0 0 1 15 -1.8 l-6 .6 -2.4 4.4 h-5.6 a6 6 0 0 1 -1 -3.2z" fill="#ffc13b"/>
    <path d="M41.4 8.8 l6.6 -.7" stroke="#2f374a" stroke-width="1.9" stroke-linecap="round"/>
    <rect x="3" y="11.5" width="21.5" height="19.5" rx="3.8" fill="#f2560f"/>
    <path d="M3 17.4 h21.5" stroke="#c9430a" stroke-width="1.5"/>
    <path d="M8.4 21.8 h10.8 a5.4 5.4 0 0 1 -10.8 0z" fill="#fff"/>
    <circle cx="60" cy="28.6" r="2.7" fill="#ffd978"/>
  </g>
</svg>`;

const SHOP = `
<svg class="scene-shop" viewBox="0 0 104 92" aria-hidden="true">
  <g class="scene-steam"><path d="M80 24c-4-5 4-7 0-12"/><path d="M87 24c-4-5 4-7 0-12"/><path d="M94 24c-4-5 4-7 0-12"/></g>
  <path d="M77 26 h20 v14 h-20z" class="b-shade"/>
  <rect x="8" y="36" width="88" height="56" rx="3" class="b-wall"/>
  <rect x="24" y="19" width="42" height="17" rx="4" fill="#f2560f"/>
  <path d="M36 25.6 h18 a9 9 0 0 1 -18 0z" fill="#fff" transform="translate(0 -1)"/>
  <rect x="16" y="56" width="40" height="22" rx="2.5" class="b-window"/>
  <path d="M36 56 v22" class="b-frame"/>
  <rect x="64" y="56" width="23" height="36" rx="2.5" class="b-door"/>
  <circle cx="82.5" cy="75" r="1.5" fill="#ffc13b"/>
  <path d="M5 36 h94 l3 9 h-100z" fill="#ff7a2f"/>
  <path d="M17 36 h12 l-1.5 9 h-13z M41 36 h12 v9 h-12.6z M65 36 h12 l2 9 h-13z M89 36 h10 l3 9 h-10.6z" fill="#fff3e8"/>
  <path d="M2 45 h12.6 a6.3 6.3 0 0 1 -12.6 0z M27.6 45 h12.8 a6.4 6.4 0 0 1 -12.8 0z M53 45 h13 a6.5 6.5 0 0 1 -13 0z M79 45 h12.4 a6.2 6.2 0 0 1 -12.4 0z" fill="#ff7a2f"/>
  <path d="M14.6 45 h13 a6.5 6.5 0 0 1 -13 0z M40.4 45 h12.6 a6.3 6.3 0 0 1 -12.6 0z M66 45 h13 a6.5 6.5 0 0 1 -13 0z M91.4 45 h10.6 a5.3 5.3 0 0 1 -10.6 0z" fill="#fff3e8"/>
</svg>`;

const HOME = `
<svg class="scene-home" viewBox="0 0 104 96" aria-hidden="true">
  <rect x="74" y="14" width="11" height="24" rx="1.5" class="b-shade"/>
  <rect x="15" y="44" width="74" height="52" class="b-wall"/>
  <path d="M52 9 L100 46.5 a2 2 0 0 1 -1.2 3.5 H5.2 a2 2 0 0 1 -1.2 -3.5z" class="b-roof"/>
  <circle cx="52" cy="34" r="6" class="b-window"/>
  <rect x="22" y="59" width="17" height="17" rx="2" class="b-window"/>
  <path d="M30.5 59 v17 M22 67.5 h17" class="b-frame"/>
  <rect x="65" y="59" width="17" height="17" rx="2" class="b-window"/>
  <path d="M73.5 59 v17 M65 67.5 h17" class="b-frame"/>
  <rect x="44" y="63" width="16" height="33" rx="2" class="b-door"/>
  <circle cx="56.5" cy="80" r="1.4" fill="#ffc13b"/>
</svg>`;

// [x, width, height] of each block, measured from the ground.
const FAR = [[0, 44, 46], [40, 30, 62], [66, 48, 40], [118, 34, 70], [148, 40, 52], [196, 30, 38], [222, 44, 60], [270, 34, 78], [300, 46, 48], [352, 32, 64], [380, 50, 42], [436, 36, 72], [468, 40, 54], [514, 32, 40], [542, 46, 66], [592, 34, 50], [622, 42, 74], [668, 40, 44], [704, 34, 60], [734, 48, 46], [776, 28, 68]];
const NEAR = [[14, 40, 32], [52, 26, 44], [160, 44, 30], [204, 28, 46], [330, 36, 34], [566, 38, 36], [602, 26, 46]];

function blocks(list, seed) {
  const walls = list.map(([x, width, height]) => `<rect x="${x}" y="${90 - height}" width="${width}" height="${height}" rx="1.5"/>`).join('');
  const lights = [];
  list.forEach(([x, width, height], block) => {
    for (let row = 0; row * 10 + 14 < height; row += 1) {
      for (let col = 0; col * 9 + 12 < width; col += 1) {
        if ((block * 7 + row * 5 + col * 3 + seed) % 4 !== 0) continue;
        lights.push(`<rect x="${x + 6 + col * 9}" y="${90 - height + 7 + row * 10}" width="3.4" height="4.4" rx=".6"/>`);
      }
    }
  });
  return `<g>${walls}</g><g class="scene-lights">${lights.join('')}</g>`;
}

const tree = (x, scale) => `<g transform="translate(${x} 90) scale(${scale})"><path d="M0 0v-12" stroke="var(--trunk)" stroke-width="2.4" stroke-linecap="round"/><ellipse cx="0" cy="-19" rx="8.5" ry="10.5"/></g>`;

export const SCENE = `
<div class="scene" id="scene" aria-hidden="true">
  <div class="scene-orb"></div>
  <div class="scene-stars"><i></i><i></i><i></i><i></i><i></i><i></i></div>
  <svg class="scene-cloud cloud-a" viewBox="0 0 80 26"><path d="M14 25a9 9 0 0 1 1-18 14 14 0 0 1 26-3 11 11 0 0 1 17 6 8 8 0 0 1 6 15z"/></svg>
  <svg class="scene-cloud cloud-b" viewBox="0 0 80 26"><path d="M14 25a9 9 0 0 1 1-18 14 14 0 0 1 26-3 11 11 0 0 1 17 6 8 8 0 0 1 6 15z"/></svg>
  <svg class="scene-city" viewBox="0 0 800 90" preserveAspectRatio="xMidYMax slice">
    <g class="city-far">${blocks(FAR, 1)}</g>
    <g class="city-near">${blocks(NEAR, 2)}</g>
    <g class="city-trees">${tree(100, 1)}${tree(132, .78)}${tree(290, .9)}${tree(396, 1.05)}${tree(560, .86)}${tree(652, 1)}</g>
  </svg>
  ${SHOP}
  ${HOME}
  <div class="scene-road"></div>
  <div class="scene-rider" id="sceneRider">${SCOOTER}</div>
  <div class="scene-party" id="sceneParty"></div>
</div>`;
