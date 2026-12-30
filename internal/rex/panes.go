package rex

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	terminalName   = "com.superlogical.terminal"
	lookupsAtATime = 4
)

var ttyName = regexp.MustCompile(`^ttys[0-9]+$`)

func (c *client) PanesInWindow(ctx context.Context, session, window string) ([]Pane, error) {
	if session == "" {
		var who struct {
			SessionID string `json:"session_id"`
		}
		if err := c.ask(ctx, &who, "whoami", "--json"); err != nil {
			return nil, err
		}
		if session = who.SessionID; session == "" {
			return nil, errors.New("Rex didn't say which session this is")
		}
	}
	var list struct {
		Blocks *[]struct {
			BlockID     string  `json:"block_id"`
			WindowID    string  `json:"window_id"`
			CreatorName string  `json:"creator_name"`
			Placement   *string `json:"placement"`
		} `json:"blocks"`
	}
	if err := c.ask(ctx, &list, "api", "call", "-s", session, "session.list_blocks"); err != nil {
		return nil, err
	}
	if list.Blocks == nil {
		return nil, errors.New("Rex's reply has no list of panes")
	}
	anyWindow := false
	for _, b := range *list.Blocks {
		anyWindow = anyWindow || b.WindowID != ""
		if window == "" && c.opts.OwnBlock != "" && b.BlockID == c.opts.OwnBlock {
			window = b.WindowID
		}
	}
	if window == "" {
		return nil, errors.New("couldn't tell which tab HexRex is in")
	}
	if len(*list.Blocks) > 0 && !anyWindow {
		return nil, errors.New("Rex didn't say which tab each pane is in")
	}
	var panes []Pane
	for _, b := range *list.Blocks {
		if b.CreatorName == terminalName && b.WindowID == window && b.BlockID != "" && b.BlockID != c.opts.OwnBlock &&
			(b.Placement == nil || *b.Placement == "placed") {
			panes = append(panes, Pane{BlockID: b.BlockID})
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, lookupsAtATime)
	for i := range panes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			c.findTTY(ctx, session, &panes[i])
		}()
	}
	wg.Wait()
	// If time ran out, the panes found so far are still good.
	if err := ctx.Err(); errors.Is(err, context.Canceled) {
		return nil, err
	}
	return panes, nil
}

// findTTY fills in the process and tty. It leaves TTY empty if it can't, so
// that the caller can count the pane as skipped.
func (c *client) findTTY(ctx context.Context, session string, p *Pane) {
	request, err := json.Marshal(struct {
		BlockID string   `json:"block_id"`
		Args    struct{} `json:"args"`
	}{BlockID: p.BlockID})
	if err != nil {
		return
	}
	var reply struct {
		Child *struct {
			PID int `json:"pid"`
		} `json:"child"`
	}
	if c.ask(ctx, &reply, "api", "call", "-s", session, terminalName+".process", string(request)) != nil || reply.Child == nil || reply.Child.PID <= 0 {
		return
	}
	p.ChildPID = reply.Child.PID
	r, err := run(ctx, c.opts.Timeout, c.opts.PSPath, "-o", "tty=", "-p", strconv.Itoa(p.ChildPID))
	if tty := strings.TrimSpace(string(r.stdout)); err == nil && r.code == 0 && ttyName.MatchString(tty) {
		p.TTY = "/dev/" + tty
	}
}
