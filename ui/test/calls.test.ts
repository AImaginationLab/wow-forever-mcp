import { describe, expect, it, vi } from "vitest";
import { callOnce, guarded, whenDone } from "../src/shared/calls";
import { failed, ok, type Call } from "./helpers";

describe("callOnce", () => {
  it("keeps a success and does not call again", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok({ a: 1 }));
    const calls = callOnce(call);
    await expect(calls.run("k", "wow_tool", { x: 1 })).resolves.toEqual({ a: 1 });
    expect(call).toHaveBeenCalledWith("wow_tool", { x: 1 });
    expect(calls.cached("k")).toEqual({ a: 1 });
    await expect(calls.run("k", "wow_tool", { x: 1 })).resolves.toEqual({ a: 1 });
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("does not keep a failure, and calls again next time", async () => {
    const call = vi.fn<Call>().mockResolvedValueOnce(failed("try later")).mockResolvedValueOnce(ok({ a: 1 }));
    const calls = callOnce(call);
    await expect(calls.run("k", "wow_tool", {})).rejects.toThrow("try later");
    expect(calls.cached("k")).toBeUndefined();
    expect(calls.pending("k")).toBe(false);
    await expect(calls.run("k", "wow_tool", {})).resolves.toEqual({ a: 1 });
    expect(call).toHaveBeenCalledTimes(2);
  });

  it("makes one call for repeated requests while one is pending", async () => {
    let answer: (r: ReturnType<typeof ok>) => void = () => {};
    const call = vi.fn<Call>(() => new Promise((resolve) => (answer = resolve)));
    const calls = callOnce(call);
    const first = calls.run("k", "wow_tool", {});
    const second = calls.run("k", "wow_tool", {});
    expect(calls.pending("k")).toBe(true);
    expect(call).toHaveBeenCalledTimes(1);
    answer(ok({ a: 1 }));
    await expect(Promise.all([first, second])).resolves.toEqual([{ a: 1 }, { a: 1 }]);
    expect(calls.pending("k")).toBe(false);
  });

  it("turns a call that throws at once into a rejection", async () => {
    const calls = callOnce(
      vi.fn<Call>(() => {
        throw new Error("not connected yet");
      }),
    );
    await expect(calls.run("k", "wow_tool", {})).rejects.toThrow("not connected yet");
    expect(calls.pending("k")).toBe(false);
  });

  it("rejects with the text of an isError result, a result without structuredContent or a rejection", async () => {
    const run = (call: Call) => callOnce(call).run("k", "wow_tool", {});
    await expect(run(vi.fn<Call>().mockResolvedValue(failed("no such item")))).rejects.toThrow("no such item");
    await expect(run(vi.fn<Call>().mockResolvedValue({ content: [{ type: "text", text: "plain text" }] }))).rejects.toThrow("plain text");
    await expect(run(vi.fn<Call>().mockRejectedValue("host said no"))).rejects.toThrow("host said no");
    await expect(run(vi.fn<Call>().mockRejectedValue({ code: 1 }))).rejects.toThrow("Something went wrong.");
  });

  it("keeps results per key, including one given with keep", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok({ b: 2 }));
    const calls = callOnce(call);
    calls.keep("a", { a: 1 });
    await expect(calls.run("a", "wow_tool", {})).resolves.toEqual({ a: 1 });
    expect(call).not.toHaveBeenCalled();
    await expect(calls.run("b", "wow_tool", {})).resolves.toEqual({ b: 2 });
    expect(call).toHaveBeenCalledTimes(1);
  });
});

describe("whenDone and guarded", () => {
  const boom = () => {
    throw new Error("cannot draw");
  };

  it("shows a result, or the text of a rejection", async () => {
    const shown: string[] = [];
    const fail = (t: string) => shown.push("fail " + t);
    whenDone(Promise.resolve({ a: 1 }), (row) => shown.push("ok " + JSON.stringify(row)), fail);
    whenDone(Promise.reject(new Error("no")), () => shown.push("ok"), fail);
    await vi.waitFor(() => expect(shown).toHaveLength(2));
    expect(shown).toEqual(['ok {"a":1}', "fail no"]);
  });

  it("turns a throwing renderer into the error text, with nothing unhandled", async () => {
    const shown: string[] = [];
    whenDone(Promise.resolve({}), boom, (t) => shown.push(t));
    guarded(boom, (t) => shown.push(t));
    await vi.waitFor(() => expect(shown).toEqual(["cannot draw", "cannot draw"]));
  });
});
