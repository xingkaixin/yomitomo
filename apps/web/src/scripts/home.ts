import { playLandingSound } from './landing-sound';

const get = (selector: string) => document.querySelector<HTMLElement>(selector)!;
const all = (selector: string) => document.querySelectorAll<HTMLElement>(selector);
const reduce = matchMedia('(prefers-reduced-motion: reduce)');
if (document.documentElement.dataset.os === 'win') {
  const heroMac = document.querySelector<HTMLElement>('.intro .cta.mac');
  const heroWin = document.querySelector<HTMLElement>('.intro .cta.win');
  if (heroMac) heroMac.dataset.umamiEventPlacement = 'hero-alternative';
  if (heroWin) heroWin.dataset.umamiEventPlacement = 'hero';
}
const copyLink = get('#copyLink');
copyLink.addEventListener('click', async () => {
  const url = copyLink.dataset.url!;
  if (typeof navigator.share === 'function') {
    try {
      await navigator.share({
        title: copyLink.dataset.shareTitle,
        text: copyLink.dataset.shareText,
        url,
      });
      return;
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return;
    }
  }
  try {
    await navigator.clipboard.writeText(url);
    playLandingSound('action.copy_success');
    copyLink.textContent = copyLink.dataset.copied!;
  } catch {
    const link = document.createElement('a');
    link.className = 'phone cta';
    link.href = url;
    link.textContent = url.replace('https://', '');
    copyLink.replaceWith(link);
  }
});
const bunny = get('#bunny');
const greetings = JSON.parse(bunny.dataset.greetings!) as string[];
let hello = 0;
let timer: number;
bunny.addEventListener('click', () => {
  const step = hello++ % greetings.length;
  get('#bunny span').textContent = greetings[step];
  bunny.classList.add('talk');
  playLandingSound('web.bunny_hello', { step });
  clearTimeout(timer);
  timer = window.setTimeout(() => bunny.classList.remove('talk'), 2600);
});
const players = all('.people button');
const answer = get('#answer');
players.forEach((player, i) =>
  player.addEventListener('click', () => {
    answer.style.setProperty('--point', 12 + 15.2 * i + '%');
    players.forEach((button) => button.setAttribute('aria-pressed', String(button === player)));
    const quote = document.createElement('q');
    quote.textContent = player.dataset.answer!;
    answer.replaceChildren(quote);
    playLandingSound('web.companion_pick', { index: i });
  }),
);

const story = get('.story'),
  demo = get('.demo'),
  scene = get('.scene');
// Fractions of the sticky scroll distance where each page has settled.
const stops = [0.285, 0.49, 0.705, 0.95];
const blocks = all('#chapters button');
function goStep(i: number) {
  if (reduce.matches) {
    selectStep(i);
    window.scrollTo({
      top: story.offsetTop + (story.offsetHeight - innerHeight) / 2,
      behavior: 'instant',
    });
    return;
  }
  window.scrollTo({
    top: story.offsetTop + (story.offsetHeight - scene.offsetHeight) * stops[i],
    behavior: 'smooth',
  });
}
const chapterStepSounds = [
  'ui.segment_switch',
  'action.send_message',
  'action.send_message',
  'web.seal_stamp',
] as const;

blocks.forEach((b, i) =>
  b.addEventListener('click', () => {
    playLandingSound(chapterStepSounds[i] ?? 'ui.segment_switch');
    goStep(i);
  }),
);
get('.down').addEventListener('click', (e) => {
  e.preventDefault();
  playLandingSound('web.book_open');
  goStep(0);
});
get('.binding').addEventListener('click', () => {
  playLandingSound('web.book_open');
  goStep(0);
});
get('#takeNote').addEventListener('click', () => {
  playLandingSound('action.send_message');
  goStep(1);
});
get('#ask').addEventListener('click', () => {
  playLandingSound('action.send_message');
  goStep(2);
});
get('#invite').addEventListener('click', () => {
  playLandingSound('action.send_message');
  goStep(2);
});
get('#backline').addEventListener('click', () => {
  playLandingSound('ui.segment_switch');
  goStep(0);
});
all('a.cta, .navdl').forEach((link) =>
  link.addEventListener('click', () => {
    playLandingSound('web.download_click');
  }),
);
all('#faq details summary').forEach((summary) =>
  summary.addEventListener('click', () => {
    const details = summary.parentElement as HTMLDetailsElement | null;
    if (!details) return;
    playLandingSound(details.open ? 'ui.panel_close' : 'ui.panel_open');
  }),
);

const clip = (x: number) => Math.min(1, Math.max(0, x));
let last = -1,
  requested = false;
function selectStep(n: number) {
  if (last === n) return;
  last = n;
  blocks.forEach((b, i) => b.setAttribute('aria-pressed', String(n === i)));
  demo.dataset.step = String(n);
}
function frame() {
  requested = false;
  const motion = !reduce.matches;
  const y = scrollY,
    h = innerHeight;
  const t = clip(y / story.offsetTop);
  get('.panorama').style.transform = motion
    ? `translateY(${t * 19}%) scale(${1 + t * 0.065})`
    : 'none';
  get('#bunny').style.transform = motion ? `translateY(${t * 42}%)` : 'none';
  get('.intro').style.transform = motion ? `translateY(${t * -55}px)` : 'none';
  get('.intro').style.opacity = String(motion ? clip(1 - t * 2.1) : 1);
  const distance = story.offsetHeight - scene.offsetHeight;
  const p = clip((y - story.offsetTop) / Math.max(1, distance));
  const entry = (h - story.getBoundingClientRect().top) / h;
  const mobile = get('.compactQuote').offsetWidth > 0;
  const opened = motion ? clip((entry - 0.97) / 0.46) : 1;
  const angle = opened * opened * (3 - 2 * opened);
  get('.turn').style.transform = `rotateY(${-180 * angle}deg)`;
  demo.style.transform = motion
    ? `translateX(${mobile ? 0 : -25 * (1 - angle)}%) rotate(${-7 * (1 - angle)}deg)`
    : 'none';
  get('#chapters').style.opacity = String(clip((opened - 0.75) * 4));
  get('#chapters').inert = opened < 0.75;
  get('.rightPage').inert = opened < 0.6;
  get('.binding').inert = opened > 0.5;
  if (motion || last < 0) selectStep(p < 0.39 ? 0 : p < 0.59 ? 1 : p < 0.82 ? 2 : 3);
  const line = motion ? clip((entry - 1.43) / 0.235) : 1;
  const marks = mobile ? all('.compactQuote mark') : all('.passage span');
  marks.forEach((s, i) =>
    s.style.setProperty('--linecut', 100 * clip(marks.length * line - i) + '%'),
  );
  const current = marks[line < 0.5 ? 0 : 1];
  const pencil = mobile ? get('.miniPencil') : get('.leftPage .pencil');
  const x =
    current.offsetLeft + current.offsetWidth * clip(line * marks.length - (line < 0.5 ? 0 : 1));
  const top = current.offsetTop + current.offsetHeight;
  pencil.style.transform = `translate3d(${x}px,${top}px,0) rotate(${-39 + Math.sin(line * 21) * 2}deg)`;
  pencil.style.opacity = String(motion ? clip((entry - 1.41) * 40) * clip((1.78 - entry) * 13) : 0);
  const spread = motion ? clip((h - get('.people').getBoundingClientRect().top) / (0.46 * h)) : 1;
  players.forEach((el, i) => {
    const d = mobile ? (i % 3) - 1 : i - 2.5;
    const k = clip(spread * 1.28 - 0.05 * i);
    el.style.transform = `translate(${-d * (1 - k) * 88}%,${d * d * k * 1.85 + (1 - k) * 18}%) rotate(${d * (mobile ? 5 : 4) * k}deg)`;
  });
  const lift = motion ? clip((y + h - get('.case').offsetTop) / (0.48 * h)) : 1;
  get('.case').style.transform =
    `perspective(1100px) rotateY(${(1 - lift) * -25}deg) rotateX(${(1 - lift) * 12}deg) translateY(${(1 - lift) * 32}px)`;
  all('.catalog button').forEach((item) => {
    const i = Number(item.style.getPropertyValue('--n'));

    const k = motion ? clip(lift * 1.45 - i * 0.12) : 1;
    item.style.transform = `translate(${(1 - k) * (1.5 - i) * 65}%,${(1 - k) * 60}%) rotate(${(i - 2) * (1 - k) * 10}deg)`;
  });
  const guideEntry = h - get('#reading').getBoundingClientRect().top;
  all('.feature').forEach((card, i) => {
    const delay = mobile ? card.offsetTop : i * 38;
    const k = motion ? clip((guideEntry - delay) / (h * 0.5)) : 1;
    card.style.transform = `translate(${mobile ? 0 : (1 - i) * (1 - k) * 84}%,${(1 - k) * 45}%) rotate(${[-4, 2.5, -3][i] * k}deg)`;
  });
  const end = clip((h - get('#download').getBoundingClientRect().top) / h);
  get('.evening').style.transform = motion ? `translateY(${(end - 1) * 14}%)` : 'none';
}
function queue() {
  if (!requested) {
    requested = true;
    requestAnimationFrame(frame);
  }
}
addEventListener('scroll', queue, { passive: true });
addEventListener('resize', queue);
reduce.addEventListener('change', queue);
const observer = new IntersectionObserver(
  (entries) =>
    entries.forEach((e) => {
      if (e.isIntersecting) {
        e.target.classList.add('show');
        observer.unobserve(e.target);
      }
    }),
  { threshold: 0.12 },
);
all('.final').forEach((el) => observer.observe(el));
frame();
