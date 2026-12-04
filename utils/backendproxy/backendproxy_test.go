package backendproxy

import (
	"testing"
	"testing/synctest"
)

type blockedUploader struct {
	started chan string
	release chan struct{}
}

func (u blockedUploader) UploadFile(item UploadReq) {
	u.started <- item.Hash
	<-u.release
}

func TestDrainUploadsWaitsForQueuedAndInFlightUploads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := blockedUploader{started: make(chan string), release: make(chan struct{})}
		q := StartUploaders(u, 1, 1)
		if !q.TryEnqueue(UploadReq{Hash: "first"}) {
			t.Fatal("first upload was rejected")
		}
		if got := <-u.started; got != "first" {
			t.Fatalf("first upload = %q", got)
		}
		if !q.TryEnqueue(UploadReq{Hash: "second"}) {
			t.Fatal("second upload was rejected")
		}

		done := make(chan struct{})
		go func() {
			q.DrainUploads()
			close(done)
		}()
		assertStillDraining := func() {
			t.Helper()
			synctest.Wait()
			select {
			case <-done:
				t.Error("drain returned before upload completed")
			default:
			}
		}

		assertStillDraining()
		u.release <- struct{}{}
		if got := <-u.started; got != "second" {
			t.Fatalf("second upload = %q", got)
		}
		if q.TryEnqueue(UploadReq{Hash: "late"}) {
			t.Error("queue accepted an upload during shutdown")
		}
		assertStillDraining()
		u.release <- struct{}{}
		<-done
	})
}

func TestDisabledUploadQueueRejectsUploads(t *testing.T) {
	q := StartUploaders(blockedUploader{}, 0, 1)
	if q.TryEnqueue(UploadReq{}) {
		t.Error("disabled queue admitted an upload")
	}
	q.DrainUploads()
}
