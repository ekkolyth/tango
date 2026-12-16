package tango

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDateDecode(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    Date
		expectedErr bool
	}{
		{"leap day", `"2024-02-29"`, Date{Year: 2024, Month: time.February, Day: 29}, false},
		{"earliest date", `"0001-01-01"`, Date{Year: 1, Month: time.January, Day: 1}, false},
		{"not a leap year", `"2023-02-29"`, Date{}, true},
		{"month out of range", `"2024-13-01"`, Date{}, true},
		{"unpadded", `"2024-2-9"`, Date{}, true},
		{"datetime", `"2024-02-29T00:00:00Z"`, Date{}, true},
		{"no separators", `"20240229"`, Date{}, true},
		{"empty string", `""`, Date{}, true},
		{"null", `null`, Date{}, true},
		{"number", `5`, Date{}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var decoded Date
			err := json.Unmarshal([]byte(test.input), &decoded)
			if (err != nil) != test.expectedErr {
				t.Fatalf("Unmarshal error = %v, expected error %v", err, test.expectedErr)
			}
			if decoded != test.expected {
				t.Errorf("Unmarshal = %+v, expected %+v", decoded, test.expected)
			}
		})
	}
}

func TestDateEncode(t *testing.T) {
	tests := []struct {
		name         string
		input        Date
		expectedText string
	}{
		{"leap day", Date{Year: 2024, Month: time.February, Day: 29}, "2024-02-29"},
		{"earliest date", Date{Year: 1, Month: time.January, Day: 1}, "0001-01-01"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.input.String(); got != test.expectedText {
				t.Errorf("String() = %q, expected %q", got, test.expectedText)
			}
			encoded, err := json.Marshal(test.input)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if expected := `"` + test.expectedText + `"`; string(encoded) != expected {
				t.Errorf("Marshal = %s, expected %s", encoded, expected)
			}

			var decoded Date
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if decoded != test.input {
				t.Errorf("round trip = %+v, expected %+v", decoded, test.input)
			}
		})
	}
}

func TestDateEncodeRejectsNonCalendarDate(t *testing.T) {
	tests := []struct {
		name  string
		input Date
	}{
		{"zero value", Date{}},
		{"day not in month", Date{Year: 2023, Month: time.February, Day: 30}},
		{"year past 9999", Date{Year: 10000, Month: time.January, Day: 1}},
		{"month out of range", Date{Year: 2024, Month: 13, Day: 1}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := json.Marshal(test.input)
			if err == nil || !strings.Contains(err.Error(), "is not a calendar date") {
				t.Fatalf("Marshal = %s, %v, expected an error containing %q", encoded, err, "is not a calendar date")
			}
		})
	}
}
