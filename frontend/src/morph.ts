// Updates the page in place: only elements whose rendered HTML changed are touched, so typed text,
// focus and scroll positions survive a render, and long lists do not get rebuilt.

// What each live element looked like when it was last rendered. Comparing against this, not against
// the live element, leaves alone anything the user or a direct DOM update changed since then.
const rendered = new WeakMap<Node, Node>();

const KEY_ATTRS = ['id', 'data-key', 'data-task-id', 'data-subtask-id', 'data-list-id', 'data-toast-id', 'data-cal-date'];

function keyOf(node: Node): string {
  if (!(node instanceof Element)) return node.nodeName;
  let key = `${node.nodeName}.${node.classList[0] ?? ''}`;
  for (const name of KEY_ATTRS) {
    const value = node.getAttribute(name);
    if (value) key += `|${name}=${value}`;
  }
  return key;
}

function remember(live: Node, next: Node): void {
  rendered.set(live, next);
  for (let a = live.firstChild, b = next.firstChild; a && b; a = a.nextSibling, b = b.nextSibling) remember(a, b);
}

function create(next: Node): Node {
  const live = document.importNode(next, true);
  remember(live, next);
  return live;
}

function patchAttributes(live: Element, prev: Element, next: Element): void {
  for (const { name, value } of Array.from(next.attributes)) {
    const old = prev.getAttribute(name);
    if (old === value) continue;
    // Text the user has typed but not saved wins over a new rendered value
    if (name === 'value' && live instanceof HTMLInputElement && live.value === (old ?? '')) live.value = value;
    if (name === 'selected') (live as HTMLOptionElement).selected = true;
    if (name === 'checked') (live as HTMLInputElement).checked = true;
    live.setAttribute(name, value);
  }
  for (const { name } of Array.from(prev.attributes)) {
    if (next.hasAttribute(name)) continue;
    if (name === 'checked') (live as HTMLInputElement).checked = false;
    live.removeAttribute(name);
  }
}

function patchNode(live: Node, next: Node): void {
  const prev = rendered.get(live) ?? live.cloneNode(true);
  rendered.set(live, next);
  if (prev.isEqualNode(next)) {
    remember(live, next);
    return;
  }
  if (!(live instanceof Element)) {
    live.nodeValue = next.nodeValue;
    return;
  }
  patchAttributes(live, prev as Element, next as Element);
  if (live instanceof HTMLTextAreaElement && live.value === prev.textContent) live.value = next.textContent ?? '';
  patchChildren(live, next);
}

function patchChildren(live: Node, next: Node): void {
  const reusable = new Map<string, Node[]>();
  for (const child of Array.from(live.childNodes)) {
    const key = keyOf(child);
    const same = reusable.get(key);
    if (same) same.push(child);
    else reusable.set(key, [child]);
  }
  for (const same of reusable.values()) same.reverse();

  const pairs = Array.from(next.childNodes, (child) => ({ next: child, live: reusable.get(keyOf(child))?.pop() ?? null }));
  for (const same of reusable.values()) for (const child of same) (child as ChildNode).remove();

  let cursor: Node | null = live.firstChild;
  for (const pair of pairs) {
    if (!pair.live) {
      live.insertBefore(create(pair.next), cursor);
      continue;
    }
    if (cursor && cursor !== pair.live && cursor.nextSibling === pair.live) {
      // One element moved further down: move only that one, not everything after it
      live.appendChild(cursor);
      cursor = pair.live;
    }
    if (cursor === pair.live) cursor = cursor.nextSibling;
    else live.insertBefore(pair.live, cursor);
    patchNode(pair.live, pair.next);
  }
}

/** Makes the children of root match html. */
export function morph(root: HTMLElement, html: string): void {
  const template = document.createElement('template');
  template.innerHTML = html;
  const active = document.activeElement as HTMLElement | null;
  patchChildren(root, template.content);
  // Moving an element drops its focus
  if (active && active !== document.activeElement && root.contains(active)) active.focus({ preventScroll: true });
}
