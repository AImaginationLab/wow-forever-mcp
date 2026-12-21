import { beforeEach, describe, expect, it, vi } from "vitest";

type Handlers = {
  ontoolinput?: (p: unknown) => void;
  ontoolresult?: (r: unknown) => void;
  ontoolcancelled?: (p: unknown) => void;
  onhostcontextchanged?: (c: unknown) => void;
  onerror?: (e: unknown) => void;
};
const state: {
  app?: Handlers & { connect: ReturnType<typeof vi.fn>; callServerTool: ReturnType<typeof vi.fn> };
  connectError?: Error;
  args?: unknown[];
} = {};

vi.mock("@modelcontextprotocol/ext-apps", () => ({
  App: class {
    connect = vi.fn(() => (state.connectError ? Promise.reject(state.connectError) : Promise.resolve()));
    getHostContext = vi.fn().mockReturnValue(undefined);
    callServerTool = vi.fn();
    constructor(...args: unknown[]) {
      state.args = args;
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
  state.connectError = undefined;
});

describe("startPanel", () => {
  it("connects after setting handlers", () => {
    startPanel("x", () => document.createTextNode("ok"));
    expect(state.app?.connect).toHaveBeenCalled();
    expect(state.app?.ontoolresult).toBeTypeOf("function");
  });

  it("turns the WebMCP bridge off", () => {
    startPanel("x", () => document.createTextNode("ok"));
    expect(state.args?.[2]).toEqual({ webMcpBridge: false });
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

  it("shows the text of a result without structuredContent in the status style, and isError in red", () => {
    startPanel("x", () => document.createTextNode("ok"));
    state.app?.ontoolresult?.({ content: [{ type: "text", text: "just text" }] });
    expect(text()).toBe("just text");
    expect(document.querySelector("p")?.className).toBe("status");
    state.app?.ontoolresult?.({ isError: true, content: [{ type: "text", text: "bad" }] });
    expect(document.querySelector("p")?.className).toBe("error");
  });

  it("says so when the host connection fails", async () => {
    state.connectError = new Error("no host");
    startPanel("x", () => document.createTextNode("ok"));
    await vi.waitFor(() => expect(text()).toBe("Could not connect to the host."));
    expect(document.querySelector("p")?.className).toBe("error");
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
