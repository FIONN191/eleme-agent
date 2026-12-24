// Small helpers that let the page move only when something really changed. The
// tracker is read every few seconds, so rendering must not touch unchanged nodes.

const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
const EASE_OUT = 'cubic-bezier(.16, 1, .3, 1)';

export const wait = (ms) => new Promise((resolve) => { setTimeout(resolve, calm.matches ? 0 : ms); });

export function animate(el, frames, options) {
  if (!el || calm.matches || typeof el.animate !== 'function') return null;
  return el.animate(frames, {easing: EASE_OUT, ...options});
}

// setHTML skips the write when the markup is the same, so running animations
// are not restarted. It reports whether the content changed.
export function setHTML(el, html) {
  if (el.renderedHTML === html) return false;
  el.innerHTML = html;
  el.renderedHTML = html;
  return true;
}

// setText lets new text slide in. The new value is in the DOM at once.
export function setText(el, value) {
  const next = String(value ?? '');
  if (el.renderedText === next) return false;
  const first = el.renderedText === undefined;
  el.renderedText = next;
  el.textContent = next;
  if (!first) {
    animate(el, [
      {opacity: 0, transform: 'translateY(9px)', filter: 'blur(3px)'},
      {opacity: 1, transform: 'none', filter: 'blur(0)'},
    ], {duration: 420});
  }
  return true;
}

// rollText moves only the characters that differ, like a departure board:
// 1.2km to 1.1km turns a single digit.
export function rollText(el, value) {
  const next = String(value ?? '');
  const previous = el.renderedText;
  if (previous === next) return false;
  el.renderedText = next;
  if (previous === undefined || calm.matches || next.length > 12) {
    el.textContent = next;
    return true;
  }
  const before = Array.from(previous);
  const after = Array.from(next);
  // Align from the right when lengths differ, so units stay where they are.
  const shift = before.length - after.length;
  el.textContent = '';
  let last = null;
  let order = 0;
  after.forEach((char, index) => {
    if (char === before[index + shift] || char === ' ') {
      el.append(char);
      return;
    }
    const cell = document.createElement('span');
    cell.className = 'roll-char';
    cell.textContent = char;
    el.append(cell);
    last = animate(cell, [
      {opacity: 0, transform: 'translateY(70%)'},
      {opacity: 1, transform: 'none'},
    ], {duration: 460, delay: order * 38, fill: 'backwards'});
    order += 1;
  });
  if (last) last.onfinish = () => { if (el.renderedText === next) el.textContent = next; };
  return true;
}

// ping sends one ripple out of an element. Each ripple is one reading of the
// official page, so the movement tells the user the data is alive.
export function ping(el) {
  const ring = document.createElement('i');
  ring.className = 'ping-ring';
  const motion = animate(ring, [
    {opacity: .65, transform: 'scale(1)'},
    {opacity: 0, transform: 'scale(2.6)'},
  ], {duration: 1100});
  if (!motion) return;
  el.append(ring);
  motion.onfinish = () => ring.remove();
}

const CONFETTI = ['#ff6a26', '#ffc24a', '#2fc798', '#4b9bff', '#ff9d6b'];

export function celebrate(host, count = 22) {
  if (!host || calm.matches) return;
  for (let index = 0; index < count; index += 1) {
    const bit = document.createElement('i');
    bit.className = 'confetti';
    bit.style.background = CONFETTI[index % CONFETTI.length];
    if (index % 3 === 0) bit.style.borderRadius = '50%';
    host.append(bit);
    const angle = (-160 + (140 * index) / (count - 1)) * (Math.PI / 180);
    const reach = 46 + (index * 29) % 54;
    const x = Math.cos(angle) * reach;
    const y = Math.sin(angle) * reach;
    const motion = animate(bit, [
      {opacity: 1, transform: 'translate(0, 0) scale(.4)', easing: 'cubic-bezier(.15, .8, .4, 1)'},
      {opacity: 1, transform: `translate(${x}px, ${y}px) rotate(${index * 47}deg) scale(1)`, offset: .38, easing: 'cubic-bezier(.5, 0, .9, .6)'},
      {opacity: 0, transform: `translate(${x * 1.25}px, ${y + 92}px) rotate(${index * 110}deg) scale(.8)`},
    ], {duration: 1500 + (index % 5) * 130});
    if (motion) motion.onfinish = () => bit.remove();
    else bit.remove();
  }
}
