package codex

import (
	"context"
	"net"
	"path/filepath"
	"runtime"
	"strings"
)

// WriterHost is tied to the initialized connection, not its configured
// listener. A second App Server can serve the same Codex home.
type WriterHost struct {
	home, peer, filter string
}

func NewWriterHost(home string, local, remote net.Addr) WriterHost {
	client, clientOK := local.(*net.TCPAddr)
	server, serverOK := remote.(*net.TCPAddr)
	if !clientOK || !serverOK || !client.IP.IsLoopback() || !server.IP.IsLoopback() ||
		!filepath.IsAbs(home) || client.Port == 0 || server.Port == 0 {
		return WriterHost{}
	}
	return WriterHost{
		home: home, peer: server.String() + "->" + client.String(),
		filter: "-iTCP@" + server.String(),
	}
}

func (c *Client) WriterHost() WriterHost {
	if c.remote != nil || !c.Connected() {
		return WriterHost{}
	}
	return c.conn.writerHost
}

type WriterTarget struct {
	Thread Thread
	Host   WriterHost
}

// WriterOwners only observes the authorized page. Results are aligned with
// its rows, so the same ID on two connections cannot share an attribution.
func WriterOwners(ctx context.Context, targets []WriterTarget) []string {
	owners := make([]string, len(targets))
	if runtime.GOOS != "darwin" || len(targets) == 0 {
		return owners
	}
	home, err := filepath.EvalSymlinks(localCodexHome())
	var root string
	if err == nil && filepath.IsAbs(home) {
		root, _ = filepath.EvalSymlinks(filepath.Join(home, "sessions"))
	}
	paths := make(map[string]WriterHost)
	rows := make(map[int]string)
	homes := make(map[string]string)
	for i, target := range targets {
		t := target.Thread
		if !desktopUUID.MatchString(t.ID) || t.Ephemeral || t.Parent != "" || t.AttachedTo != "" {
			continue
		}
		owners[i] = "unknown"
		if home == "" || root == "" || target.Host.home == "" || !filepath.IsAbs(t.Path) {
			continue
		}
		if _, ok := homes[target.Host.home]; !ok {
			homes[target.Host.home], _ = filepath.EvalSymlinks(target.Host.home)
		}
		if homes[target.Host.home] != home {
			continue
		}
		rollout, err := filepath.EvalSymlinks(t.Path)
		if err != nil || !strings.HasSuffix(filepath.Base(rollout), "-"+t.ID+".jsonl") {
			continue
		}
		rel, err := filepath.Rel(root, rollout)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		path := filepath.Join(home, "thread-writer-locks", t.ID+".lock")
		if previous, ok := paths[path]; ok && previous != target.Host {
			paths[path] = WriterHost{}
		} else {
			paths[path] = target.Host
		}
		rows[i] = path
	}
	if len(paths) == 0 {
		return owners
	}
	snapshot := writerSnapshot(ctx, paths)
	for i, path := range rows {
		if owner := snapshot[path]; owner != "" {
			owners[i] = owner
		}
	}
	return owners
}
