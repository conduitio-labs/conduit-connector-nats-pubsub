// Copyright © 2022 Meroxa, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pubsub

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/conduitio/conduit-commons/opencdc"
	"github.com/nats-io/nats.go"
)

// DefaultFlushTimeout bounds how long Flush waits for the server to confirm
// it has processed everything published so far.
const DefaultFlushTimeout = 10 * time.Second

// Writer implements a PubSub writer.
// It publishes messages with core NATS publish, which only queues the message
// in the client's outbound buffer. Flush is what makes it safe to ack: it
// returns only after the server has processed every publish before it, and it
// reports a publish the server rejected.
type Writer struct {
	conn         *nats.Conn
	subject      string
	flushTimeout time.Duration

	mu       sync.Mutex
	asyncErr error // first error the server or client reported out of band
}

// WriterParams is an incoming params for the NewWriter function.
type WriterParams struct {
	Conn    *nats.Conn
	Subject string
	// FlushTimeout overrides DefaultFlushTimeout when positive.
	FlushTimeout time.Duration
}

// NewWriter creates new instance of the Writer. It registers the connection's
// async error handler, because core NATS reports a rejected publish (for
// example a permissions violation) only there; Publish itself returns nil.
func NewWriter(params WriterParams) (*Writer, error) {
	w := &Writer{
		conn:         params.Conn,
		subject:      params.Subject,
		flushTimeout: params.FlushTimeout,
	}
	if w.flushTimeout <= 0 {
		w.flushTimeout = DefaultFlushTimeout
	}
	if w.conn != nil {
		w.conn.SetErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
			w.setAsyncErr(err)
		})
	}
	return w, nil
}

func (w *Writer) setAsyncErr(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.asyncErr == nil {
		w.asyncErr = err
	}
}

func (w *Writer) getAsyncErr() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.asyncErr
}

// Write queues a record for publishing on the subject. The record is not safe
// to ack until Flush returns nil.
func (w *Writer) Write(record opencdc.Record) error {
	// Invariant 1: after an observed rejection nothing more is published, so
	// nothing is acked past it.
	// guard: nats-pubsub-sticky-rejection tests=TestDestination_Write_RejectedPublishFails
	if err := w.getAsyncErr(); err != nil {
		return fmt.Errorf("connection reported an error, refusing to publish: %w", err)
	}
	err := w.conn.Publish(w.subject, record.Payload.After.Bytes())
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}
	return nil
}

// Flush waits until the server has processed everything published so far and
// then checks whether the server rejected any of it.
//
// A rejection (-ERR 'Permissions Violation for Publish') cannot be attributed
// to a record: the server names only the subject. So the failure is sticky.
// Once one is observed every later Write and Flush fails, and the destination
// never acks past it.
func (w *Writer) Flush() error {
	// The server answers PING after it has processed the publishes before it,
	// and it sends -ERR for a rejected publish before that PONG. So by the
	// time FlushTimeout returns, the rejection is recorded in conn.LastError.
	if err := w.conn.FlushTimeout(w.flushTimeout); err != nil {
		return fmt.Errorf("flush: server did not confirm the published messages: %w", err)
	}
	// The async handler runs on its own goroutine and may lag, so check
	// LastError too; it is set synchronously under the connection lock.
	if err := w.conn.LastError(); errors.Is(err, nats.ErrPermissionViolation) {
		w.setAsyncErr(err)
	}
	if err := w.getAsyncErr(); err != nil {
		return fmt.Errorf("the server rejected a publish: %w", err)
	}
	return nil
}

// Close closes the underlying NATS connection.
func (w *Writer) Close() error {
	if w.conn != nil {
		w.conn.Close()
	}

	return nil
}
