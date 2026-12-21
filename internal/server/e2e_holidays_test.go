package server

import (
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

func TestHolidaysTool(t *testing.T) {
	args := map[string]any{"today": "2026-12-21"}
	cs, _ := connect(t, 116)
	res := call(t, cs, "wow_holidays", args)
	wantOK(t, "holidays", res, "On now: Feast of Winter Veil (13 days left).")
	var c wow.Calendar
	structured(t, res, &c)
	if c.HouseID != 116 || len(c.Events) != 6 {
		t.Errorf("calendar: %+v", c)
	}

	res = call(t, cs, "wow_holidays", map[string]any{"today": "2026-12-21", "house_id": 77})
	structured(t, res, &c)
	if c.HouseID != 77 {
		t.Errorf("house_id %d, want 77", c.HouseID)
	}

	cs, _ = connect(t, 0)
	res = call(t, cs, "wow_holidays", args)
	wantOK(t, "holidays", res, "Next: Darkmoon Faire on 2027-01-04.")
	c = wow.Calendar{}
	structured(t, res, &c)
	if c.HouseID != 0 {
		t.Errorf("house_id %d, want omitted", c.HouseID)
	}
	if _, ok := res.StructuredContent.(map[string]any)["house_id"]; ok {
		t.Error("house_id should be absent")
	}

	wantToolError(t, "bad date", call(t, cs, "wow_holidays", map[string]any{"today": "2026-13-40"}), "YYYY-MM-DD")
	wantToolError(t, "bad days", call(t, cs, "wow_holidays", map[string]any{"days": 401}), "days")
}
