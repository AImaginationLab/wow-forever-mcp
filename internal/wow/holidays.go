package wow

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

// Holiday is one hand-kept entry of the holiday list.
type Holiday struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Start     string `json:"start" jsonschema:"YYYY-MM-DD"`
	End       string `json:"end" jsonschema:"YYYY-MM-DD"`
	Confirmed bool   `json:"confirmed"`
}

// Event is a holiday or a Darkmoon Faire on the calendar.
type Event struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Start          string `json:"start" jsonschema:"YYYY-MM-DD; a Faire's opening day"`
	End            string `json:"end" jsonschema:"YYYY-MM-DD, the last day"`
	Status         string `json:"status" jsonschema:"open, setting up or upcoming"`
	DaysUntilStart *int   `json:"days_until_start,omitempty" jsonschema:"days from today to the start; not set while open"`
	DaysLeft       *int   `json:"days_left,omitempty" jsonschema:"days left including today (1 on the last day); only while open"`
	Confirmed      bool   `json:"confirmed" jsonschema:"false means the dates are an estimate"`
	Label          string `json:"label,omitempty"`
	Where          string `json:"where,omitempty" jsonschema:"Darkmoon Faire only"`
	Setup          string `json:"setup,omitempty" jsonschema:"YYYY-MM-DD, Darkmoon Faire only"`
}

// Calendar is the answer of wow_holidays.
type Calendar struct {
	Today   string   `json:"today"`
	Days    int      `json:"days"`
	HouseID int64    `json:"house_id,omitempty"`
	Events  []Event  `json:"events" jsonschema:"sorted by start"`
	Note    string   `json:"note"`
	Notes   []string `json:"notes,omitempty"`
}

// Holiday calendar limits.
const (
	MaxHolidayDays     = 400
	DefaultHolidayDays = 90
)

const holidayNote = "Blizzard publishes no holiday calendar: Darkmoon Faire dates follow the community schedule and the other holidays are a hand-kept list; dates marked unconfirmed are estimates."

func loadHolidays() ([]Holiday, error) {
	var h []Holiday
	err := readData("data/holidays.json", &h)
	return h, err
}

func utcDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}

// HolidayCalendar lists the holidays and Darkmoon Faires that are open on
// today (UTC) or start within days days. It is pure date maths and makes no
// Blizzard requests.
func HolidayCalendar(today time.Time, days int) (*Calendar, error) {
	if days < 1 || days > MaxHolidayDays {
		return nil, fmt.Errorf("days must be between 1 and %d (got %d)", MaxHolidayDays, days)
	}
	holidays, err := loadHolidays()
	if err != nil {
		return nil, err
	}
	today = utcDate(today)
	limit := today.AddDate(0, 0, days)
	cal := &Calendar{Today: today.Format(time.DateOnly), Days: days, Events: []Event{}, Note: holidayNote}

	add := func(e Event, start, end time.Time) {
		if end.Before(today) || start.After(limit) {
			return
		}
		e.Start, e.End = start.Format(time.DateOnly), end.Format(time.DateOnly)
		switch {
		case !today.Before(start) && !today.After(end):
			e.Status = "open"
			e.DaysLeft = ptr(daysBetween(today, end) + 1)
		default:
			e.Status = "upcoming"
			e.DaysUntilStart = ptr(daysBetween(today, start))
		}
		cal.Events = append(cal.Events, e)
	}
	var lastEnd time.Time
	for _, h := range holidays {
		start, err1 := time.Parse(time.DateOnly, h.Start)
		end, err2 := time.Parse(time.DateOnly, h.End)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("embedded holidays: bad dates for %s", h.ID)
		}
		if end.After(lastEnd) {
			lastEnd = end
		}
		add(Event{ID: h.ID, Name: h.Name, Confirmed: h.Confirmed}, start, end)
	}
	if limit.After(lastEnd) {
		cal.Notes = append(cal.Notes, fmt.Sprintf("The hand-kept holiday list ends on %s; later holidays aren't listed yet.", lastEnd.Format(time.DateOnly)))
	}

	// Faires from last month (it may still be open) through the month
	// holding the limit.
	for i := today.Year()*12 + int(today.Month()) - 2; i <= limit.Year()*12+int(limit.Month())-1; i++ {
		year, month := i/12, time.Month(i%12+1)
		setup, opens, closes, where := faireFor(year, month)
		before := len(cal.Events)
		add(Event{ID: "darkmoon-faire", Name: "Darkmoon Faire", Label: FaireLabel, Where: where, Setup: setup.Format(time.DateOnly)}, opens, closes)
		if len(cal.Events) == before {
			continue
		}
		if e := &cal.Events[len(cal.Events)-1]; e.Status == "upcoming" && !today.Before(setup) {
			e.Status = "setting up"
		}
		if time.Date(year, month, 1, 0, 0, 0, 0, time.UTC).Weekday() == time.Saturday {
			note := "This month starts on a Saturday, so these dates are less certain."
			if !slices.Contains(cal.Notes, note) {
				cal.Notes = append(cal.Notes, note)
			}
		}
	}
	slices.SortStableFunc(cal.Events, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.ID, b.ID))
	})
	return cal, nil
}
