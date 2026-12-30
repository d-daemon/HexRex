package theme

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
)

func fullTheme() Theme {
	t := Theme{
		ID: "sample", Name: "Sample", Light: false,
		Background: RGB{16, 32, 48}, Foreground: RGB{224, 230, 240},
		Cursor: RGB{255, 204, 0}, CursorText: RGB{16, 32, 49},
		SelectionBG: RGB{51, 77, 102}, SelectionFG: RGB{255, 255, 255},
		Extra:   map[int]RGB{16: {1, 2, 3}, 255: {4, 5, 6}},
		License: "MIT", Author: "Someone", SourceURL: "https://example.com/a",
		PairID: "sample-light", Rank: 3, Origin: "builtin",
	}
	for i := range t.ANSI {
		t.ANSI[i] = RGB{uint8(i), uint8(i * 2), uint8(i * 3)}
	}
	return t
}

func TestThemeJSONRoundTrip(t *testing.T) {
	want := fullTheme()
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got Theme
	if err := json.Unmarshal(b, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func jsonKeys(t *testing.T, th Theme) []string {
	t.Helper()
	b, err := json.Marshal(th)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestThemeJSONKeys(t *testing.T) {
	all := []string{"ansi", "author", "background", "cursor", "cursor_text", "extra", "foreground", "id", "license", "light", "name", "origin", "pair_id", "rank", "selection_bg", "selection_fg", "source_url"}
	if got := jsonKeys(t, fullTheme()); !reflect.DeepEqual(got, all) {
		t.Errorf("full theme: got %v", got)
	}
	always := []string{"ansi", "background", "cursor", "cursor_text", "foreground", "id", "license", "light", "name", "selection_bg", "selection_fg"}
	if got := jsonKeys(t, Theme{}); !reflect.DeepEqual(got, always) {
		t.Errorf("empty theme: got %v", got)
	}
}

func TestIsLight(t *testing.T) {
	dark, light := RGB{16, 32, 48}, RGB{224, 230, 240}
	if isLight(dark, light) {
		t.Error("dark background with light text counted as light")
	}
	if !isLight(light, dark) {
		t.Error("light background with dark text counted as dark")
	}
	if isLight(dark, dark) {
		t.Error("equal colors must count as dark")
	}
	// Blue has the larger numbers but is darker than green.
	if isLight(RGB{0, 0, 255}, RGB{0, 160, 0}) {
		t.Error("luminance weights are wrong")
	}
}

func TestPalette256(t *testing.T) {
	th := fullTheme()
	th.Extra = nil
	p := th.Palette256()
	for i := range th.ANSI {
		if p[i] != th.ANSI[i] {
			t.Errorf("color %d = %v", i, p[i])
		}
	}
	for i, want := range map[int]string{16: "#000000", 17: "#00005f", 21: "#0000ff", 124: "#af0000", 196: "#ff0000", 231: "#ffffff", 232: "#080808", 244: "#808080", 255: "#eeeeee"} {
		if got := p[i].Hex(); got != want {
			t.Errorf("color %d = %s, want %s", i, got, want)
		}
	}
}

func TestPalette256Extra(t *testing.T) {
	th := fullTheme()
	th.Extra = nil
	base := th.Palette256()
	th.Extra = map[int]RGB{100: {1, 2, 3}, -1: {9, 9, 9}, 5: {9, 9, 9}, 256: {9, 9, 9}}
	got := th.Palette256()
	base[100] = RGB{1, 2, 3}
	if got != base {
		t.Fatal("only color 100 should change")
	}
}
