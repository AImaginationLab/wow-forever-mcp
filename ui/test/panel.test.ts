import { beforeEach, describe, expect, it, vi } from "vitest";

type Handlers = {
  ontoolinput?: (p: unknown) => void;
  ontoolresult?: (r: unknown) => void;
  ontoolcancelled?: (p: unknown) => void;
  onhostcontextchanged?: (c: unknown) => void;
  onerror?: (e: unknown) => void;
};
const state: { app?: Handlers & { connect: ReturnType<typeof vi.fn>; callServerTool: ReturnType<typeof vi.fn> } } = {};

vi.mock("@modelcontextprotocol/ext-apps", () => ({
  App: class {
    connect = vi.fn().mockResolvedValue(undefined);
    getHostContext = vi.fn().mockReturnValue(undefined);
    callServerTool = vi.fn();
    constructor() {
      state.app = this as never;
    }
  },
  applyDocumentTheme: vi.fn(),
  applyHostStyleVariables: vi.fn(),
  applyHostFonts: vi.fn(),
}));

import { errorText, rejectionText, startPanel } from "../src/shared/panel";

const text = () => document.body.textContent ?? "";

beforeEach(() => {
  document.body.innerHTML = "";
  state.app = undefined;
});

describe("startPanel", () => {
  it("connects after setting handlers", () => {
    startPanel("x", () => document.createTextNode("ok"));
    expect(state.app?.connect).toHaveBeenCalled();
    expect(state.app?.ontoolresult).toBeTypeOf("function");
  });

  it("shows Loading on tool input", () => {
    startPanel("x", () => document.createTextNode("ok"));
    state.app?.ontoolinput?.({ arguments: {} });
    expect(text()).toBe("Loading…");
  });

  it("shows Cancelled", () => {
    startPanel("x", () => document.createTextNode("ok"));
    state.app?.ontoolcancelled?.({});
    expect(text()).toBe("Cancelled");
  });

  it("renders structuredContent", () => {
    startPanel("x", (data) => document.createTextNode("got " + JSON.stringify(data)));
    state.app?.ontoolresult?.({ content: [], structuredContent: { a: 1 } });
    expect(text()).toBe('got {"a":1}');
  });

  it("shows the text of an isError result", () => {
    startPanel("x", () => document.createTextNode("ok"));
    state.app?.ontoolresult?.({
      isError: true,
      content: [{ type: "text", text: "no such item" }],
      structuredContent: { a: 1 },
    });
    expect(text()).toBe("no such item");
  });

  it("shows an error when structuredContent is missing", () => {
    startPanel("x", () => document.createTextNode("ok"));
    state.app?.ontoolresult?.({ content: [{ type: "text", text: "bad" }] });
    expect(text()).toBe("bad");
  });

  it("shows an error when render throws", () => {
    startPanel("x", () => {
      throw new Error("boom");
    });
    state.app?.ontoolresult?.({ content: [], structuredContent: {} });
    expect(text()).toBe("Something went wrong.");
  });
});

describe("rejectionText", () => {
  it("uses an Error's message or a string, and falls back for anything else", () => {
    expect(rejectionText(new Error("host said no"))).toBe("host said no");
    expect(rejectionText("plain text")).toBe("plain text");
    expect(rejectionText(new Error(""))).toBe("Something went wrong.");
    expect(rejectionText("")).toBe("Something went wrong.");
    expect(rejectionText({ code: 1 })).toBe("Something went wrong.");
    expect(rejectionText(undefined)).toBe("Something went wrong.");
  });
});

describe("errorText", () => {
  it("falls back when there is no text", () => {
    expect(errorText({ content: [] })).toBe("Something went wrong.");
    expect(errorText({ content: [{ type: "image", data: "", mimeType: "image/png" }] })).toBe("Something went wrong.");
  });
});
