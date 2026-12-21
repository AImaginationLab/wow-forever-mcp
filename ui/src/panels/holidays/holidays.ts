import type { CallToolResult } from "@modelcontextprotocol/client";
import { isRecord, num, records, str, type Row } from "../../shared/data";
import { calendarDate, dateRange, dayCount } from "../../shared/dates";
import { el } from "../../shared/dom";
import { renderFaire } from "../../shared/faire";
import { errorText, type PanelContext } from "../../shared/panel";

const FALLBACK = "Something went wrong.";
const ASK = "Ask Claude to choose your auction house to see the Faire plan.";

function rejectionText(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err) return err;
  return FALLBACK;
}

const isFaire = (e: Row): boolean => str(e.id) === "darkmoon-faire";

// The Faire that starts first: wow_darkmoon_faire plans only the current or next one.
function nextFaire(events: Row[]): Row | null {
  let next: Row | null = null;
  for (const e of events) {
    if (isFaire(e) && (next === null || str(e.start) < str(next.start))) next = e;
  }
  return next;
}

// "13 days left" while open, "in 14 days" before it starts.
function whenText(e: Row): string {
  if (str(e.status) === "open") {
    const left = num(e.days_left);
    return left === null ? "open" : `${dayCount(left)} left`;
  }
  const until = num(e.days_until_start);
  return until === null ? "" : `in ${dayCount(until)}`;
}

// "Jan 4 – Jan 10 · Elwynn Forest · setup Jan 1"
function metaText(e: Row): string {
  const setup = str(e.setup);
  return [dateRange(str(e.start), str(e.end)), str(e.where), setup ? `setup ${calendarDate(setup)}` : ""].filter((p) => p !== "").join(" · ");
}

// renderHolidays draws the wow_holidays calendar. A Faire row's "Faire plan"
// button calls wow_darkmoon_faire for the calendar's house and day; the
// result is kept, a failure is not.
export function renderHolidays(data: unknown, ctx: PanelContext): Node {
  if (!isRecord(data) || !Array.isArray(data.events)) throw new Error("holidays: unknown result");
  const house = num(data.house_id);
  const today = str(data.today);

  let plan: Row | null = null;
  let inflight: Promise<Row> | null = null;
  const fetchPlan = (): Promise<Row> => {
    if (plan) return Promise.resolve(plan);
    if (!inflight) {
      let call: Promise<CallToolResult>;
      try {
        call = ctx.call("wow_darkmoon_faire", { house_id: house, today });
      } catch (err) {
        call = Promise.reject(err);
      }
      inflight = call
        .then((result) => {
          if (result.isError || !isRecord(result.structuredContent)) throw new Error(errorText(result));
          plan = result.structuredContent;
          return plan;
        })
        .finally(() => {
          inflight = null;
        });
    }
    return inflight;
  };

  const faireActions = (): HTMLElement => {
    if (house === null) return el("p", { class: "small event-actions" }, ASK);
    const button = el("button", {}, "Faire plan") as HTMLButtonElement;
    button.type = "button";
    const problem = el("p", { class: "small error" });
    const view = el("div", { class: "plan" });
    let shown = false;
    problem.hidden = true;
    view.hidden = true;
    button.addEventListener("click", () => {
      if (plan) {
        shown = !shown;
        view.hidden = !shown;
        return;
      }
      button.disabled = true;
      problem.hidden = true;
      problem.textContent = "";
      fetchPlan().then(
        (row) => {
          view.replaceChildren(renderFaire(row));
          view.hidden = false;
          shown = true;
          button.disabled = false;
        },
        (err: unknown) => {
          problem.textContent = rejectionText(err);
          problem.hidden = false;
          button.disabled = false;
        },
      );
    });
    return el("div", { class: "event-actions" }, button, problem, view);
  };

  const events = records(data.events);
  const planned = nextFaire(events);

  const eventRow = (e: Row): HTMLElement => {
    const when = whenText(e);
    return el(
      "div",
      { class: "event" },
      el(
        "div",
        { class: "event-head" },
        el("span", { class: "event-name" }, str(e.name) || "Event"),
        e.confirmed === false ? el("span", { class: "badge", title: "The dates are an estimate" }, "estimate") : null,
        when ? el("span", { class: "event-when" }, when) : null,
      ),
      el("p", { class: "small event-meta" }, metaText(e)),
      e === planned ? faireActions() : null,
    );
  };

  const open = events.filter((e) => str(e.status) === "open");
  const coming = events.filter((e) => str(e.status) !== "open");
  const section = (title: string, list: Row[]): HTMLElement | null =>
    list.length === 0 ? null : el("section", {}, el("h2", {}, title), ...list.map(eventRow));

  const days = num(data.days);
  const sub = [today ? `Today ${calendarDate(today)}` : "", days === null ? "" : `next ${dayCount(days)}`].filter((p) => p !== "").join(", ");
  const notes = [str(data.note), ...(Array.isArray(data.notes) ? data.notes.map(str) : [])].filter((n) => n !== "");
  return el(
    "div",
    { class: "holidays" },
    el("header", { class: "panel-head" }, el("h1", {}, "Holidays"), el("p", { class: "sub" }, el("span", {}, sub))),
    events.length === 0 ? el("p", { class: "empty" }, "Nothing on or coming up in this window.") : null,
    section("On now", open),
    section("Coming up", coming),
    notes.length > 0 ? el("footer", { class: "panel-foot" }, ...notes.map((n) => el("p", { class: "note" }, n))) : null,
  );
}
