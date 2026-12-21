package wow

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func hday(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ids(c *Calendar) []string {
	out := []string{}
	for _, e := range c.Events {
		out = append(out, e.ID)
	}
	return out
}

func TestHolidayCalendarDec21(t *testing.T) {
	c, err := HolidayCalendar(hday(t, "2026-12-21"), 90)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"winter-veil", "darkmoon-faire", "lunar-festival", "love-is-in-the-air", "darkmoon-faire", "darkmoon-faire"}
	if got := ids(c); !slices.Equal(got, want) {
		t.Fatalf("ids %v, want %v", got, want)
	}
	wv := c.Events[0]
	if wv.Status != "open" || wv.DaysLeft == nil || *wv.DaysLeft != 13 || !wv.Confirmed || wv.DaysUntilStart != nil {
		t.Errorf("winter veil: %+v", wv)
	}
	f := c.Events[1]
	if f.Status != "upcoming" || f.Start != "2027-01-04" || f.Setup != "2027-01-01" || f.DaysUntilStart == nil ||
		*f.DaysUntilStart != 14 || f.Where != "Elwynn Forest" || f.Confirmed || f.Label != FaireLabel || f.DaysLeft != nil {
		t.Errorf("jan faire: %+v", f)
	}
	if f := c.Events[4]; f.Start != "2027-02-08" || f.Where != "Mulgore" {
		t.Errorf("feb faire: %+v", f)
	}
	if slices.Contains(ids(c), "noblegarden") {
		t.Error("noblegarden should be out of range")
	}
	if c.Today != "2026-12-21" || c.Days != 90 || c.Note == "" {
		t.Errorf("calendar: %+v", c)
	}
	if len(c.Notes) != 0 {
		t.Errorf("notes: %v", c.Notes)
	}
}

func TestHolidayCalendarBeforeList(t *testing.T) {
	c, err := HolidayCalendar(hday(t, "2026-11-20"), 60)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.Notes, "The hand-kept holiday list starts on 2026-12-15; earlier holidays aren't listed.") {
		t.Errorf("notes: %v", c.Notes)
	}
}

func TestHolidayCalendarSaturdayNote(t *testing.T) {
	// May 2027 starts on a Saturday.
	c, err := HolidayCalendar(hday(t, "2027-04-20"), 30)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.Notes, "This month starts on a Saturday, so these dates are less certain.") {
		t.Errorf("notes: %v", c.Notes)
	}
}

func TestHolidayCalendarSettingUp(t *testing.T) {
	c, err := HolidayCalendar(hday(t, "2027-01-02"), 30)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range c.Events {
		if e.ID == "darkmoon-faire" && e.Start == "2027-01-04" {
			if e.Status != "setting up" || e.DaysUntilStart == nil || *e.DaysUntilStart != 2 {
				t.Errorf("jan faire: %+v", e)
			}
			return
		}
	}
	t.Fatalf("jan faire missing: %v", ids(c))
}

func TestHolidayCalendarPastList(t *testing.T) {
	c, err := HolidayCalendar(hday(t, "2027-12-20"), 90)
	if err != nil {
		t.Fatal(err)
	}
	if c.Events[0].ID != "winter-veil" || c.Events[0].Status != "open" {
		t.Errorf("first event: %+v", c.Events[0])
	}
	if !strings.Contains(strings.Join(c.Notes, "\n"), "The hand-kept holiday list ends on 2028-01-02") {
		t.Errorf("notes: %v", c.Notes)
	}
}

func TestHolidayCalendarLastDay(t *testing.T) {
	c, err := HolidayCalendar(hday(t, "2027-01-02"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if e := c.Events[0]; e.ID != "winter-veil" || e.DaysLeft == nil || *e.DaysLeft != 1 {
		t.Errorf("last day: %+v", e)
	}
}

func TestEmbeddedHolidays(t *testing.T) {
	list, err := holidayList()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no holidays")
	}
	for _, h := range list {
		if h.ID == "" || h.Name == "" || h.start.IsZero() || h.end.Before(h.start) ||
			h.start.Format(time.DateOnly) != h.Start || h.end.Format(time.DateOnly) != h.End {
			t.Errorf("holiday %+v", h)
		}
	}
}

func TestHolidayCalendarBounds(t *testing.T) {
	for _, n := range []int{0, 401, -1} {
		if _, err := HolidayCalendar(hday(t, "2026-12-21"), n); err == nil {
			t.Errorf("days %d: want error", n)
		}
	}
}
