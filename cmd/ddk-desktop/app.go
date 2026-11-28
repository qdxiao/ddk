package main

import (
	"context"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/qdxiao/ddk/internal/core"
	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

// App struct
type App struct {
	ctx       context.Context
	cancel    context.CancelFunc
	store     *store.Store
	client    *core.Client
	useCore   bool
	sequence  int64
	sequenceM sync.Mutex
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)
	path, err := store.DefaultPath()
	if err == nil {
		a.store = store.New(path)
	}
	if socket, socketErr := core.DefaultSocketPath(); socketErr == nil {
		a.client = core.NewClient(socket)
		probe, probeErr := a.client.Snapshot(a.ctx)
		if probeErr == nil {
			a.useCore = true
			a.sequence = probe.Sequence
		}
	}
	go a.watchEvents()
}

func (a *App) shutdown(_ context.Context) {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *App) GetSnapshot() (model.MeshSnapshot, error) {
	if a.useCore {
		return a.client.Snapshot(a.ctx)
	}
	return a.store.MeshSnapshot()
}

func (a *App) GetEvents(after int64, partitionID string) ([]model.Event, error) {
	query := eventlog.Query{AfterSequence: after, PartitionID: partitionID, Limit: 500}
	if a.useCore {
		return a.client.Events(a.ctx, query)
	}
	return a.store.Events(query)
}

func (a *App) GetHistory(before int64, partitionID string, limit int) ([]model.Event, error) {
	query := eventlog.Query{BeforeSequence: before, PartitionID: partitionID, Limit: limit, Descending: true}
	if a.useCore {
		return a.client.Events(a.ctx, query)
	}
	return a.store.Events(query)
}

func (a *App) watchEvents() {
	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.sequenceM.Lock()
			after := a.sequence
			a.sequenceM.Unlock()
			events, err := a.GetEvents(after, "")
			if err != nil {
				continue
			}
			for _, event := range events {
				runtime.EventsEmit(a.ctx, "mesh:event", event)
				a.sequenceM.Lock()
				if event.Sequence > a.sequence {
					a.sequence = event.Sequence
				}
				a.sequenceM.Unlock()
			}
		}
	}
}
