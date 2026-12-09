package main

import (
	"slices"
	"testing"
)

func TestCombinedFilters(t *testing.T) {
	f := file{Name: "midsem.PDF", Semester: 3, Section: "PYQs and Assignments", fields: []string{"midsem.pdf"}}
	f.Course.Codes = []string{"CH2012"}
	other := f
	other.Semester = 2
	files := []file{other, f}
	if got := search(files, "course:ch2012 sem:3 ext:.pdf section:pyqs mid"); !slices.Equal(got, []int{1}) {
		t.Fatal(got)
	}
	if got := filterCompletions("sem:3 course:ch", files); !slices.Equal(got, []string{"sem:3 course:CH2012"}) {
		t.Fatal(got)
	}
}
