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

package source

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/common"
	"github.com/conduitio-labs/conduit-connector-nats-pubsub/source/pubsub"
	"github.com/conduitio/conduit-commons/config"
	"github.com/conduitio/conduit-commons/opencdc"
	sdk "github.com/conduitio/conduit-connector-sdk"
	"github.com/nats-io/nats.go"
	"github.com/rs/zerolog"
)

// Iterator defines an iterator interface.
type Iterator interface {
	HasNext() bool
	Next(ctx context.Context) (opencdc.Record, error)
	Stop() error
}

// Source operates source logic.
type Source struct {
	sdk.UnimplementedSource

	config   Config
	iterator Iterator
	errC     chan error

	// closedErr is set once the connection is permanently closed (reconnects
	// exhausted or closed by the server). Read reports it on every call after
	// the buffered messages are drained, so a dead source can never look idle.
	closedErr atomic.Pointer[error]
}

// NewSource creates new instance of the Source.
func NewSource() sdk.Source {
	return sdk.SourceWithMiddleware(&Source{}, sdk.DefaultSourceMiddleware()...)
}

// Parameters returns a map of named config.Parameters that describe how to configure the Source.
func (s *Source) Parameters() config.Parameters {
	return s.config.Parameters()
}

// Configure parses and initializes the config.
func (s *Source) Configure(ctx context.Context, cfg config.Config) error {
	err := sdk.Util.ParseConfig(ctx, cfg, &s.config, NewSource().Parameters())
	if err != nil {
		return err //nolint:wrapcheck // we don't need to wrap the error here
	}

	connName := s.config.GetConnectionName()
	sdk.Logger(ctx).Info().Str("connectionName", connName).Msg("configured connection name")

	return nil
}

// Open opens a connection to NATS and initializes iterators.
func (s *Source) Open(ctx context.Context, _ opencdc.Position) error {
	if err := s.config.RequireMessageLossOptIn("source"); err != nil {
		return err //nolint:wrapcheck // the coded error is returned as is
	}

	s.errC = make(chan error, 1)

	opts, err := s.config.ConnectionOptions()
	if err != nil {
		return fmt.Errorf("get connection options: %w", err)
	}

	conn, err := nats.Connect(strings.Join(s.config.URLs, ","), opts...)
	if err != nil {
		return fmt.Errorf("connect to NATS: %w", err)
	}

	s.registerHandlers(sdk.Logger(ctx), conn)

	s.iterator, err = pubsub.NewIterator(pubsub.IteratorParams{
		Conn:       conn,
		BufferSize: s.config.BufferSize,
		Subject:    s.config.Subject,
	})
	if err != nil {
		return fmt.Errorf("init pubsub iterator: %w", err)
	}

	return nil
}

// registerHandlers wires the connection's async callbacks. They run on nats.go's
// callback goroutine, so none of them may block.
func (s *Source) registerHandlers(logger *zerolog.Logger, conn *nats.Conn) {
	// Async errors are propagated by Read.
	conn.SetErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
		s.onAsyncError(err)
	})

	conn.SetDisconnectErrHandler(func(_ *nats.Conn, err error) {
		logger.Warn().Err(err).Msg("disconnected from NATS, trying to reconnect; messages published meanwhile are lost")
	})

	conn.SetReconnectHandler(func(c *nats.Conn) {
		logger.Info().Str("url", c.ConnectedUrlRedacted()).Msg("reconnected to NATS")
	})

	// Invoked once, when the connection is closed for good (maxReconnects
	// exhausted, auth failure, or Close). Without it Read would return
	// ErrBackoffRetry forever and the pipeline would look healthy.
	conn.SetClosedHandler(func(c *nats.Conn) {
		err := c.LastError()
		if err == nil {
			err = nats.ErrConnectionClosed
		}
		logger.Error().Err(err).Msg("NATS connection closed permanently")
		s.closedErr.Store(&err)
	})
}

// onAsyncError hands an async error to Read without ever blocking nats.go's
// callback goroutine. errC holds one error; if one is already pending the
// pipeline is about to fail on it, so a further one is dropped.
func (s *Source) onAsyncError(err error) {
	select {
	case s.errC <- err:
	default:
	}
}

// Read fetches a record from an iterator.
// If there's no record will return sdk.ErrBackoffRetry.
// If the Source's errC is not empty will return the underlying error.
// If the connection is permanently closed, buffered messages are still handed
// out first (they are already received), then Read returns an error.
func (s *Source) Read(ctx context.Context) (opencdc.Record, error) {
	select {
	case err := <-s.errC:
		return opencdc.Record{}, fmt.Errorf("got an async error: %w", err)

	default:
		if !s.iterator.HasNext() {
			if cerr := s.closedErr.Load(); cerr != nil {
				return opencdc.Record{}, fmt.Errorf("connection closed permanently: %w", *cerr)
			}

			return opencdc.Record{}, sdk.ErrBackoffRetry
		}

		record, err := s.iterator.Next(ctx)
		if err != nil {
			return opencdc.Record{}, fmt.Errorf("read next record: %w", err)
		}

		return record, nil
	}
}

// Teardown closes connections, stops iterator.
//
// Messages still buffered in the subscription channel cannot be handed to
// Conduit at this point (the SDK makes no more Read calls once Teardown
// runs), so Teardown logs and returns a coded error naming how many were
// discarded instead of dropping them silently.
func (s *Source) Teardown(ctx context.Context) error {
	if s.iterator != nil {
		if err := s.iterator.Stop(); err != nil {
			if code := common.ErrorCode(err); code != "" {
				sdk.Logger(ctx).Error().Err(err).Str("code", code).Msg("messages were lost at teardown")
			}
			return fmt.Errorf("stop iterator: %w", err)
		}
	}

	return nil
}
