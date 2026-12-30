package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/theme"
)

func TestOpeningChangesNothing(t *testing.T) {
	h := newHarness(t)
	h.screen()
	h.keys("up", "home", "?", "esc")
	h.want("calls", h.fake.calls(), "")
	h.keys("down", "down", "end", "end", "down")
	h.want("one call per new highlight", h.fake.calls(), "show aurora-day, show birch, show cinder")
}

func TestTabChangePreviews(t *testing.T) {
	h := newHarness(t)
	h.keys("tab")
	h.want("calls", h.fake.calls(), "show long")
}

func TestCompare(t *testing.T) {
	h := newHarness(t)
	h.keys("down", "c")
	h.want("c restores", h.fake.calls(), "show aurora-day, restore")
	h.sees("Original colors")
	h.sees("Aurora Day")
	h.keys("c")
	h.want("c again shows", h.fake.calls(), "show aurora-day, restore, show aurora-day")
	if strings.Contains(plain(h.screen()), "Original colors") {
		t.Error("still says Original colors")
	}
	h.keys("c", "down")
	h.want("moving leaves compare", h.fake.calls(), "show aurora-day, restore, show aurora-day, restore, show birch")
}

func TestCompareWithASlowRestore(t *testing.T) {
	h := newHarness(t)
	h.keys("down")
	h.fake.hold = make(chan struct{})
	_, slow := h.Update(press("c"))
	done := make(chan tea.Msg)
	go func() { done <- slow() }()
	h.keys("down", "down", "up")
	h.want("nothing shows during a restore", h.fake.calls(), "show aurora-day")
	close(h.fake.hold)
	h.send(<-done)
	h.want("then the last choice", h.fake.calls(), "show aurora-day, restore, show birch")

	// c twice during a restore ends on the original colors.
	h.fake.hold = make(chan struct{})
	_, slow = h.Update(press("c"))
	go func() { done <- slow() }()
	h.keys("c", "c")
	close(h.fake.hold)
	h.send(<-done)
	h.want("c three times", h.fake.calls(), "show aurora-day, restore, show birch, restore")
}

func TestNothingShowsAfterQuitting(t *testing.T) {
	h := newHarness(t)
	h.keys("down")
	stop := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-stop:
				return
			default:
				h.gate.Show(testThemes()[0])
			}
		}
	}()
	time.Sleep(5 * time.Millisecond)
	h.gate.close(context.Background())
	calls := h.fake.calls()
	time.Sleep(5 * time.Millisecond)
	close(stop)
	<-finished
	if h.fake.calls() != calls || !strings.HasSuffix(calls, "restore") {
		t.Error("something was shown after the restore")
	}
	h.keys("down")
	h.want("keys do nothing", h.fake.calls(), calls)
}

// stuckShow never returns from Show until block is closed.
type stuckShow struct {
	*fakePreview
	block chan struct{}
}

func (s stuckShow) Show(theme.Theme) { <-s.block }

func TestQuitGateDoesNotWaitForever(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	g := &gate{p: stuckShow{&fakePreview{}, block}}
	go g.Show(testThemes()[0])
	time.Sleep(10 * time.Millisecond)
	begin := time.Now()
	g.close(context.Background())
	g.close(context.Background())
	if d := time.Since(begin); d > 200*time.Millisecond {
		t.Errorf("closing took %v", d)
	}
}

func TestSkippedPanes(t *testing.T) {
	h := newHarness(t)
	h.fake.skipped = 2
	h.keys("down")
	old := h.seq
	h.keys("down")
	h.send(skippedMsg{old})
	if h.note != "" {
		t.Error("a note for an older move")
	}
	h.send(skippedMsg{h.seq})
	h.sees("2 panes couldn't be previewed")
	h.keys("down")
	h.send(skippedMsg{h.seq})
	if h.note != "" {
		t.Error("the same note twice")
	}
	h.fake.skipped = 1
	h.send(skippedMsg{h.seq})
	h.sees("1 pane couldn't be previewed")
}

func TestFailedRestoreIsShown(t *testing.T) {
	h := newHarness(t)
	h.fake.err = errors.New("1 pane still shows preview colors")
	h.keys("down", "c")
	h.sees("1 pane still shows preview colors")
}
