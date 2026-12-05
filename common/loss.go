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
		what = "the destination publishes with core NATS publish, which returns before the server " +
			"has the message: a message published while no subscriber is connected, or while the " +
			"connection to the server is down, is lost, and Conduit has already acked the record"
	} else {
		what = "core NATS pub/sub is at-most-once: messages published while the pipeline is " +
			"stopped, restarting or disconnected are lost, and the connector keeps no position"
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
	return ""
}
