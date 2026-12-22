// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/siderolabs/gen/channel"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/internal/lldp"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

const (
	// LLDPMaxNeighbors is how many neighbors are remembered on one link.
	//
	// Both the identity and the lifetime of a neighbor are picked by whoever sends the frame,
	// so aging out on the TTL does not limit the size of the cache by itself.
	LLDPMaxNeighbors = 64

	// LLDPNotifyInterval is the minimum time from one notification of the controller to the next.
	//
	// Each notification makes the controller publish every neighbor of the link, and the state
	// retains each published version for minutes, so the rate of notifications must not be the
	// rate of incoming frames.
	LLDPNotifyInterval = 5 * time.Second
)

type lldpCachedNeighbor struct {
	spec network.LLDPNeighborSpec
	// frame is the advertisement this neighbor was decoded from, kept to recognize
	// a re-advertisement of unchanged information.
	frame     []byte
	ttl       time.Duration
	expiresAt time.Time
}

// LLDP implements the LLDP network operator.
//
// It owns the link's listener and the cache of neighbors observed on it: neighbors are aged out on
// their advertised TTL and withdrawn immediately on a zero-TTL advertisement. No more than
// LLDPMaxNeighbors are cached; once full, a new neighbor is ignored until a cached one leaves.
type LLDP struct {
	logger  *zap.Logger
	factory lldp.ListenerFactory

	linkName  string
	linkIndex uint32

	mu        sync.Mutex
	neighbors map[lldp.NeighborKey]lldpCachedNeighbor
	// dirty is true while neighbors differ from what the controller was last notified of.
	dirty bool
	// notifyAfter is when the next notification may be sent at the earliest. Zero allows the first one at once.
	notifyAfter time.Time
}

// NewLLDP creates the LLDP operator listening on one device instance. A nil factory uses packet
// sockets. The link index pins the operator to that instance, so a replaced device is a new
// operator rather than a socket bound to an index which no longer exists.
func NewLLDP(logger *zap.Logger, linkName string, linkIndex uint32, factory lldp.ListenerFactory) *LLDP {
	if factory == nil {
		factory = lldp.NewListener
	}

	return &LLDP{
		logger:    logger,
		factory:   factory,
		linkName:  linkName,
		linkIndex: linkIndex,
		neighbors: map[lldp.NeighborKey]lldpCachedNeighbor{},
	}
}

// Prefix returns unique operator prefix which gets prepended to each spec.
func (o *LLDP) Prefix() string {
	return fmt.Sprintf("lldp/%s", o.linkName)
}

// Run listens until the operator is stopped or the listener fails.
// The controller manages the operator's lifetime as the link changes.
func (o *LLDP) Run(ctx context.Context, notifyCh chan<- struct{}) {
	defer o.forget(ctx, notifyCh)

	if ctx.Err() != nil {
		return
	}

	listener, err := o.factory(o.linkIndex)
	if err == nil {
		err = o.receive(ctx, listener, notifyCh)
	}

	if err != nil && ctx.Err() == nil {
		o.logger.Warn("LLDP listener failed", zap.String("link", o.linkName), zap.Error(err))
	}
}

// receive reads until the socket or the context fails. The read deadline is the next expiry or the
// time of a postponed notification, whichever is first, so a single goroutine receives, ages out
// neighbors and notifies the controller.
func (o *LLDP) receive(ctx context.Context, listener lldp.Listener, notifyCh chan<- struct{}) error {
	// A read waiting for the next expiry is minutes away from returning, so
	// shutdown closes the socket instead of waiting for the deadline.
	stop := context.AfterFunc(ctx, func() { listener.Close() }) //nolint:errcheck

	defer func() {
		stop()
		listener.Close() //nolint:errcheck
	}()

	for ctx.Err() == nil {
		if err := listener.SetReadDeadline(o.notify(ctx, notifyCh, o.expire())); err != nil {
			return err
		}

		frame, err := listener.ReadFrame()
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}

			return err
		}

		// A neighbor re-advertises the same information every tx interval, so the common frame
		// carries nothing new: extend its lifetime without decoding it or waking the controller.
		if o.refresh(frame) {
			continue
		}

		neighbor, err := lldp.DecodeFrame(frame)
		if err != nil {
			o.logger.Debug("dropping invalid LLDP frame", zap.Error(err), zap.String("link", o.linkName))

			continue
		}

		if !o.update(neighbor, frame) {
			o.logger.Debug("dropping LLDP neighbor, too many on the link", zap.String("link", o.linkName))
		}
	}

	return ctx.Err()
}

// update applies an advertisement to the cache. It reports false when the neighbor is not cached
// and the cache has no room for it. Nothing is sent from here: the next notify tells the controller.
func (o *LLDP) update(neighbor lldp.Neighbor, frame []byte) bool {
	o.mu.Lock()
	defer o.mu.Unlock()

	_, known := o.neighbors[neighbor.Key]

	switch {
	case neighbor.TTL == 0:
		delete(o.neighbors, neighbor.Key)

		o.dirty = o.dirty || known
	case !known && len(o.neighbors) >= LLDPMaxNeighbors:
		return false
	default:
		ttl := time.Duration(neighbor.TTL) * time.Second

		o.neighbors[neighbor.Key] = lldpCachedNeighbor{
			spec:      neighbor.Spec,
			frame:     bytes.Clone(frame),
			ttl:       ttl,
			expiresAt: time.Now().Add(ttl),
		}

		o.dirty = true
	}

	return true
}

// refresh extends the lifetime of the neighbor whose cached advertisement is byte-identical to
// frame, reporting whether one matched. Nothing published changes, so the controller is not woken.
func (o *LLDP) refresh(frame []byte) bool {
	o.mu.Lock()
	defer o.mu.Unlock()

	for key, neighbor := range o.neighbors {
		if bytes.Equal(neighbor.frame, frame) {
			neighbor.expiresAt = time.Now().Add(neighbor.ttl)
			o.neighbors[key] = neighbor

			return true
		}
	}

	return false
}

// expire drops timed-out neighbors and reports when the next one is due.
// The zero time means nothing is cached, so no deadline is needed.
func (o *LLDP) expire() time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now()

	var next time.Time

	for key, neighbor := range o.neighbors {
		switch {
		case !neighbor.expiresAt.After(now):
			delete(o.neighbors, key)

			o.dirty = true
		case next.IsZero() || neighbor.expiresAt.Before(next):
			next = neighbor.expiresAt
		}
	}

	return next
}

// notify wakes the controller if neighbors changed, at most once per LLDPNotifyInterval. A change
// which comes too soon waits, and all waiting changes go out in one notification at the end of the
// interval: the returned deadline is the given one, or the end of the interval if that is earlier.
func (o *LLDP) notify(ctx context.Context, notifyCh chan<- struct{}, deadline time.Time) time.Time {
	o.mu.Lock()

	now := time.Now()
	due := o.dirty && !now.Before(o.notifyAfter)

	switch {
	case due:
		o.dirty = false
		o.notifyAfter = now.Add(LLDPNotifyInterval)
	case o.dirty && (deadline.IsZero() || o.notifyAfter.Before(deadline)):
		deadline = o.notifyAfter
	}

	o.mu.Unlock()

	if due {
		channel.SendWithContext(ctx, notifyCh, struct{}{})
	}

	return deadline
}

// forget discards observations and wakes the controller to remove their published status.
func (o *LLDP) forget(ctx context.Context, notifyCh chan<- struct{}) {
	o.mu.Lock()

	// Nothing runs after this to deliver a change which is still waiting, so it is delivered here.
	changed := o.dirty || len(o.neighbors) > 0
	clear(o.neighbors)
	o.dirty = false

	o.mu.Unlock()

	if changed {
		channel.SendWithContext(ctx, notifyCh, struct{}{})
	}
}

// AddressSpecs implements Operator interface.
func (o *LLDP) AddressSpecs() []network.AddressSpecSpec {
	return nil
}

// LinkSpecs implements Operator interface.
func (o *LLDP) LinkSpecs() []network.LinkSpecSpec {
	return nil
}

// RouteSpecs implements Operator interface.
func (o *LLDP) RouteSpecs() []network.RouteSpecSpec {
	return nil
}

// HostnameSpecs implements Operator interface.
func (o *LLDP) HostnameSpecs() []network.HostnameSpecSpec {
	return nil
}

// ResolverSpecs implements Operator interface.
func (o *LLDP) ResolverSpecs() []network.ResolverSpecSpec {
	return nil
}

// TimeServerSpecs implements Operator interface.
func (o *LLDP) TimeServerSpecs() []network.TimeServerSpecSpec {
	return nil
}

// LLDPNeighborSpecs implements Operator interface.
//
// The result is independently owned and sorted by the neighbors' protocol identity.
func (o *LLDP) LLDPNeighborSpecs() []network.LLDPNeighborSpec {
	o.mu.Lock()
	defer o.mu.Unlock()

	items := make([]network.LLDPNeighborSpec, 0, len(o.neighbors))

	for _, key := range slices.Sorted(maps.Keys(o.neighbors)) {
		items = append(items, o.neighbors[key].spec.DeepCopy())
	}

	return items
}
