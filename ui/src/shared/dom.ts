export type ElProps = { class?: string; title?: string };

// Builds an element. Strings always become text nodes, so game and player text can never become markup.
export function el(
  tag: string,
  props: ElProps = {},
  ...children: (Node | string | null)[]
): HTMLElement {
  const node = document.createElement(tag);
  if (props.class) node.className = props.class;
  if (props.title) node.title = props.title;
  for (const child of children) {
    if (child === null) continue;
    node.append(typeof child === "string" ? document.createTextNode(child) : child);
  }
  return node;
}
