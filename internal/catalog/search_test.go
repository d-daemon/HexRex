package catalog

import (
	"reflect"
	"testing"
)

func TestMatchAgreesWithSearch(t *testing.T) {
	c := testCatalog(t)
	for _, q := range []string{"", "zed", "example", "night", "ann day", "rose cafe", "nothing", "!!!"} {
		if got, want := ids(Match(c.All(), q)), ids(c.Search(q, Filter{})); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", q, got, want)
		}
	}
	popular := c.Popular()
	if got, want := ids(Match(popular, "")), ids(popular); !reflect.DeepEqual(got, want) {
		t.Errorf("an empty query changed the order: %v", got)
	}
}

func TestSearch(t *testing.T) {
	c := testCatalog(t)
	for _, tc := range []struct {
		query string
		f     Filter
		want  []string
	}{
		{"", Filter{}, []string{"example-day", "example-night", "night-example", "rose", "zed", "zed-2"}},
		{"  ", Filter{Tone: LightOnly}, []string{"example-day", "zed-2"}},
		{"", Filter{Popular: true}, []string{"example-day", "example-night", "rose"}},
		{"", Filter{Popular: true, Tone: DarkOnly}, []string{"example-night", "rose"}},
		{"zed", Filter{}, []string{"zed", "zed-2"}},
		{"EXAMPLE", Filter{}, []string{"example-night", "example-day", "night-example"}},
		{"night", Filter{}, []string{"night-example", "example-night"}},
		{"night example", Filter{}, []string{"night-example", "example-night"}},
		{"example-night", Filter{}, []string{"example-night", "night-example"}},
		{"ann", Filter{}, []string{"example-night", "example-day"}},
		{"ann day", Filter{}, []string{"example-day"}},
		{"rose cafe", Filter{}, []string{"rose"}},
		{"xample", Filter{Tone: LightOnly}, []string{"example-day"}},
		{"nothing", Filter{}, []string{}},
		{"!!!", Filter{Tone: LightOnly}, []string{"example-day", "zed-2"}},
	} {
		if got := ids(c.Search(tc.query, tc.f)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Search(%q, %+v) = %v, want %v", tc.query, tc.f, got, tc.want)
		}
	}
}
