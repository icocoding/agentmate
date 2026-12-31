package session

import "context"

// RelayAccess is valid only while the LAN service holds its device lock.
// The Pro relay checks its own catalog as well as these paired grants.
type RelayAccess struct {
	engine *Engine
	grants *map[string]Grant
}

func (e *Engine) RelayAccess(grants *map[string]Grant) RelayAccess {
	return RelayAccess{e, grants}
}

func (a RelayAccess) Project(id, path string, send, create bool) bool {
	p, ok := a.engine.project(id)
	if !ok || p.Host == "dsh" || p.Native.Remote || p.SourceID != "" || p.Path != path || path == "" {
		return false
	}
	g := a.engine.grant(a.grants, id, true)
	return g.Read && (!send || g.Send) && (!create || g.Create)
}

func (a RelayAccess) Thread(ctx context.Context, id, project string, send, created bool) bool {
	t := a.engine.readGrant(ctx, a.grants, params{Thread: id, Project: project})
	if t.ID == "" && created {
		// A Pro-created thread may exist only in the relay ledger. A
		// configured denial always wins over that creation receipt.
		t = ThreadGrant{ID: id, Project: project, Read: true, Send: true}
	}
	if !t.Read || t.Project != project || (send && !t.Send) {
		return false
	}
	_, result := a.engine.authorizedThread(ctx, t)
	return result.OK
}
