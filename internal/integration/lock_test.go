package integration

import (
	"testing"
	"time"
)

func TestKeyedMutexAllowsDifferentKeys(t *testing.T) {
	var locks keyedMutex

	unlock := locks.lock("gitlab:group/project#1")
	defer unlock()

	acquired := make(chan struct{})
	go func() {
		other := locks.lock("gitlab:group/project#2")
		close(acquired)
		other()
	}()

	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("locking a different key blocked, so webhooks can still queue behind unrelated work")
	}
}

func TestKeyedMutexSerialisesSameKey(t *testing.T) {
	var locks keyedMutex

	unlock := locks.lock("github:org/repo#7")

	acquired := make(chan struct{})
	go func() {
		same := locks.lock("github:org/repo#7")
		close(acquired)
		same()
	}()

	select {
	case <-acquired:
		t.Fatal("the same key was acquired twice at once")
	case <-time.After(50 * time.Millisecond):
	}

	unlock()

	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("the waiter did not acquire the key after release")
	}
}
