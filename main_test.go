//go:build unix

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestGracefulShutdownDrainsProxyUploads(t *testing.T) {
	if os.Getenv("BAZEL_REMOTE_SHUTDOWN_TEST_CHILD") == "1" {
		os.Args = append(os.Args[:1], flag.Args()...)
		main()
		return
	}
	t.Run("drain", func(t *testing.T) { testProxyShutdown(t, shutdownDrain) })
	t.Run("interrupt stalled upload", func(t *testing.T) { testProxyShutdown(t, shutdownInterrupt) })
	t.Run("deadline with stalled upload", func(t *testing.T) { testProxyShutdown(t, shutdownUploadDeadline) })
	t.Run("deadline with stalled request", func(t *testing.T) { testProxyShutdown(t, shutdownRequestDeadline) })
	t.Run("disk only without deadline", func(t *testing.T) { testProxyShutdown(t, shutdownDiskOnly) })
}

type shutdownCase int

const (
	shutdownDrain shutdownCase = iota
	shutdownInterrupt
	shutdownUploadDeadline
	shutdownRequestDeadline
	shutdownDiskOnly
)

func testProxyShutdown(t *testing.T, mode shutdownCase) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const blob = "blob uploaded during shutdown"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(blob)))
	put := make(chan string, 1)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			put <- string(data)
			<-release
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer backend.Close()
	defer unblock()

	// Keep the socket path short for platforms with small sockaddr_un paths.
	dir, err := os.MkdirTemp("/tmp", "br-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "http")
	logPath := filepath.Join(dir, "server.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()

	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{
		"-test.run=^TestGracefulShutdownDrainsProxyUploads$", "--",
		"--dir", filepath.Join(dir, "cache"), "--max_size", "1", "--storage_mode", "uncompressed",
		"--http_address", "unix://" + socket, "--grpc_address", "none",
	}
	if mode != shutdownDiskOnly {
		args = append(args, "--http_proxy.url", backend.URL)
	}
	if mode == shutdownRequestDeadline || mode == shutdownUploadDeadline {
		args = append(args, "--shutdown_timeout", "3s")
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = []string{"BAZEL_REMOTE_SHUTDOWN_TEST_CHILD=1"}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "BAZEL_REMOTE_") {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()
	defer func() {
		cancel()
		<-done
		if t.Failed() {
			output, _ := os.ReadFile(logPath)
			t.Log(string(output))
		}
	}()

	conn := waitForHTTPListener(t, ctx, done, socket, true)
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
	// The interim response proves the handler started reading the body.
	if _, err := fmt.Fprintf(conn, "PUT /cas/%s HTTP/1.1\r\nHost: localhost\r\nContent-Length: %d\r\nExpect: 100-continue\r\nConnection: close\r\n\r\n", digest, len(blob)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	readHTTPStatus(t, reader, "HTTP/1.1 100 ")
	if line, err := reader.ReadString('\n'); err != nil || line != "\r\n" {
		t.Fatalf("interim response ending = %q, %v", line, err)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitForExit := func() {
		t.Helper()
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal("server did not exit after shutdown")
		}
	}
	expectForcedExit := func(message string) {
		t.Helper()
		waitForExit()
		var status *exec.ExitError
		output, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		if !errors.As(exitErr, &status) || status.ExitCode() != 1 || !strings.Contains(string(output), message) {
			t.Fatalf("exit = %v, want exit code 1 and log containing %q", exitErr, message)
		}
	}
	switch mode {
	case shutdownDiskOnly:
		waitForExit()
		if exitErr != nil {
			t.Fatalf("disk-only shutdown returned %v", exitErr)
		}
		return
	case shutdownRequestDeadline:
		expectForcedExit("Graceful shutdown exceeded 3s.")
		return
	}
	waitForHTTPListener(t, ctx, done, socket, false)
	if _, err := io.WriteString(conn, blob); err != nil {
		t.Fatal(err)
	}
	readHTTPStatus(t, reader, "HTTP/1.1 200 ")

	select {
	case got := <-put:
		if got != blob {
			t.Fatalf("uploaded blob = %q, want %q", got, blob)
		}
	case <-done:
		t.Fatal("server exited before forwarding the upload")
	case <-ctx.Done():
		t.Fatal("backend never received the upload")
	}
	switch mode {
	case shutdownInterrupt:
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		expectForcedExit("Received terminated during graceful shutdown.")
	case shutdownUploadDeadline:
		expectForcedExit("Graceful shutdown exceeded 3s.")
	case shutdownDrain:
		select {
		case <-done:
			t.Fatal("server exited before the backend responded")
		default:
		}
		unblock()
		waitForExit()
		if exitErr != nil {
			t.Fatalf("graceful shutdown returned %v", exitErr)
		}
	}
}

func readHTTPStatus(t *testing.T, r *bufio.Reader, want string) {
	t.Helper()
	if line, err := r.ReadString('\n'); err != nil || !strings.HasPrefix(line, want) {
		t.Fatalf("HTTP status = %q, %v, want prefix %q", line, err, want)
	}
}

func waitForHTTPListener(t *testing.T, ctx context.Context, done <-chan struct{}, socket string, wantOpen bool) net.Conn {
	t.Helper()
	var dialer net.Dialer
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		conn, err := dialer.DialContext(ctx, "unix", socket)
		if (err == nil) == wantOpen {
			return conn
		}
		if conn != nil {
			_ = conn.Close()
		}
		select {
		case <-done:
			t.Fatal("server exited while waiting for listener")
		case <-ctx.Done():
			t.Fatalf("listener did not reach open=%v", wantOpen)
		case <-ticker.C:
		}
	}
}
