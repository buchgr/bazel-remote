package s3proxy

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buchgr/bazel-remote/v2/cache"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestObjectKey(t *testing.T) {
	testCases := []struct {
		prefix     string
		key        string
		kind       cache.EntryKind
		expectedV1 string
		expectedV2 string
	}{
		{"", "1234", cache.CAS, "cas/12/1234", "cas.v2/12/1234"},
		{"test", "1234", cache.CAS, "test/cas/12/1234", "test/cas.v2/12/1234"},
		{"foo/bar/grok", "1234", cache.CAS, "foo/bar/grok/cas/12/1234", "foo/bar/grok/cas.v2/12/1234"},
		{"", "1234", cache.AC, "ac/12/1234", "ac/12/1234"},
		{"", "1234", cache.RAW, "raw/12/1234", "raw/12/1234"},
		{"foo/bar", "1234", cache.AC, "foo/bar/ac/12/1234", "foo/bar/ac/12/1234"},
	}

	for _, tc := range testCases {
		result := objectKeyV2(tc.prefix, tc.key, tc.kind)
		if result != tc.expectedV2 {
			t.Errorf("objectKeyV2 did not match. (result: '%s' expected: '%s'",
				result, tc.expectedV2)
		}

		result = objectKeyV1(tc.prefix, tc.key, tc.kind)
		if result != tc.expectedV1 {
			t.Errorf("objectKeyV1 did not match. (result: '%s' expected: '%s'",
				result, tc.expectedV1)
		}
	}
}

func TestMaxConns(t *testing.T) {
	const maxConns = 2
	const requests = 20

	var active, peak atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		time.Sleep(20 * time.Millisecond) // Let concurrent requests overlap.
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", `"etag"`)
		_, _ = w.Write([]byte("data"))
	}))
	defer server.Close()

	logger := log.New(io.Discard, "", 0)
	proxy := New(strings.TrimPrefix(server.URL, "http://"), "bucket", minio.BucketLookupPath, "",
		credentials.NewStaticV4("id", "secret", ""), true, false, "us-east-1",
		DefaultMaxIdleConns, maxConns, "uncompressed", logger, logger, 0, 0)

	var wg sync.WaitGroup
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rc, _, err := proxy.Get(context.Background(), cache.CAS, strings.Repeat("a", 64), 4)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = rc.Close() }()
			if data, err := io.ReadAll(rc); err != nil || string(data) != "data" {
				t.Errorf("unexpected response: %q, %v", data, err)
			}
		}()
	}
	wg.Wait()

	if p := peak.Load(); p != maxConns {
		t.Errorf("expected a peak of %d concurrent S3 requests, got %d", maxConns, p)
	}
}

// newTimestampServer returns a fake S3 server, which counts timestamp updates.
func newTimestampServer(updates *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			updates.Add(1) // The first request of a timestamp update, end it here.
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", `"etag"`)
		_, _ = w.Write([]byte("data"))
	}))
}

func newTimestampProxy(server *httptest.Server, maxConns int) cache.Proxy {
	logger := log.New(io.Discard, "", 0)
	return New(strings.TrimPrefix(server.URL, "http://"), "bucket", minio.BucketLookupPath, "",
		credentials.NewStaticV4("id", "secret", ""), true, true, "us-east-1",
		DefaultMaxIdleConns, maxConns, "uncompressed", logger, logger, 0, 0)
}

// Without a connection limit, Get returns after the timestamp update.
func TestUpdateTimestampsWithoutMaxConns(t *testing.T) {
	var updates atomic.Int32
	server := newTimestampServer(&updates)
	defer server.Close()

	rc, _, err := newTimestampProxy(server, 0).Get(context.Background(), cache.CAS, strings.Repeat("a", 64), 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	if n := updates.Load(); n != 1 {
		t.Errorf("expected 1 timestamp update before Get returned, got %d", n)
	}
}

// With update_timestamps each download makes further S3 requests. They must not
// wait for the connection that is held by the download itself.
func TestMaxConnsWithUpdateTimestamps(t *testing.T) {
	const requests = 4

	var updates atomic.Int32
	server := newTimestampServer(&updates)
	defer server.Close()
	defer server.CloseClientConnections() // Don't hang on a deadlock.

	proxy := newTimestampProxy(server, 1)

	done := make(chan error, requests)
	for range requests {
		go func() {
			rc, _, err := proxy.Get(context.Background(), cache.CAS, strings.Repeat("a", 64), 4)
			if err == nil {
				_, err = io.ReadAll(rc)
				_ = rc.Close()
			}
			done <- err
		}()
	}

	timeout := time.After(10 * time.Second)
	for range requests {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-timeout:
			t.Fatal("downloads are deadlocked")
		}
	}

	for updates.Load() != requests {
		select {
		case <-timeout:
			t.Fatalf("expected %d timestamp updates, got %d", requests, updates.Load())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// A blob with a bad header must not keep its connection.
func TestMaxConnsWithBadBlobs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", `"etag"`)
		_, _ = w.Write(make([]byte, 1<<20)) // The size in the header is 0.
	}))
	defer server.Close()
	defer server.CloseClientConnections() // Don't hang on a leaked connection.

	logger := log.New(io.Discard, "", 0)
	proxy := New(strings.TrimPrefix(server.URL, "http://"), "bucket", minio.BucketLookupPath, "",
		credentials.NewStaticV4("id", "secret", ""), true, false, "us-east-1",
		DefaultMaxIdleConns, 1, "zstd", logger, logger, 0, 0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for range 3 {
		_, _, err := proxy.Get(ctx, cache.CAS, strings.Repeat("a", 64), 4)
		if err == nil {
			t.Fatal("expected an error for a bad blob")
		}
		if ctx.Err() != nil {
			t.Fatal("the connection was not released")
		}
	}
}
