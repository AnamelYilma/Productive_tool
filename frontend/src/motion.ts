// A render adds, moves and removes elements, which CSS alone cannot animate. This compares the screen before
// and after a render: moved items slide, new items fade in, unchanged items stay still.
// Only transform and opacity are animated, which keeps the work off the layout engine.

const EASE = 'cubic-bezier(0.2, 0, 0, 1)';
const MAX_NEW_ITEMS = 30;
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

const FADE: Keyframe[] = [{ opacity: 0 }, { opacity: 1 }];
const RISE: Keyframe[] = [{ opacity: 0, transform: 'translateY(6px)' }, { opacity: 1, transform: 'none' }];
const FROM_RIGHT: Keyframe[] = [{ opacity: 0, transform: 'translateX(24px)' }, { opacity: 1, transform: 'none' }];
const FROM_LEFT: Keyframe[] = [{ opacity: 0, transform: 'translateX(-16px)' }, { opacity: 1, transform: 'none' }];
const POP: Keyframe[] = [{ transform: 'scale(0.7)' }, { transform: 'scale(1.12)', offset: 0.6 }, { transform: 'none' }];

export interface MotionKeys {
  view: string;
  month: string;
  panel: string;
}

interface Item {
  el: HTMLElement;
  x: number;
  y: number;
  onScreen: boolean;
}

export interface Snapshot {
  layout: string;
  blocks: Set<string>;
  items: Map<string, Item>;
  checks: Map<string, boolean>;
  mainLeft: number | null;
  drawer: HTMLElement | null;
}

interface Running {
  start: number;
  duration: number;
  frames: Keyframe[];
}

// Animations still in progress, so a second render right after the first continues them.
const running = new Map<string, Running>();

function play(key: string, el: HTMLElement, frames: Keyframe[], duration: number): void {
  running.set(key, { start: performance.now(), duration, frames });
  el.animate(frames, { duration, easing: EASE });
}

function resume(key: string, el: HTMLElement): void {
  const run = running.get(key);
  // An element that stayed on the page is still playing its own animation
  if (!run || el.getAnimations().length > 0) return;
  const elapsed = performance.now() - run.start;
  if (elapsed >= run.duration) {
    running.delete(key);
    return;
  }
  el.animate(run.frames, { duration: run.duration, easing: EASE }).currentTime = elapsed;
}

/** Large areas of the page, each with the effect used when it first appears. */
function findBlocks(root: HTMLElement, keys: MotionKeys): Map<string, { el: HTMLElement; frames: Keyframe[] }> {
  const blocks = new Map<string, { el: HTMLElement; frames: Keyframe[] }>();
  const add = (key: string, selector: string, frames: Keyframe[]) => {
    const el = root.querySelector<HTMLElement>(selector);
    if (el) blocks.set(key, { el, frames });
  };
  add(`view:${keys.view}`, '.main-pane > *', RISE);
  add(`month:${keys.month}`, '.cal-body', FADE);
  add('panel', '.cal-side-panel', FROM_RIGHT);
  add(`panel:${keys.panel}`, '.cal-side-body', FADE);
  add('sidebar', '.sidebar', FROM_LEFT);
  add('backdrop', '.drawer-backdrop', FADE);
  add('drawer', '.task-drawer', FROM_RIGHT);
  root.querySelectorAll<HTMLElement>('.toast[data-toast-id]').forEach((el) => {
    blocks.set(`toast:${el.dataset.toastId}`, { el, frames: RISE });
  });
  root.querySelectorAll<HTMLElement>('.subtask-panel').forEach((el) => {
    blocks.set(`subtasks:${el.dataset.taskId}`, { el, frames: FADE });
  });
  return blocks;
}

function findItems(root: HTMLElement): Map<string, Item> {
  const items = new Map<string, Item>();
  root.querySelectorAll<HTMLElement>('.task-row, .cal-pill, .cal-range-bar, .subtask-row').forEach((el) => {
    const rect = el.getBoundingClientRect();
    // Subtasks are measured inside their parent, which may be moving itself. Calendar tasks are measured
    // inside their week: when a week moves, its tasks move with it instead of sliding after it.
    const parent = el.closest(el.dataset.subtaskId ? '.task-row, .task-drawer' : '.cal-week');
    const origin = parent?.getBoundingClientRect();
    const day = el.closest<HTMLElement>('[data-cal-date]')?.dataset.calDate ?? '';
    const place = parent?.classList.contains('task-drawer') ? 'drawer' : day;
    const key = `${el.classList[0]}:${el.dataset.subtaskId ?? el.dataset.taskId}:${place}`;
    items.set(key, { el, x: rect.left - (origin?.left ?? 0), y: rect.top - (origin?.top ?? 0), onScreen: rect.bottom > 0 && rect.top < window.innerHeight });
  });
  return items;
}

function findChecks(root: HTMLElement): Map<string, HTMLElement> {
  const checks = new Map<string, HTMLElement>();
  root.querySelectorAll<HTMLElement>('.task-check, .pill-check, .subtask-check').forEach((el) => {
    checks.set(`${el.classList[0]}:${el.dataset.subtaskId ?? el.dataset.taskId}`, el);
  });
  return checks;
}

function layoutKey(root: HTMLElement, keys: MotionKeys): string {
  const zoom = root.querySelector<HTMLElement>('.cal-body')?.style.getPropertyValue('--cal-zoom');
  return [keys.view, keys.month, keys.panel, zoom, Boolean(root.querySelector('.sidebar'))].join('|');
}

/** Call right before replacing the DOM, with the keys used by the previous render. */
export function capture(root: HTMLElement, keys: MotionKeys): Snapshot | null {
  if (reducedMotion.matches) return null;
  return {
    layout: layoutKey(root, keys),
    blocks: new Set(findBlocks(root, keys).keys()),
    items: findItems(root),
    checks: new Map(Array.from(findChecks(root), ([key, el]) => [key, el.classList.contains('is-checked')])),
    mainLeft: root.querySelector('.main-pane')?.getBoundingClientRect().left ?? null,
    drawer: root.querySelector<HTMLElement>('.drawer-backdrop'),
  };
}

/** Call right after replacing the DOM and restoring scroll positions. */
export function animateChanges(root: HTMLElement, keys: MotionKeys, before: Snapshot | null): void {
  if (!before) return;

  const main = root.querySelector<HTMLElement>('.main-pane');
  const mainShift = main && before.mainLeft !== null ? before.mainLeft - main.offsetLeft : 0;
  const layoutChanged = layoutKey(root, keys) !== before.layout;

  for (const [key, { el, frames }] of findBlocks(root, keys)) {
    if (before.blocks.has(key)) resume(key, el);
    else play(key, el, frames, 180);
  }
  if (main) {
    if (layoutChanged && Math.abs(mainShift) > 1) {
      play('main', main, [{ transform: `translateX(${mainShift}px)` }, { transform: 'none' }], 200);
    } else {
      resume('main', main);
    }
  }

  const items = findItems(root);
  const added = Array.from(items.keys()).filter((key) => !before.items.has(key));
  for (const [key, item] of items) {
    const old = before.items.get(key);
    // Long lists stay cheap: only what can be seen is animated
    if (!item.onScreen && !old?.onScreen) continue;
    if (!old) {
      if (!layoutChanged && added.length <= MAX_NEW_ITEMS) play(key, item.el, RISE, 180);
      continue;
    }
    resume(key, item.el);
    const zoom = item.el.currentCSSZoom ?? 1;
    const dx = (old.x - item.x) / zoom;
    const dy = (old.y - item.y) / zoom;
    if (layoutChanged || running.has(key) || Math.abs(dx) + Math.abs(dy) < 1) continue;
    item.el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 200, easing: EASE });
  }

  for (const [key, el] of findChecks(root)) {
    if (before.checks.get(key) === false && el.classList.contains('is-checked')) play(`check:${key}`, el, POP, 220);
    else resume(`check:${key}`, el);
  }

  // The closed drawer is kept just long enough to fade out
  const closed = before.drawer;
  if (closed && !root.querySelector('.drawer-backdrop')) {
    closed.inert = true;
    document.body.append(closed);
    closed.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 140, easing: EASE, fill: 'forwards' }).onfinish = () => closed.remove();
  }
}

/** Crossfades a change that recolors the whole window, such as the theme. */
export async function crossfade(change: () => void): Promise<void> {
  if (reducedMotion.matches || !document.startViewTransition) {
    change();
    return;
  }
  await document.startViewTransition(change).updateCallbackDone;
}
