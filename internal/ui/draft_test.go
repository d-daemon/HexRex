package ui

import (
	"os"
	"testing"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/mine"
)

func reopened(t *testing.T, x *harness) *mine.Library {
	t.Helper()
	l, err := mine.Open(x.st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestDrafts(t *testing.T) {
	x := newMaker(t)
	x.keys("down", "e", "down", "tab", "c", "c", "esc")
	if n := len(reopened(t, x.harness).List()); n != 0 || x.overlay != nil {
		t.Errorf("changing nothing left %d drafts", n)
	}

	x.keys("e", "]")
	if len(reopened(t, x.harness).List()) != 0 {
		t.Error("written before the delay")
	}
	x.tick() // as if HexRex was killed right after this
	list := reopened(t, x.harness).List()
	if len(list) != 1 || !list[0].Draft || list[0].Palette != x.ed().s.palette {
		t.Fatalf("%+v", list)
	}
	x.keys("u").tick()
	if n := len(reopened(t, x.harness).List()); n != 0 {
		t.Errorf("undoing everything left %d drafts", n)
	}

	x.keys("]", "]", "esc").sees("Kept as a draft in Mine.")
	want := reopened(t, x.harness).List()[0].Palette
	x.keys("n").sees("Continue Aurora Day copy (draft)")
	x.keys("enter")
	if x.ed().s.palette != want || x.ed().entry.BasedOn != "Aurora Day" {
		t.Error("continuing gave something else")
	}
	x.keys("]", "[", "esc") // back to how the draft was
	if len(reopened(t, x.harness).List()) != 1 {
		t.Error("the draft is gone")
	}
}

func TestDraftOfASavedTheme(t *testing.T) {
	x := newMaker(t)
	e := mine.Entry{ID: mine.NewID(), Name: "Mine", Palette: startPalette(), AutoFill: true}
	if err := x.deps.Mine.Save(e); err != nil {
		t.Fatal(err)
	}
	x.run(x.edit(e.Theme()))
	x.keys("]").tick()
	if got, _ := x.deps.Mine.Get(e.ID); !got.Draft {
		t.Error("no draft")
	}
	x.keys("esc")
	x.run(x.edit(e.Theme()))
	x.ed().s.set(builder.Background, startPalette().Colors[builder.Background])
	x.run(x.ed().changed())
	x.tick()
	if got, _ := x.deps.Mine.Get(e.ID); got.Draft || got.Palette != e.Palette {
		t.Error("the same as the saved version needs no draft")
	}
}

func TestDraftProblemIsShown(t *testing.T) {
	x := newMaker(t)
	x.keys("down", "e")
	if err := os.WriteFile(x.st.Dir()+"/mine", nil, 0o600); err != nil { // in the way of the folder
		t.Fatal(err)
	}
	x.keys("]").tick().sees("Couldn't keep the draft")
	x.keys("s", "enter").sees("Couldn't save it")
}
