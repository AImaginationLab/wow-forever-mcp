import {
  App,
  applyDocumentTheme,
  applyHostFonts,
  applyHostStyleVariables,
  type McpUiHostContext,
} from "@modelcontextprotocol/ext-apps";
import type { CallToolResult } from "@modelcontextprotocol/client";
import { el } from "./dom";

const VERSION = "1.0.0";
const FALLBACK = "Something went wrong.";

export type PanelContext = {
  call(name: string, args: Record<string, unknown>): Promise<CallToolResult>;
};

// The first text block of a result, or a generic message.
export function errorText(result: CallToolResult): string {
  for (const block of result.content ?? []) {
    if (block.type === "text" && block.text) return block.text;
  }
  return FALLBACK;
}

// The text to show for a call that was rejected or threw.
export function rejectionText(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err) return err;
  return FALLBACK;
}

function applyHost(ctx: McpUiHostContext | undefined): void {
  if (!ctx) return;
  if (ctx.theme) applyDocumentTheme(ctx.theme);
  if (ctx.styles?.variables) applyHostStyleVariables(ctx.styles.variables);
  if (ctx.styles?.css?.fonts) applyHostFonts(ctx.styles.css.fonts);
}

export function startPanel(name: string, render: (data: unknown, ctx: PanelContext) => Node): void {
  const app = new App({ name: "wow-forever-" + name, version: VERSION }, {}, { webMcpBridge: false });
  const root = document.getElementById("app") ?? document.body;
  const show = (node: Node): void => root.replaceChildren(node);
  const message = (text: string, cls = "status"): void => show(el("p", { class: cls }, text));

  const ctx: PanelContext = {
    call: (toolName, args) => app.callServerTool({ name: toolName, arguments: args }),
  };

  app.ontoolinput = () => message("Loading…");
  app.ontoolresult = (result) => {
    if (result.isError) {
      message(errorText(result), "error");
      return;
    }
    // A result with text only: show the text as it is.
    if (result.structuredContent === undefined) {
      message(errorText(result));
      return;
    }
    try {
      show(render(result.structuredContent, ctx));
    } catch {
      message(FALLBACK, "error");
    }
  };
  app.ontoolcancelled = () => message("Cancelled");
  app.onerror = (err) => console.error(err);
  app.onhostcontextchanged = (hostCtx) => applyHost(hostCtx);

  void app.connect().then(
    () => applyHost(app.getHostContext()),
    (err: unknown) => {
      console.error(err);
      message("Could not connect to the host.", "error");
    },
  );
}
