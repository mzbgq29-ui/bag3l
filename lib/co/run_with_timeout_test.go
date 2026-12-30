package co_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests run the program in a synctest bubble: sleep and the timeout of
// run_with_timeout take no real time.
func TestRunWithTimeout(t *testing.T) {
	// The function ends before the timeout. The timeout no longer applies after
	// that: main sleeps for longer than it.
	t.Run("completes_in_time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				co.run_with_timeout(func() {
					sleep(1)
					print("ran")
				}, 5 * time.SECOND)
				sleep(10)
				print("after")
			`, `
ran
after
`)
		})
	})

	// The timeout cancels the sleep of the function, which fails.
	t.Run("expires", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			btesting.RunErr(t, `
				import "co"
				import "time"
				co.run_with_timeout(func() {
					sleep(10)
				}, time.SECOND)
			`, context.DeadlineExceeded)
			require.Equal(t, time.Second, time.Since(start))
		})
	})

	// A non-positive limit is already expired when the function starts. A
	// nonblocking callback still runs to completion, but must not report success.
	for _, tc := range []struct{ name, limit string }{
		{"zero", "0 * time.NANOSECOND"},
		{"negative", "-time.NANOSECOND"},
	} {
		t.Run("nonblocking_"+tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				btesting.RunErr(t, `
					import "co"
					import "time"
					co.run_with_timeout(func() {
						var i = 0
						while i < 10 { i = i + 1 }
					}, `+tc.limit+`)
				`, context.DeadlineExceeded)
			})
		})
	}

	// The callback can catch a wait's timeout and finish normally. The wrapper
	// still reports the expired deadline as error.Timeout, and restores the
	// caller's context before its catch clause runs.
	t.Run("caught_timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			btesting.RunO(t, `
				import "co"
				import "time"
				try {
					co.run_with_timeout(func() {
						try { sleep(10) } catch e of error.Timeout {
							print("callback caught timeout")
						}
						print("callback finished")
					}, time.SECOND)
				} catch e of error.Timeout {
					print("caller caught", e.message)
				}
				sleep(2)
				print("after")
			`, `
callback caught timeout
callback finished
caller caught context deadline exceeded
after
`)
			require.Equal(t, 3*time.Second, time.Since(start))
		})
	})

	// An error from the callback takes precedence over an expired deadline.
	t.Run("callback_error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				var OwnError = error.new("own error")
				try {
					co.run_with_timeout(func() {
						defer print("deferred")
						throw OwnError("boom")
					}, 0 * time.NANOSECOND)
				} catch e of OwnError {
					print("caught", e.message)
				}
			`, `
deferred
caught own error: boom
`)
		})
	})

	// nil is not rejected as an argument: calling it is what fails. The error is a
	// fault, which a try does not catch, so the program ends with it.
	t.Run("nil", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunErr(t, `
				import "co"
				import "time"
				try {
					co.run_with_timeout(nil, time.SECOND)
				} catch e {
					print("caught")
				}
			`, vm.ErrCannotCallNil)
		})
	})

	// What VM.Call can call is accepted, an iterator included: it is called once.
	t.Run("iterator", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				func gen() {
					print("gen ran")
					yield 1
					print("not reached")
				}
				co.run_with_timeout(gen(), time.SECOND)
				print("after")
			`, `
gen ran
after
`)
		})
	})
}
