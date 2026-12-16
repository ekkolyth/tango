package tango

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ekkolyth/tango/internal/wire"
)

func TestDateDecode(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    Date
		expectedErr bool
	}{
		{name: "leap day", input: `"2024-02-29"`, expected: Date{Year: 2024, Month: time.February, Day: 29}, expectedErr: false},
		{name: "earliest date", input: `"0001-01-01"`, expected: Date{Year: 1, Month: time.January, Day: 1}, expectedErr: false},
		{name: "not a leap year", input: `"2023-02-29"`, expected: Date{}, expectedErr: true},
		{name: "month out of range", input: `"2024-13-01"`, expected: Date{}, expectedErr: true},
		{name: "unpadded", input: `"2024-2-9"`, expected: Date{}, expectedErr: true},
		{name: "datetime", input: `"2024-02-29T00:00:00Z"`, expected: Date{}, expectedErr: true},
		{name: "no separators", input: `"20240229"`, expected: Date{}, expectedErr: true},
		{name: "empty string", input: `""`, expected: Date{}, expectedErr: true},
		{name: "null", input: `null`, expected: Date{}, expectedErr: true},
		{name: "number", input: `5`, expected: Date{}, expectedErr: true},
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
		{name: "leap day", input: Date{Year: 2024, Month: time.February, Day: 29}, expectedText: "2024-02-29"},
		{name: "earliest date", input: Date{Year: 1, Month: time.January, Day: 1}, expectedText: "0001-01-01"},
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
		{name: "zero value", input: Date{}},
		{name: "day not in month", input: Date{Year: 2023, Month: time.February, Day: 30}},
		{name: "year past 9999", input: Date{Year: 10000, Month: time.January, Day: 1}},
		{name: "month out of range", input: Date{Year: 2024, Month: 13, Day: 1}},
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

func TestDatePatternMatchesWire(t *testing.T) {
	if datePattern.String() != wire.DatePattern {
		t.Errorf("datePattern = %q, expected wire.DatePattern %q", datePattern.String(), wire.DatePattern)
	}
}
