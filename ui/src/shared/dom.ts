export type ElProps = { class?: string; title?: string };

// The tags the panels use. A tag is always one of these, never from data.
export type Tag =
  | "button" | "div" | "footer" | "h1" | "h2" | "header" | "p" | "section" | "span" | "strong"
  | "table" | "tbody" | "td" | "th" | "thead" | "tr";

// Builds an element. Strings always become text nodes, so game and player text can never become markup.
export function el(
  tag: Tag,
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
