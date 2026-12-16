package diag

import "testing"

func TestDiagnosticString(t *testing.T) {
	diagnostic := Diagnostic{File: "api.yaml", Line: 14, Col: 9, Message: "boom"}
	if got, expected := diagnostic.String(), "api.yaml:14:9: boom"; got != expected {
		t.Errorf("String() = %q, expected %q", got, expected)
	}
}

func TestListAddFormats(t *testing.T) {
	var list List
	list.Add("api.yaml", 2, 3, "duplicate key %q", "a")
	expected := Diagnostic{File: "api.yaml", Line: 2, Col: 3, Message: `duplicate key "a"`}
	if len(list) != 1 || list[0] != expected {
		t.Errorf("list = %v, expected [%v]", list, expected)
	}
}

func TestListSorted(t *testing.T) {
	tests := []struct {
		name     string
		input    [][2]int
		expected [][2]int
	}{
		{name: "line then column", input: [][2]int{{3, 1}, {2, 9}, {2, 4}}, expected: [][2]int{{2, 4}, {2, 9}, {3, 1}}},
		{name: "empty", input: nil, expected: nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var list List
			for _, position := range test.input {
				list.Add("api.yaml", position[0], position[1], "m")
			}
			sorted := list.Sorted()
			if len(sorted) != len(test.expected) {
				t.Fatalf("len = %d, expected %d", len(sorted), len(test.expected))
			}
			for i, position := range test.expected {
				if sorted[i].Line != position[0] || sorted[i].Col != position[1] {
					t.Errorf("sorted[%d] = %d:%d, expected %d:%d", i, sorted[i].Line, sorted[i].Col, position[0], position[1])
				}
			}
		})
	}
}

func TestListSortedBreaksTiesByMessageAndKeepsInput(t *testing.T) {
	var list List
	list.Add("api.yaml", 1, 1, "b")
	list.Add("api.yaml", 1, 1, "a")
	sorted := list.Sorted()
	if sorted[0].Message != "a" || sorted[1].Message != "b" {
		t.Errorf("sorted = %v, expected a before b", sorted)
	}
	if list[0].Message != "b" {
		t.Errorf("Sorted mutated its receiver: %v", list)
	}
}
