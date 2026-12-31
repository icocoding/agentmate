package lan

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/icocoding/agentmate/proxy/session"
	"github.com/icocoding/agentmate/proxy/webui"
)

func (a *lanAdmin) tasks(w http.ResponseWriter, r *http.Request, asJSON bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	project, thread := r.URL.Query().Get("project"), r.URL.Query().Get("thread")
	observed, refreshing := a.taskPanel.snapshot(a.service, project, thread)
	if asJSON {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(struct {
			session.Observation
			Refreshing bool `json:"refreshing"`
		}{observed, refreshing})
		return
	}
	if observed.Selected != nil {
		project, thread = observed.Selected.ProjectID, observed.Selected.ThreadID
	}
	webui.WriteTasks(w, http.StatusOK, webui.TaskPageFrom(a.consoleBrand(), a.configPath != "", project, thread, "", observed))
}

type taskPanel struct {
	mu              sync.Mutex
	reader          *session.Engine
	last            session.Observation
	project, thread string
	completed       time.Time
	cancel          context.CancelFunc
	done            chan struct{}
	closed          bool
}

// One refresh at a time. A different selection may reuse the list, but never
// the previous thread's detail. Only the background reader touches its engine.
func (p *taskPanel) snapshot(service *lanService, project, thread string) (session.Observation, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	view := p.last
	mismatch := project != "" && thread != "" &&
		(view.Selected == nil || view.Selected.ProjectID != project || view.Selected.ThreadID != thread)
	if mismatch {
		view.Selected, view.Events = nil, nil
	}
	newSelection := mismatch && (p.project != project || p.thread != thread)
	if !p.closed && p.done == nil && (newSelection || time.Since(p.completed) >= 2*time.Second) {
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel = cancel
		p.done = make(chan struct{})
		go func() {
			defer cancel()
			result := service.observeTasks(ctx, &p.reader, project, thread)
			p.mu.Lock()
			defer p.mu.Unlock()
			p.last, p.completed = result, time.Now()
			p.project, p.thread = project, thread
			close(p.done)
			p.done = nil
		}()
	}
	if view.GeneratedAt == "" && p.done != nil {
		view.Tasks = []session.ObservedTask{}
		view.Note = "正在读取本机会话…"
	}
	return view, p.done != nil
}

func (p *taskPanel) close() {
	p.mu.Lock()
	p.closed = true
	done := p.done
	if done != nil {
		p.cancel()
	}
	p.mu.Unlock()
	if done != nil {
		<-done
	}
	if p.reader != nil {
		p.reader.Close()
	}
}

func (s *lanService) observeTasks(ctx context.Context, reader **session.Engine, project, thread string) session.Observation {
	query, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	s.mu.Lock()
	if s.engine == nil {
		s.mu.Unlock()
		return session.Observation{Note: "暂时无法读取本机会话。", Incomplete: true}
	}
	*reader = s.engine.ObservationEngine(*reader)
	s.mu.Unlock()
	if s.catalog != nil {
		settings, err := s.catalog(query)
		if err != nil {
			return session.Observation{Note: "暂时无法读取本机连接配置。", Incomplete: true}
		}
		(*reader).ApplyCatalog(settings)
	}
	return (*reader).Observe(query, project, thread)
}

func (a *lanAdmin) observeTasks(ctx context.Context, project, thread string) session.Observation {
	var reader *session.Engine
	result := a.service.observeTasks(ctx, &reader, project, thread)
	if reader != nil {
		reader.Close()
	}
	return result
}
