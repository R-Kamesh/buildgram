package feed

import "testing"

func TestCursorRoundTrip(t *testing.T) {
	c := Cursor{AtMS: 1733212800123, PostID: 42}
	got, err := ParseCursor(c.String())
	if err != nil || got == nil || *got != c {
		t.Fatalf("round trip: %v %v", got, err)
	}
	for _, bad := range []string{"x", "1_", "_2", "1_2_3", "a_b"} {
		if _, err := ParseCursor(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if c, err := ParseCursor(""); c != nil || err != nil {
		t.Fatalf("empty cursor should mean first page")
	}
}

func TestSortEntriesNewestFirstWithTieBreak(t *testing.T) {
	es := []Entry{{1, 100}, {3, 200}, {2, 200}, {4, 50}}
	sortEntries(es)
	want := []int64{3, 2, 1, 4}
	for i, e := range es {
		if e.PostID != want[i] {
			t.Fatalf("got %v", es)
		}
	}
}
