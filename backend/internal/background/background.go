// Package background runs work that outlives the request that started it, such
// as the owner's alert email.
//
// On an ordinary server this is just a goroutine. On AWS Lambda it needs one
// more thing: Lambda freezes the whole process the moment a response is
// returned, so a half-sent email would hang there until the next visitor, or
// for ever. The Lambda entry point therefore calls Wait before it returns.
// Nothing else calls Wait, so everywhere else the customer is answered at once.
package background

import "sync"

var running sync.WaitGroup

// Go runs fn on its own goroutine and counts it.
func Go(fn func()) {
	running.Add(1)
	go func() {
		defer running.Done()
		fn()
	}()
}

// Wait returns when everything started with Go has finished. Each job carries
// its own deadline, so this cannot hang.
func Wait() { running.Wait() }
