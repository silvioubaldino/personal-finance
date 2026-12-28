//go:build acceptance

package world

import (
	"errors"
	"sync"

	"personal-finance/test/acceptance/harness"
)

type Request struct {
	Method string
	Path   string
	Body   any
}

func (w *World) ActAtOnce(requests []Request) ([]harness.Response, error) {
	var (
		ready, done sync.WaitGroup
		start       = make(chan struct{})
		identity    = w.identity()
		responses   = make([]harness.Response, len(requests))
		errs        = make([]error, len(requests))
	)
	for i, r := range requests {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			responses[i], errs[i] = w.client.Do(identity, r.Method, r.Path, r.Body)
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	w.last, w.asserted = nil, false
	for i := range responses {
		if !responses[i].OK() {
			w.last = &responses[i]
			break
		}
	}
	return responses, nil
}
