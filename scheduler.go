package main

import (
	"container/list"
	"fmt"
	"math/rand/v2"
	"sync"
)

type execution struct {
	*program
	mu             sync.Mutex
	active, parked int
	failure        any
	stop           chan struct{}
	finished       chan struct{}
}

func (p *program) run(name string, args []val) val {
	e := &execution{program: p, active: 1, stop: make(chan struct{}), finished: make(chan struct{})}
	result := e.invokeRoot(name, args)
	<-e.finished
	if e.failure != nil {
		panic(e.failure)
	}
	return result
}

func (e *execution) invokeRoot(name string, args []val) (result val) {
	defer func() {
		failure := recover()
		e.mu.Lock()
		defer e.mu.Unlock()
		if failure != nil {
			e.cancel(failure)
		}
		e.active--
		if e.active == 0 {
			close(e.finished)
		} else {
			e.checkProgress()
		}
	}()
	return (&task{execution: e}).run(name, args)
}

func (e *execution) launch(name string, args []val) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failure != nil {
		panic(e.failure)
	}
	e.active++
	go e.invokeRoot(name, args)
}

func (e *execution) cancel(failure any) {
	if e.failure == nil {
		e.failure = failure
		close(e.stop)
	}
}

func (e *execution) checkProgress() {
	if e.parked == e.active {
		e.cancel(fmt.Errorf("deadlock: all %d coroutines are blocked", e.active))
	}
}

func (e *execution) poll() {
	select {
	case <-e.stop:
		panic(e.failure)
	default:
	}
}

type channel struct {
	buffer             chan val
	senders, receivers list.List
	closed             bool
}

func newChannel(capacity uint64) *channel {
	if int(capacity) < 0 {
		panic("negative channel capacity")
	}
	return &channel{buffer: make(chan val, int(capacity))}
}

type transfer struct {
	ch    *channel
	send  bool
	value val
}
type delivery struct {
	index  int
	value  val
	closed bool
}
type pending struct {
	choice *choice
	index  int
	value  val
	queue  *list.List
	node   *list.Element
}
type choice struct {
	registrations []pending
	ready         chan delivery
}

func (e *execution) wake(p *pending, x val, closed bool) {
	for _, r := range p.choice.registrations {
		r.queue.Remove(r.node)
	}
	e.parked--
	p.choice.ready <- delivery{index: p.index, value: x, closed: closed}
}

func (t transfer) ready() bool {
	if t.ch.closed {
		return true
	}
	if t.send {
		return t.ch.receivers.Len() > 0 || len(t.ch.buffer) < cap(t.ch.buffer)
	}
	return t.ch.senders.Len() > 0 || len(t.ch.buffer) > 0
}

func (e *execution) commit(t transfer, index int) delivery {
	q := t.ch
	d := delivery{index: index}
	if t.send {
		if q.closed {
			panic("send on closed channel")
		}
		if next := q.receivers.Front(); next != nil {
			e.wake(next.Value.(*pending), t.value, false)
		} else {
			q.buffer <- t.value
		}
		return d
	}
	if len(q.buffer) > 0 {
		d.value = <-q.buffer
		if next := q.senders.Front(); next != nil {
			sender := next.Value.(*pending)
			q.buffer <- sender.value
			e.wake(sender, val{}, false)
		}
	} else if next := q.senders.Front(); next != nil {
		sender := next.Value.(*pending)
		d.value = sender.value
		e.wake(sender, val{}, false)
	} else {
		d.closed = true
	}
	return d
}

func (e *execution) register(arms []transfer, nonblocking bool) (delivery, *choice) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failure != nil {
		panic(e.failure)
	}
	selected, count := -1, 0
	for i, t := range arms {
		if t.ready() {
			count++
			if count == 1 || rand.IntN(count) == 0 {
				selected = i
			}
		}
	}
	if selected >= 0 {
		return e.commit(arms[selected], selected), nil
	}
	if nonblocking {
		return delivery{index: -1}, nil
	}
	wait := &choice{registrations: make([]pending, len(arms)), ready: make(chan delivery, 1)}
	for i, t := range arms {
		q := &t.ch.receivers
		if t.send {
			q = &t.ch.senders
		}
		r := &wait.registrations[i]
		r.choice, r.index, r.value, r.queue = wait, i, t.value, q
		r.node = q.PushBack(r)
	}
	e.parked++
	e.checkProgress()
	return delivery{}, wait
}

func (e *execution) communicate(arms []transfer, nonblocking bool) delivery {
	result, wait := e.register(arms, nonblocking)
	if wait != nil {
		select {
		case result = <-wait.ready:
		case <-e.stop:
			panic(e.failure)
		}
	}
	if result.closed && arms[result.index].send {
		panic("send on closed channel")
	}
	return result
}

func (e *execution) closeChannel(q *channel) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if q.closed {
		panic("close of closed channel")
	}
	q.closed = true
	for _, queue := range []*list.List{&q.receivers, &q.senders} {
		for queue.Len() > 0 {
			e.wake(queue.Front().Value.(*pending), val{}, true)
		}
	}
}
func (d delivery) mustReceive() val {
	if d.closed {
		panic("receive on closed channel")
	}
	return d.value
}
func (d delivery) optional() val {
	if d.closed || d.index < 0 {
		return val{}
	}
	return some(d.value)
}
