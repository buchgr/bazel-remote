package backendproxy

import (
	"io"
	"sync"

	"github.com/buchgr/bazel-remote/v2/cache"
)

type UploadReq struct {
	Hash        string
	LogicalSize int64
	SizeOnDisk  int64
	Kind        cache.EntryKind
	Rc          io.ReadCloser
}

type Uploader interface {
	UploadFile(item UploadReq)
}

// Drainer is implemented by proxy backends with asynchronous uploads.
type Drainer interface {
	DrainUploads()
}

// UploadQueue runs a bounded queue of asynchronous backend uploads.
type UploadQueue struct {
	mu      sync.Mutex
	pending chan UploadReq
	workers sync.WaitGroup
}

func StartUploaders(u Uploader, numUploaders int, maxQueuedUploads int) *UploadQueue {
	if maxQueuedUploads <= 0 || numUploaders <= 0 {
		return nil
	}

	q := &UploadQueue{pending: make(chan UploadReq, maxQueuedUploads)}
	q.workers.Add(numUploaders)
	for i := 0; i < numUploaders; i++ {
		go func(pending <-chan UploadReq) {
			defer q.workers.Done()
			for item := range pending {
				u.UploadFile(item)
			}
		}(q.pending)
	}
	return q
}

// TryEnqueue admits an upload without waiting for queue space. The caller
// retains ownership of the reader if the upload is rejected.
func (q *UploadQueue) TryEnqueue(item UploadReq) bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	select {
	case q.pending <- item:
		return true
	default:
		return false
	}
}

// DrainUploads closes the queue to new work and waits for all admitted work
// to finish. It is safe to call concurrently with TryEnqueue.
func (q *UploadQueue) DrainUploads() {
	if q == nil {
		return
	}
	q.mu.Lock()
	if q.pending != nil {
		close(q.pending)
		q.pending = nil
	}
	q.mu.Unlock()
	q.workers.Wait()
}
