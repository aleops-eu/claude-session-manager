package uiapi

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"time"

	"github.com/alexleyn/csm/core/ops"
)

const (
	maxPlans = 256
	planTTL  = 30 * time.Minute
)

type storedPlan struct {
	plan    ops.Plan
	created time.Time
	seq     uint64 // insertion order: clocks can tie (coarse on Windows)
}

// registry keeps plans on the Go side; the frontend only ever sees plan IDs.
// Callers hold Service.mu.
type registry struct {
	now   func() time.Time
	plans map[string]storedPlan
	seq   uint64
}

func newRegistry() *registry {
	return &registry{now: time.Now, plans: map[string]storedPlan{}}
}

func (r *registry) put(p ops.Plan) string {
	now := r.now()
	for id, sp := range r.plans {
		if now.Sub(sp.created) > planTTL {
			delete(r.plans, id)
		}
	}
	for len(r.plans) >= maxPlans {
		type kv struct {
			id  string
			seq uint64
		}
		var all []kv
		for id, sp := range r.plans {
			all = append(all, kv{id, sp.seq})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].seq < all[j].seq })
		delete(r.plans, all[0].id)
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	r.seq++
	r.plans[id] = storedPlan{plan: p, created: now, seq: r.seq}
	return id
}

// take removes and returns the plan (one use only).
func (r *registry) take(id string) (ops.Plan, bool) {
	sp, ok := r.plans[id]
	if !ok {
		return ops.Plan{}, false
	}
	delete(r.plans, id)
	if r.now().Sub(sp.created) > planTTL {
		return ops.Plan{}, false
	}
	return sp.plan, true
}

// clear drops every stored plan.
func (r *registry) clear() { r.plans = map[string]storedPlan{} }
