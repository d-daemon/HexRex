package preview

import (
	"context"
	"errors"
	"sync"
	"time"
)

const paintLimit = 500 * time.Millisecond // for one paint of one pane

// pane is another terminal pane. One goroutine at a time does all its writes,
// so a reset always comes after the paint before it.
type pane struct {
	target
	look lookupFunc

	mu      sync.Mutex
	working bool               // the goroutine is running
	next    [][]byte           // the newest paint that's waiting
	resets  []resetJob         // these go first
	cancel  context.CancelFunc // stops the paint in progress
	gone    bool               // never write to it again
	painted bool               // it may show preview colors
	unclean bool               // an abandoned write may have left half a code
	failed  bool               // the last paint didn't work
}

type resetJob struct {
	ctx  context.Context
	done chan struct{}
}

// paint replaces the waiting paint.
func (p *pane) paint(chunks [][]byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next = chunks
	p.start()
}

// reset drops the waiting paint, gives the one in progress a third of the
// time left, and then resets the colors. The channel closes when it's done.
func (p *pane) reset(ctx context.Context, grace time.Duration) <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next = nil
	if p.cancel != nil {
		time.AfterFunc(grace, p.cancel)
	}
	job := resetJob{ctx, make(chan struct{})}
	p.resets = append(p.resets, job)
	p.start()
	return job.done
}

// start makes sure the goroutine runs. The caller holds mu.
func (p *pane) start() {
	if !p.working {
		p.working = true
		go p.work()
	}
}

func (p *pane) work() {
	for {
		p.mu.Lock()
		switch {
		case len(p.resets) > 0:
			job := p.resets[0]
			p.resets = p.resets[1:]
			p.mu.Unlock()
			p.doReset(job.ctx)
			close(job.done)
		case p.next != nil:
			chunks := p.next
			p.next = nil
			ctx, cancel := context.WithTimeout(context.Background(), paintLimit)
			p.cancel = cancel
			p.mu.Unlock()
			p.doPaint(ctx, chunks)
			p.mu.Lock()
			p.cancel = nil
			p.mu.Unlock()
			cancel()
		default:
			p.working = false
			p.mu.Unlock()
			return
		}
	}
}

func (p *pane) doPaint(ctx context.Context, chunks [][]byte) {
	p.mu.Lock()
	gone, unclean := p.gone, p.unclean
	p.mu.Unlock()
	if gone {
		return
	}
	if unclean {
		chunks = append([][]byte{[]byte(terminator + resets)}, chunks...)
	}
	fd, err := p.open(p.look)
	if err == nil {
		p.mu.Lock()
		p.painted = true
		p.mu.Unlock()
		err = send(ctx, fd, chunks)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed = err != nil
	p.finish(fd >= 0, err)
}

func (p *pane) doReset(ctx context.Context) {
	p.mu.Lock()
	skip, b := p.gone || !p.painted, resets
	if p.unclean {
		b = terminator + resets
	}
	p.mu.Unlock()
	if skip {
		return
	}
	fd, err := p.open(p.look)
	if err == nil {
		err = send(ctx, fd, [][]byte{[]byte(b)})
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.painted = false
	}
	p.finish(fd >= 0, err)
}

// finish records how a write went. The caller holds mu.
func (p *pane) finish(opened bool, err error) {
	switch {
	case err == nil:
		p.unclean = false
	case opened && abandoned(err):
		p.unclean = true
	case opened || errors.Is(err, errGone):
		p.gone = true
	}
}

// left reports whether the pane may still show preview colors.
func (p *pane) left() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.painted && !p.gone
}

func (p *pane) skipped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gone || p.failed
}
