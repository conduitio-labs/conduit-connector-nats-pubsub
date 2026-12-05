// Copyright © 2026 Meroxa, Inc.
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

package common

import (
	"errors"
	"fmt"
)

// ErrCodeLossNotAccepted is the stable error code returned by Open when
// allowMessageLoss is not true.
const ErrCodeLossNotAccepted = "NATS_PUBSUB_LOSS_NOT_ACCEPTED"

// ErrCodeBufferedMessagesDiscarded is the stable error code Source.Teardown
// returns when it discards messages it had received but not handed to Conduit.
const ErrCodeBufferedMessagesDiscarded = "NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED"

// BufferedMessagesDiscardedError reports messages that were buffered in the
// source when it was torn down and could not be handed to Conduit.
type BufferedMessagesDiscardedError struct {
	// Count is the number of discarded messages.
	Count int
}

// Code returns ErrCodeBufferedMessagesDiscarded.
func (e *BufferedMessagesDiscardedError) Code() string { return ErrCodeBufferedMessagesDiscarded }

func (e *BufferedMessagesDiscardedError) Error() string {
	return fmt.Sprintf("[%s] %d received messages were still buffered when the source stopped and were discarded: "+
		"the SDK has no hand-over at Teardown and core NATS cannot redeliver them. Fix: stop the pipeline "+
		"only after the source has read what it received, or use conduit-connector-jetstream for at-least-once delivery",
		ErrCodeBufferedMessagesDiscarded, e.Count)
}

// LossNotAcceptedError is returned by Open when the operator has not accepted
// that core NATS pub/sub loses messages.
type LossNotAcceptedError struct {
	// Side is "source" or "destination".
	Side string
}

// Code returns ErrCodeLossNotAccepted.
func (e *LossNotAcceptedError) Code() string { return ErrCodeLossNotAccepted }

func (e *LossNotAcceptedError) Error() string {
	var what string
	if e.Side == "destination" {
		what = "the destination publishes with core NATS publish and flushes before Write returns, so the server " +
			"has every record Conduit acks, but core NATS delivers a message only to the subscribers connected at " +
			"that moment. Records are lost without a trace when no subscriber is connected, when a subscriber is " +
			"too slow and the server drops the message, and when the server restarts or a cluster route, gateway or leafnode link fails before delivering. A publish " +
			"the server rejects (permissions violation) or a connection that is down or reconnecting fails Write " +
			"and stops the pipeline instead of being acked. A failed Write can still have delivered part of its batch " +
			"(an earlier record, or all of it when only the flush confirmation timed out), so a retry can duplicate records"
	} else {
		what = "core NATS pub/sub is at-most-once and the connector keeps no position. Messages are lost " +
			"when they are published while the pipeline is stopped, restarting or disconnected, " +
			"when the subscription buffer is full (slow consumer: nats.go drops the message and the read fails), " +
			"and when the pipeline is stopped while up to bufferSize received messages are still buffered " +
			"(Teardown cannot hand them to Conduit, discards them and fails with NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED). " +
			"After a crash, records the source already handed to Conduit that the destination has not durably " +
			"written are lost too, because there is no Ack and no redelivery"
	}
	return fmt.Sprintf("[%s] %s (parameter %q). Fix: use conduit-connector-jetstream "+
		"(https://github.com/ConduitIO/conduit-connector-jetstream) for at-least-once delivery, "+
		"or set %s: true to accept message loss",
		ErrCodeLossNotAccepted, what, ConfigAllowMessageLossKey, ConfigAllowMessageLossKey)
}

// ConfigAllowMessageLossKey is the name of the opt-in parameter.
const ConfigAllowMessageLossKey = "allowMessageLoss"

// RequireMessageLossOptIn returns a *LossNotAcceptedError unless
// allowMessageLoss is true. side is "source" or "destination".
func (c Config) RequireMessageLossOptIn(side string) error {
	// Invariant 3: a mode that can drop records without delivering them runs
	// only when the operator accepted that in the configuration.
	// guard: nats-pubsub-requires-opt-in tests=TestSource_Open_RequiresOptIn|TestDestination_Open_RequiresOptIn
	if !c.AllowMessageLoss {
		return &LossNotAcceptedError{Side: side}
	}
	return nil
}

// ErrorCode extracts the stable code from err, or "" if it has none.
func ErrorCode(err error) string {
	var e *LossNotAcceptedError
	if errors.As(err, &e) {
		return e.Code()
	}
	var d *BufferedMessagesDiscardedError
	if errors.As(err, &d) {
		return d.Code()
	}
	return ""
}
