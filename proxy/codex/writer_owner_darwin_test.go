package codex

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

func TestWriterOwnershipMixedProcesses(t *testing.T) {
	app := desktopIdentity{pid: 10, bundle: "/Applications/Codex.app"}
	processes := map[int]writerProcess{
		10: {1, app.bundle + "/Contents/MacOS/Codex"},
		11: {10, app.bundle + "/Contents/Frameworks/Helper"},
		12: {11, app.bundle + "/Contents/Resources/codex"},
		20: {1, app.bundle + "/Contents/Resources/codex"},
		30: {1, app.bundle + "/Contents/Resources/codex"},
		31: {33, "/tmp/codex"},
		32: {10, "/tmp/codex"},
	}
	for _, tc := range []struct {
		pid, server int
		want        string
	}{
		{12, 20, "desktop"}, {20, 20, "proxy"}, {30, 20, "other"}, {31, 20, "unknown"}, {32, 20, "unknown"},
		{12, 0, "unknown"}, {12, 12, "desktop"}, {20, 30, "other"}, {20, 0, "unknown"},
	} {
		if got := identifyWriter(tc.pid, tc.server, processes, app); got != tc.want {
			t.Errorf("owner=%d host=%d: got %s, want %s", tc.pid, tc.server, got, tc.want)
		}
	}
	f := parseWriterFiles([]byte("p12\x00\nf1\x00tREG\x00i101\x00n/a\x00\np20\x00\nf2\x00tREG\x00i102\x00n/b\x00\nf3\x00tIPv4\x00n127.0.0.1:4503->127.0.0.1:5001\x00\np30\x00\nf1\x00tREG\x00i102\x00n/b\x00\n"))
	if f.locks["/a"] != (writerLock{101, 12}) || f.locks["/b"].pid != 0 || f.peers["127.0.0.1:4503->127.0.0.1:5001"] != 20 {
		t.Fatalf("ambiguous file descriptor or invalid peer: %+v", f)
	}
}

func TestWriterSnapshotReadOnlyAndRefresh(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	for _, dir := range []string{"sessions", "thread-writer-locks"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	host := NewWriterHost(home, conn.LocalAddr(), conn.RemoteAddr())
	var rows []WriterTarget
	for _, id := range []string{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", "00000000-0000-0000-0000-000000000003", "00000000-0000-0000-0000-000000000004"} {
		path := filepath.Join(home, "sessions", "rollout-"+id+".jsonl")
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, WriterTarget{Thread: Thread{ID: id, Path: path, Status: ThreadStatus{Type: "notLoaded"}}, Host: host})
	}
	// The fixture alone takes locks. The observer uses F_GETLK exclusively.
	file, err := os.Create(writerPath(rows[0].Thread.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(writerPath(rows[1].Thread.ID), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file.Name(), writerPath(rows[2].Thread.ID)); err != nil {
		t.Fatal(err)
	}
	rows[3].Host.home = t.TempDir()
	check := func(want ...string) {
		t.Helper()
		if got := WriterOwners(context.Background(), rows); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	check("proxy", "none", "unknown", "unknown")
	if err := unix.Flock(int(file.Fd()), unix.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	check("none", "none", "unknown", "unknown")
	if err := os.Chmod(writerPath(rows[1].Thread.ID), 0); err != nil {
		t.Fatal(err)
	}
	check("none", "unknown", "unknown", "unknown")
}
