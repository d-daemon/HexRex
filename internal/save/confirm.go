package save

import (
	"context"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	confirmLimit = 4 * time.Second
	readEvery    = 200 * time.Millisecond
)

// Status is how a step ended.
type Status int

const (
	Done       Status = iota // every slot holds what it should
	NeedsStep                // one more key press will finish it
	Failed                   // it didn't work
	Unverified               // Rex's settings couldn't be read
)

// Result says how a step ended. Next is the follow-up or put-back step, if
// there is one.
type Result struct {
	Status Status
	After  Slots
	Next   *Request
}

// Confirm watches Rex's settings until the step has worked, or for up to 4
// seconds, or until ctx ends. Nothing else shows whether a step worked.
func Confirm(ctx context.Context, c rex.Client, r Request) (Result, error) {
	if c == nil {
		return Result{Status: Unverified}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, confirmLimit)
	defer cancel()
	var last Result
	for first := true; ; first = false {
		s := Read(ctx, c)
		if ctx.Err() != nil && !first {
			return last, nil // this reading was cut short, so use the one before
		}
		var final bool
		if last, final = judge(r, s); final {
			return last, nil
		}
		select {
		case <-ctx.Done():
			return last, nil
		case <-time.After(readEvery):
		}
	}
}

// judge compares Rex's state with what the step should lead to. It's final
// when waiting longer can't improve it.
func judge(r Request, s State) (res Result, final bool) {
	res.After = s.slots()
	unread := false
	check := func(now, before string, want *theme.Theme) bool {
		if want == nil {
			if before == "" || now == before {
				return true
			}
			unread = unread || now == ""
			return false
		}
		if now == "" || !s.ThemesKnown {
			unread = true
			return false
		}
		return s.holds(now, *want)
	}
	light, dark := check(s.Light, r.Before.Light, r.WantLight), check(s.Dark, r.Before.Dark, r.WantDark)
	if light && dark {
		// The Color Scheme comes last, so give it time. If it never changes, the
		// save still worked, and the screen says that the theme isn't showing.
		return res, r.Scheme == "" || s.Scheme == "" || s.Scheme == r.Scheme
	}
	if unread {
		res.Status = Unverified
		return res, false
	}
	if !r.PutsBack() && !r.second {
		next := Request{BlockID: r.BlockID, Before: r.Before, Light: r.Before.Light, Dark: r.Before.Dark,
			WantLight: r.WantLight, WantDark: r.WantDark, Scheme: r.Scheme, OldScheme: r.OldScheme, second: true}
		have := true
		for _, slot := range []struct {
			want *theme.Theme
			id   *string
		}{{r.WantLight, &next.Light}, {r.WantDark, &next.Dark}} {
			if slot.want != nil {
				id, _ := s.nearest(*slot.want)
				*slot.id, have = id, have && id != ""
			}
		}
		if have {
			res.Status, res.Next = NeedsStep, &next
			othersFine := (r.WantLight != nil || light) && (r.WantDark != nil || dark)
			return res, r.twoSteps && othersFine
		}
	}
	res.Status = Failed
	if moved(r.Before.Light, s.Light) || moved(r.Before.Dark, s.Dark) {
		res.Next = r.putBack()
	}
	return res, false
}

func moved(before, now string) bool { return before != "" && now != before }
