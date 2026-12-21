import type { CallToolResult } from "@modelcontextprotocol/client";
import { isRecord, type Row } from "./data";
import { errorText, rejectionText, type PanelContext } from "./panel";

export type Calls = {
  // The kept result for key, if a call for it succeeded.
  cached(key: string): Row | undefined;
  // Whether a call for key is running.
  pending(key: string): boolean;
  // Keeps a result the panel already has, such as the one it opened with.
  keep(key: string, row: Row): void;
  // Calls a tool once per key: requests while a call is running share it,
  // and only a success is kept, so after a failure the next request calls
  // again. A failure rejects with an Error holding the text to show.
  run(key: string, tool: string, args: Record<string, unknown>): Promise<Row>;
};

// The structuredContent of a call, or a rejection with the text to show.
function start(call: PanelContext["call"], tool: string, args: Record<string, unknown>): Promise<Row> {
  let pending: Promise<CallToolResult>;
  try {
    pending = call(tool, args);
  } catch (err) {
    return Promise.reject(new Error(rejectionText(err)));
  }
  return pending.then(
    (result) => {
      if (result.isError || !isRecord(result.structuredContent)) throw new Error(errorText(result));
      return result.structuredContent;
    },
    (err: unknown) => {
      throw new Error(rejectionText(err));
    },
  );
}

export function callOnce(call: PanelContext["call"]): Calls {
  const done = new Map<string, Row>();
  const inflight = new Map<string, Promise<Row>>();
  return {
    cached: (key) => done.get(key),
    pending: (key) => inflight.has(key),
    keep: (key, row) => {
      done.set(key, row);
    },
    run(key, tool, args) {
      const kept = done.get(key);
      if (kept) return Promise.resolve(kept);
      let running = inflight.get(key);
      if (!running) {
        running = start(call, tool, args)
          .then((row) => {
            done.set(key, row);
            return row;
          })
          .finally(() => inflight.delete(key));
        inflight.set(key, running);
      }
      return running;
    },
  };
}
