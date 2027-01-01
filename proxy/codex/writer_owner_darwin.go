package codex

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type writerLock struct {
	inode uint64
	pid   int
}

// F_GETLK is an inquiry. In particular, it never takes even a temporary lock
// on a free conversation. Darwin reports -1 for flock, so a single matching
// open descriptor is required in addition to the kernel's lock result.
func inspectWriter(path string) (writerLock, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return writerLock{}, nil
		}
		return writerLock{}, err
	}
	defer unix.Close(fd)
	var info unix.Stat_t
	if err := unix.Fstat(fd, &info); err != nil {
		return writerLock{}, err
	}
	if info.Mode&unix.S_IFMT != unix.S_IFREG || info.Nlink != 1 || int(info.Uid) != os.Getuid() {
		return writerLock{}, unix.EINVAL
	}
	lock := unix.Flock_t{Type: unix.F_WRLCK}
	if err := unix.FcntlFlock(uintptr(fd), unix.F_GETLK, &lock); err != nil {
		return writerLock{}, err
	}
	switch lock.Type {
	case unix.F_UNLCK:
		return writerLock{inode: info.Ino}, nil
	case unix.F_WRLCK:
		if lock.Pid != 0 {
			return writerLock{inode: info.Ino, pid: int(lock.Pid)}, nil
		}
	}
	return writerLock{}, unix.EINVAL
}

type writerFiles struct {
	locks map[string]writerLock
	peers map[string]int
}

// lsof emits NUL-terminated fields. Only the supplied lock paths and the
// connected loopback sockets are requested. A duplicate descriptor is
// ambiguous even when it belongs to the same process.
func parseWriterFiles(data []byte) writerFiles {
	files := writerFiles{locks: map[string]writerLock{}, peers: map[string]int{}}
	var pid int
	var inode uint64
	var kind string
	for _, field := range bytes.Split(data, []byte{0}) {
		field = bytes.TrimPrefix(field, []byte("\n"))
		if len(field) < 2 {
			continue
		}
		value := string(field[1:])
		switch field[0] {
		case 'p':
			pid, _ = strconv.Atoi(value)
		case 'f':
			inode, kind = 0, ""
		case 'i':
			inode, _ = strconv.ParseUint(value, 10, 64)
		case 't':
			kind = value
		case 'n':
			if kind == "REG" {
				if _, dup := files.locks[value]; dup {
					files.locks[value] = writerLock{}
				} else {
					files.locks[value] = writerLock{inode, pid}
				}
			} else if kind == "IPv4" || kind == "IPv6" {
				if _, dup := files.peers[value]; dup {
					files.peers[value] = 0
				} else {
					files.peers[value] = pid
				}
			}
		}
	}
	return files
}

func writerCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil && stderr.Len() != 0 {
		return nil, unix.EACCES
	}
	return out, err
}

type writerProcess struct {
	parent     int
	executable string
}

// Read only the candidate processes and their parents. Do not request argv.
func writerProcesses(ctx context.Context, ids map[int]bool) map[int]writerProcess {
	processes := map[int]writerProcess{}
	for depth := 0; depth < 6 && len(ids) > 0; depth++ {
		var pids []string
		for id := range ids {
			if id > 1 {
				pids = append(pids, strconv.Itoa(id))
			}
		}
		if len(pids) == 0 {
			break
		}
		out, err := writerCommand(ctx, "/bin/ps", "-p", strings.Join(pids, ","), "-o", "pid=,ppid=,comm=")
		if err != nil {
			break
		}
		ids = map[int]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			id, _ := strconv.Atoi(fields[0])
			parent, _ := strconv.Atoi(fields[1])
			exe := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), fields[0]))
			exe = strings.TrimSpace(strings.TrimPrefix(exe, fields[1]))
			if id <= 1 || parent < 1 || !filepath.IsAbs(exe) {
				continue
			}
			processes[id] = writerProcess{parent, exe}
			if _, ok := processes[parent]; !ok && parent > 1 {
				ids[parent] = true
			}
		}
	}
	return processes
}

type desktopIdentity struct {
	pid    int
	bundle string
}

func desktopProcess(ctx context.Context) desktopIdentity {
	out, err := writerCommand(ctx, "/usr/bin/lsappinfo", "info", "-only", "pid,bundleID,bundlepath", "-app", "com.openai.codex")
	if err != nil {
		return desktopIdentity{}
	}
	var app desktopIdentity
	var verified bool
	for _, line := range strings.Split(string(out), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case `"pid"`:
			app.pid, _ = strconv.Atoi(value)
		case `"CFBundleIdentifier"`:
			verified = value == `"com.openai.codex"`
		case `"LSBundlePath"`:
			app.bundle = strings.Trim(value, `"`)
		}
	}
	if !verified || app.pid <= 1 || !filepath.IsAbs(app.bundle) {
		return desktopIdentity{}
	}
	return app
}

func identifyWriter(pid, server int, procs map[int]writerProcess, app desktopIdentity) string {
	if pid <= 1 || server <= 1 || procs[server].executable == "" || procs[pid].executable == "" {
		return "unknown"
	}
	if app.pid == 0 {
		if pid == server {
			return "proxy"
		}
		return "unknown"
	}
	isProxy := pid == server
	inside := true
	for depth := 0; depth < 6; depth++ {
		proc, ok := procs[pid]
		if !ok {
			return "unknown"
		}
		inside = inside && strings.HasPrefix(proc.executable, app.bundle+"/Contents/")
		if isProxy && !inside {
			return "proxy"
		}
		if pid == app.pid {
			if inside {
				return "desktop"
			}
			return "unknown"
		}
		if proc.parent == 1 {
			if isProxy {
				return "proxy"
			}
			return "other"
		}
		pid = proc.parent
	}
	return "unknown"
}

func writerSnapshot(ctx context.Context, paths map[string]WriterHost) map[string]string {
	// lsof and the subsequent process checks share this budget. On a busy
	// Mac, lsof alone can exceed 1.5s. Respect shorter caller deadlines.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	owners := map[string]string{}
	held := map[string]writerLock{}
	filters := map[string]bool{}
	for path, host := range paths {
		if host.peer == "" {
			continue
		}
		dir := filepath.Dir(path)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() || unix.Access(dir, unix.R_OK|unix.X_OK) != nil {
			continue
		}
		lock, err := inspectWriter(path)
		if err != nil {
			continue
		}
		if lock.pid == 0 {
			owners[path] = "none"
			continue
		}
		held[path] = lock
		filters[host.filter] = true
	}
	if len(held) == 0 {
		return owners
	}
	args := []string{"-nP", "-F0pfint"}
	for filter := range filters {
		args = append(args, filter)
	}
	for path := range held {
		args = append(args, path)
	}
	out, err := writerCommand(ctx, "/usr/sbin/lsof", args...)
	if err != nil {
		return owners
	}
	files := parseWriterFiles(out)
	ids := map[int]bool{}
	for path := range held {
		ids[files.locks[path].pid] = true
		ids[files.peers[paths[path].peer]] = true
	}
	procs := writerProcesses(ctx, ids)
	app := desktopProcess(ctx)
	for path, before := range held {
		after, err := inspectWriter(path)
		fd := files.locks[path]
		if err != nil || before != after || fd.inode != before.inode || (before.pid > 0 && fd.pid != before.pid) {
			continue
		}
		owners[path] = identifyWriter(fd.pid, files.peers[paths[path].peer], procs, app)
	}
	return owners
}
