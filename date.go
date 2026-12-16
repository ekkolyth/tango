package tango

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

func (d Date) MarshalJSON() ([]byte, error) {
	if !isCalendarDate(d.Year, int(d.Month), d.Day) {
		return nil, fmt.Errorf("tango: Date{Year: %d, Month: %d, Day: %d} is not a calendar date", d.Year, int(d.Month), d.Day)
	}
	return json.Marshal(d.String())
}

// the decoder and encoder must accept the same dates, so both go through here
func isCalendarDate(year, month, day int) bool {
	if year < 0 || year > 9999 {
		return false
	}
	// time.Date rolls an impossible day (Feb 29 in 2023) into the next month
	normalized := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return normalized.Year() == year && int(normalized.Month()) == month && normalized.Day() == day
}

func (d *Date) UnmarshalJSON(data []byte) error {
	var text string
	// null would otherwise decode into an empty string without error
	if len(data) == 0 || data[0] != '"' {
		return fmt.Errorf("date must be a string like 2024-02-29, got %s", data)
	}
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	if !datePattern.MatchString(text) {
		return fmt.Errorf("date %q must look like 2024-02-29", text)
	}

	year, _ := strconv.Atoi(text[0:4])
	month, _ := strconv.Atoi(text[5:7])
	day, _ := strconv.Atoi(text[8:10])

	if !isCalendarDate(year, month, day) {
		return fmt.Errorf("date %q is not a real calendar date", text)
	}

	*d = Date{Year: year, Month: time.Month(month), Day: day}
	return nil
}
