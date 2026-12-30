package rex

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const terminal = "com.superlogical.terminal"

func block(id, window, creator, placement string) string {
	return fmt.Sprintf(`{"block_id":%q,"window_id":%q,"creator_name":%q,"placement":%q,"flavor":"x","label":null,"new":{"a":[1]}}`, id, window, creator, placement)
}

func (f *fakes) blocks(session string, blocks ...string) {
	f.on(reply{Out: `{"blocks":[` + strings.Join(blocks, ",") + `],"other":1}`}, "rex", "api", "call", "-s", session, "session.list_blocks")
}

func (f *fakes) process(session, id string, r reply) {
	f.on(r, "rex", "api", "call", "-s", session, terminal+".process", `{"block_id":"`+id+`","args":{}}`)
}

func (f *fakes) pane(session, id string, pid int, tty string) {
	f.process(session, id, reply{Out: fmt.Sprintf(`{"child":{"pid":%d}}`, pid)})
	f.on(reply{Out: tty + " \n"}, "ps", "-o", "tty=", "-p", fmt.Sprint(pid))
}

func TestPanesInWindow(t *testing.T) {
	f := newFakes(t)
	f.opts.OwnBlock = "block:own"
	f.blocks("s1",
		block("block:own", "w1", terminal, "placed"), block("block:b", "w1", terminal, "placed"), block("block:other", "w2", terminal, "placed"),
		block("block:gone", "w1", terminal, "detached"), block("block:web", "w1", "com.example.web", "placed"),
		`{"block_id":"block:a","window_id":"w1","creator_name":"`+terminal+`"}`)
	f.pane("s1", "block:a", 11, "ttys001")
	f.pane("s1", "block:b", 12, "ttys012")
	want := []Pane{{"block:b", "/dev/ttys012", 12}, {"block:a", "/dev/ttys001", 11}}
	got, err := f.client().PanesInWindow(bg(t), "s1", "w1")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}

	f.on(reply{Out: `{"session_id":"s1"}`}, "rex", "whoami", "--json")
	got, err = f.client().PanesInWindow(bg(t), "", "")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("with defaults: %+v, %v", got, err)
	}
}

func TestPanesErrors(t *testing.T) {
	good := block("block:a", "w1", terminal, "placed")
	for name, tc := range map[string]struct {
		window string
		r      reply
	}{
		"own block not listed": {"", reply{Out: `{"blocks":[` + good + `]}`}},
		"no window IDs":        {"w1", reply{Out: `{"blocks":[{"block_id":"block:a","creator_name":"` + terminal + `"}]}`}},
		"not JSON":             {"w1", reply{Out: `hello`}},
		"no block list":        {"w1", reply{Out: `{}`}},
		"failed":               {"w1", reply{Err: "no such session", Code: 1}},
	} {
		f := newFakes(t)
		f.opts.OwnBlock = "block:own"
		f.on(tc.r, "rex", "api", "call", "-s", "s1", "session.list_blocks")
		if got, err := f.client().PanesInWindow(bg(t), "s1", tc.window); err == nil || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	f := newFakes(t)
	f.on(reply{Out: `{}`}, "rex", "whoami", "--json")
	if _, err := f.client().PanesInWindow(bg(t), "", "w1"); err == nil {
		t.Error("no session: no error")
	}
}

func TestOneBadPaneDoesNotHideTheOthers(t *testing.T) {
	f := newFakes(t)
	names := []string{"null", "none", "failed", "question", "path", "zero", "nops", "good"}
	var blocks []string
	for _, n := range names {
		blocks = append(blocks, block("block:"+n, "w", terminal, "placed"))
	}
	f.blocks("s", blocks...)
	f.process("s", "block:null", reply{Out: `{"child":null}`})
	f.process("s", "block:none", reply{Out: `{}`})
	f.process("s", "block:failed", reply{Code: 1, Err: "gone"})
	f.pane("s", "block:question", 21, "??")
	f.pane("s", "block:path", 22, "../../etc/passwd")
	f.process("s", "block:zero", reply{Out: `{"child":{"pid":0}}`})
	f.process("s", "block:nops", reply{Out: `{"child":{"pid":23}}`})
	f.pane("s", "block:good", 24, "ttys009")
	got, err := f.client().PanesInWindow(bg(t), "s", "w")
	if err != nil || len(got) != len(names) {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, p := range got {
		want := ""
		if names[i] == "good" {
			want = "/dev/ttys009"
		}
		if p.BlockID != "block:"+names[i] || p.TTY != want {
			t.Errorf("pane %d: %+v", i, p)
		}
	}
}

func TestPanesAreLookedUpTogether(t *testing.T) {
	f := newFakes(t)
	elapsed := func(n int) time.Duration {
		var blocks []string
		for i := range n {
			id := fmt.Sprintf("block:%d", i)
			blocks = append(blocks, block(id, "w", terminal, "placed"))
			f.pane("s", id, 100+i, "ttys001")
			f.process("s", id, reply{Out: fmt.Sprintf(`{"child":{"pid":%d}}`, 100+i), Delay: 200 * time.Millisecond})
		}
		f.blocks("s", blocks...)
		start := time.Now()
		if got, err := f.client().PanesInWindow(bg(t), "s", "w"); err != nil || len(got) != n {
			t.Fatal(got, err)
		}
		return time.Since(start)
	}
	// One at a time, eight lookups would take at least 1.6 seconds.
	if d := elapsed(8); d > 1400*time.Millisecond {
		t.Errorf("eight panes took %v", d)
	}
}

func TestAHangingPaneDoesNotHideTheOthers(t *testing.T) {
	f := newFakes(t)
	f.blocks("s", block("block:hangs", "w", terminal, "placed"), block("block:good", "w", terminal, "placed"))
	f.process("s", "block:hangs", reply{Out: `{"child":{"pid":5}}`, Delay: 10 * time.Second})
	f.pane("s", "block:good", 24, "ttys009")
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	got, err := f.client().PanesInWindow(ctx, "s", "w")
	want := []Pane{{BlockID: "block:hangs"}, {"block:good", "/dev/ttys009", 24}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
}
