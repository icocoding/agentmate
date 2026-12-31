package lan

import (
	"context"
	"sync"
	"time"

	"github.com/icocoding/agentmate/proxy/desktopstatus"
	"github.com/icocoding/agentmate/proxy/dsh"
)

type desktopResult struct {
	checkedAt           time.Time
	codexGUI, dshGUI    int
	available, timedOut bool
	version             string
}

type desktopCache struct {
	mu       sync.Mutex
	result   desktopResult
	checking bool
}

// Keep the last result visible while one background check serves all open pages.
func (c *desktopCache) get(app string, force bool) (desktopResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.checking && (force || time.Since(c.result.checkedAt) >= 30*time.Second) {
		c.checking = true
		go c.check(app)
	}
	result := c.result
	if result.checkedAt.IsZero() {
		result.codexGUI, result.dshGUI = -1, -1
	}
	return result, c.checking
}

func (c *desktopCache) check(app string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	codexGUI, dshGUI := desktopstatus.Running(ctx)
	desktop, err := dsh.Discover(ctx, app)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.result = desktopResult{
		checkedAt: time.Now(), codexGUI: codexGUI, dshGUI: dshGUI,
		available: err == nil, version: desktop.Version, timedOut: ctx.Err() != nil,
	}
	c.checking = false
}
