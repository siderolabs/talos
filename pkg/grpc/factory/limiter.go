// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package factory

import (
	"cmp"
	"errors"
	"net"
	"slices"
	"sync"
	"sync/atomic"

	"google.golang.org/grpc/credentials"
)

const (
	// maxHandshakeSize is the number of bytes the server reads from a peer until its TLS handshake is done.
	//
	// The largest handshake is the one with a client certificate: with ML-DSA-87 it takes about 14 KiB,
	// or 21 KiB if the client sends the chain.
	maxHandshakeSize = 32 * 1024

	// maxPendingHandshakes is the number of TLS handshakes which can be in progress at once.
	//
	// With maxHandshakeSize, it keeps the memory held by unauthenticated peers well below
	// the memory limits of apid and trustd, and the number of connections below the limit on open files.
	maxPendingHandshakes = 256

	// maxEvicting is the number of evicted connections which the server is cleaning up at once.
	//
	// It guarantees that under a flood of new connections each connection still gets time to be served.
	maxEvicting = 16

	// socketReadBufferSize is the size of the kernel receive buffer if all connections are limited (the kernel doubles it).
	socketReadBufferSize = 16 * 1024
)

var (
	errHandshakeTooLarge = errors.New("TLS handshake is too large")
	errEvicted           = errors.New("connection is closed to free up resources")
	errStopped           = errors.New("server is stopped")
)

// connLimiter wraps transport credentials to limit the resources held by the peers which are not authenticated yet.
//
// By default, only the connections with a handshake in progress count towards the limit. If the handshake doesn't
// authenticate the peer (no client certificate is required), all connections should be limited (limitAll).
//
// When the limit is reached, the oldest connection is evicted to make room for the new one:
// refusing new connections instead would allow a peer holding idle connections to lock everyone else out.
// The new connection waits until the server has cleaned up the evicted one, so that the limit holds for the actual resources used.
//
// The limit is enforced here and not in the listener, so that it is shared by all listeners of the server,
// and gRPC still gets the original TCP connection to set the socket options on.
type connLimiter struct {
	credentials.TransportCredentials

	maxConns int
	limitAll bool
	// maxReadBytes limits the total number of bytes read from all open connections, it is not limited if zero.
	maxReadBytes int

	mu sync.Mutex
	// released is signaled when there might be room for a new connection.
	released *sync.Cond
	// conns are all connections which are not cleaned up yet, in the order of arrival.
	conns []*limitedConn
	// limited is the number of conns which count towards the limit, evicting is the number of the evicted ones out of them.
	limited, evicting int
	// waiting is the number of new connections waiting for the room.
	waiting int
	// readBytes is the total of readBytes of conns.
	readBytes int
	stopped   bool
}

func newConnLimiter(creds credentials.TransportCredentials, maxConns, maxReadBytes int) *connLimiter {
	limiter := &connLimiter{
		TransportCredentials: creds,
		maxConns:             maxPendingHandshakes,
		maxReadBytes:         maxReadBytes,
	}

	limiter.released = sync.NewCond(&limiter.mu)

	if maxConns > 0 {
		limiter.maxConns = maxConns
		limiter.limitAll = true
	}

	return limiter
}

// ServerHandshake implements credentials.TransportCredentials.
func (l *connLimiter) ServerHandshake(rawConn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	if tcpConn, ok := rawConn.(*net.TCPConn); ok && l.limitAll {
		if err := tcpConn.SetReadBuffer(socketReadBufferSize); err != nil {
			return nil, nil, err
		}
	}

	limited := &limitedConn{
		Conn:    rawConn,
		limiter: l,
	}

	if err := l.add(limited); err != nil {
		return nil, nil, err
	}

	conn, authInfo, err := l.TransportCredentials.ServerHandshake(limited)
	if err != nil {
		l.remove(limited)

		return nil, nil, err
	}

	l.handshakeDone(limited)

	return &trackedConn{
		Conn:    conn,
		onClose: func() { l.remove(limited) },
	}, authInfo, nil
}

// Clone implements credentials.TransportCredentials.
func (l *connLimiter) Clone() credentials.TransportCredentials {
	clone := newConnLimiter(l.TransportCredentials.Clone(), l.maxConns, l.maxReadBytes)
	clone.limitAll = l.limitAll

	return clone
}

func (l *connLimiter) add(conn *limitedConn) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.waiting++

	for !l.stopped && l.limited >= l.maxConns {
		l.makeRoomLocked()
		l.released.Wait()
	}

	l.waiting--

	if l.stopped {
		return errStopped
	}

	conn.limited = true
	l.limited++
	l.conns = append(l.conns, conn)

	if l.limited >= l.maxConns {
		l.makeRoomLocked()
	}

	return nil
}

// makeRoomLocked evicts the oldest connection if there are not enough evicted ones for the waiting connections.
func (l *connLimiter) makeRoomLocked() {
	if l.evicting >= min(l.waiting, maxEvicting) {
		return
	}

	for _, conn := range l.conns {
		if conn.limited && !conn.evicted.Load() {
			l.evictLocked(conn)

			return
		}
	}
}

// handshakeDone removes the limit on the size of the handshake, and stops limiting the connection if the peer is authenticated.
func (l *connLimiter) handshakeDone(conn *limitedConn) {
	l.mu.Lock()
	defer l.mu.Unlock()

	conn.handshakeDone.Store(true)

	if !l.limitAll {
		l.releaseLocked(conn)
	}
}

// remove is called when the server is done with the connection.
func (l *connLimiter) remove(conn *limitedConn) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if idx := slices.Index(l.conns, conn); idx != -1 {
		l.conns = slices.Delete(l.conns, idx, idx+1)
		conn.removed = true

		l.readBytes -= conn.readBytes
		conn.readBytes = 0

		l.releaseLocked(conn)
	}
}

func (l *connLimiter) releaseLocked(conn *limitedConn) {
	if !conn.limited {
		return
	}

	conn.limited = false
	l.limited--

	if conn.evicted.Load() {
		l.evicting--
	}

	l.released.Signal()
}

// evictLocked makes the server clean up the connection, as its next read or write fails.
func (l *connLimiter) evictLocked(conn *limitedConn) {
	if conn.evicted.Swap(true) {
		return
	}

	if conn.limited {
		l.evicting++
	}

	l.readBytes -= conn.readBytes
	conn.readBytes = 0

	// Don't close the connection, as gRPC fails to set the socket options on a closed one, and never closes
	// the connection returned from the handshake in that case. Shutdown is enough to interrupt reads and writes.
	if tcpConn, ok := conn.Conn.(*net.TCPConn); ok {
		// drop the data the peer doesn't receive, so that the kernel doesn't keep it once the connection is closed
		tcpConn.SetLinger(0) //nolint:errcheck
		tcpConn.CloseRead()  //nolint:errcheck
		tcpConn.CloseWrite() //nolint:errcheck
	} else {
		conn.Conn.Close() //nolint:errcheck
	}
}

// addReadBytes accounts for the bytes read from the connection.
//
// If the total is over the limit, the connection which has sent the most is evicted: it has sent at least the average,
// so the connections which send less than maxReadBytes/maxConns are never evicted.
func (l *connLimiter) addReadBytes(conn *limitedConn, n int) {
	if l.maxReadBytes == 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	// the read might finish after the connection is evicted or removed, and there is nothing to subtract it from the total anymore
	if conn.removed || conn.evicted.Load() {
		return
	}

	conn.readBytes += n
	l.readBytes += n

	for l.readBytes > l.maxReadBytes {
		l.evictLocked(slices.MaxFunc(l.conns, func(a, b *limitedConn) int {
			return cmp.Compare(a.readBytes, b.readBytes)
		}))
	}
}

// stop rejects new connections, and closes the ones with a handshake in progress, as gRPC server waits for them on stop.
func (l *connLimiter) stop() {
	l.closeConns(func(conn *limitedConn) bool { return !conn.handshakeDone.Load() })
}

// stopAll rejects new connections, and closes all open connections.
//
// This includes the connections which finished the TLS handshake, but not the HTTP/2 one: gRPC server waits for them as well.
func (l *connLimiter) stopAll() {
	l.closeConns(func(*limitedConn) bool { return true })
}

func (l *connLimiter) closeConns(match func(*limitedConn) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.stopped = true
	l.released.Broadcast()

	for _, conn := range l.conns {
		if match(conn) {
			l.evictLocked(conn)
		}
	}
}

// limitedConn is the raw connection which limits the number of bytes read.
type limitedConn struct {
	net.Conn

	limiter *connLimiter

	// handshakeBytes is accessed only by the goroutine running the handshake.
	handshakeBytes int
	handshakeDone  atomic.Bool

	evicted atomic.Bool

	// limited (counts towards the limit), removed and readBytes are protected by limiter.mu.
	limited   bool
	removed   bool
	readBytes int
}

// Read implements net.Conn.
func (c *limitedConn) Read(b []byte) (int, error) {
	handshake := !c.handshakeDone.Load()

	if handshake {
		if c.handshakeBytes >= maxHandshakeSize {
			return 0, errHandshakeTooLarge
		}

		b = b[:min(len(b), maxHandshakeSize-c.handshakeBytes)]
	}

	n, err := c.Conn.Read(b)

	if handshake {
		c.handshakeBytes += n
	}

	c.limiter.addReadBytes(c, n)

	if c.evicted.Load() {
		return 0, errEvicted
	}

	return n, err
}

// trackedConn is the connection after the handshake which reports when it is closed.
type trackedConn struct {
	net.Conn

	closeOnce sync.Once
	closeErr  error
	onClose   func()
}

// Close implements net.Conn.
//
// Closing a TLS connection might block on sending the alert to the peer, so report it only when it is actually closed.
// gRPC might close the connection concurrently, and only the first call waits for that, so do it once.
func (c *trackedConn) Close() error {
	c.closeOnce.Do(func() {
		c.closeErr = c.Conn.Close()
		c.onClose()
	})

	return c.closeErr
}
