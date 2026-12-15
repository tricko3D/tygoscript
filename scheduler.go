package main

import (
	"container/list"
	"fmt"
	"math/rand/v2"
	"sync"
)

type sharedScheduler struct {
	mu    sync.Mutex
	roots map[*execution]struct{}
}

type execution struct {
	*program
	shared         *sharedScheduler
	waiters        map[*choice]struct{}
	mu             sync.Mutex
	active, parked int
	failure        any
	stop           chan struct{}
	finished       chan struct{}
}

func (e *execution) lock() *sync.Mutex {
	mu := &e.mu
	if e.shared != nil {
		mu = &e.shared.mu
	}
	mu.Lock()
	return mu
}

func (p *program) run(name string, args []val) val { return p.invoke(name, args, nil) }
func (p *program) begin(shared *sharedScheduler) *execution {
	e := &execution{program: p, shared: shared, active: 1, stop: make(chan struct{}), finished: make(chan struct{})}
	if shared != nil {
		defer e.lock().Unlock()
		if shared.roots == nil {
			shared.roots = map[*execution]struct{}{}
		}
		shared.roots[e] = struct{}{}
		e.waiters = make(map[*choice]struct{})
	}
	return e
}
func (p *program) invoke(name string, args []val, shared *sharedScheduler) val {
	e := p.begin(shared)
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
		defer e.lock().Unlock()
		if failure != nil {
			e.cancel(failure)
		}
		e.active--
		if e.active == 0 {
			if e.shared != nil {
				delete(e.shared.roots, e)
			}
			close(e.finished)
		}
		e.checkProgress()
	}()
	return (&task{execution: e}).run(name, args)
}

func (e *execution) launch(name string, args []val) {
	defer e.lock().Unlock()
	if e.failure != nil {
		panic(e.failure)
	}
	e.active++
	go e.invokeRoot(name, args)
}

func (e *execution) cancel(failure any) {
	if e.failure == nil {
		e.failure = failure
		for wait := range e.waiters {
			e.withdraw(wait)
		}
		close(e.stop)
	}
}

func (e *execution) checkProgress() {
	if e.active != e.parked {
		return
	}
	if e.shared == nil {
		if e.active > 0 {
			e.cancel(fmt.Errorf("deadlock: all %d coroutines are blocked", e.active))
		}
		return
	}
	total := 0
	for other := range e.shared.roots {
		if other.active != other.parked {
			return
		}
		total += other.active
	}
	for other := range e.shared.roots {
		other.cancel(fmt.Errorf("deadlock: all %d coroutines in shared calls are blocked", total))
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
	owner         *execution
	registrations []pending
	ready         chan delivery
}

func (e *execution) withdraw(c *choice) {
	if c.registrations == nil {
		return
	}
	for _, r := range c.registrations {
		r.queue.Remove(r.node)
	}
	c.registrations = nil
	delete(e.waiters, c)
	e.parked--
}
func (e *execution) wake(p *pending, x val, closed bool) {
	p.choice.owner.withdraw(p.choice)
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
	defer e.lock().Unlock()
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
	wait := &choice{owner: e, registrations: make([]pending, len(arms)), ready: make(chan delivery, 1)}
	order := []int{0}
	if len(arms) > 1 {
		order = rand.Perm(len(arms))
	}
	for _, i := range order {
		t := arms[i]
		q := &t.ch.receivers
		if t.send {
			q = &t.ch.senders
		}
		r := &wait.registrations[i]
		r.choice, r.index, r.value, r.queue = wait, i, t.value, q
		r.node = q.PushBack(r)
	}
	if e.shared != nil {
		e.waiters[wait] = struct{}{}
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
			mu := e.lock()
			e.withdraw(wait)
			mu.Unlock()
			panic(e.failure)
		}
	}
	if result.closed && arms[result.index].send {
		panic("send on closed channel")
	}
	return result
}

func (e *execution) closeChannel(q *channel) {
	defer e.lock().Unlock()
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
