package testenv_test

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// fake is a testing.TB that records failures instead of failing the test.
type fake struct {
	testing.TB
	mu     sync.Mutex
	failed bool
	log    strings.Builder
}

func (f *fake) Helper() {}

func (f *fake) Errorf(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed = true
	fmt.Fprintf(&f.log, format+"\n", args...)
}

func (f *fake) Error(args ...any) { f.Errorf("%s", fmt.Sprint(args...)) }

func (f *fake) Fatalf(format string, args ...any) {
	f.Errorf(format, args...)
	runtime.Goexit()
}

func (f *fake) Fatal(args ...any) { f.Fatalf("%s", fmt.Sprint(args...)) }

func (f *fake) Failed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.failed
}

// run calls fn with a fake in a goroutine of its own, so a Fatal ends only fn.
func run(t *testing.T, fn func(tb testing.TB)) *fake {
	f := &fake{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(f)
	}()
	<-done
	return f
}
