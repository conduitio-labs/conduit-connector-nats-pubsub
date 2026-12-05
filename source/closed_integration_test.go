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

package source

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/test"
	"github.com/conduitio/conduit-commons/opencdc"
	sdk "github.com/conduitio/conduit-connector-sdk"
	"github.com/matryer/is"
	"github.com/nats-io/nats.go"
	"go.uber.org/goleak"
)

func openSource(t *testing.T, url string, extra map[string]string) *Source {
	t.Helper()

	cfg := map[string]string{
		ConfigUrls:             url,
		ConfigSubject:          "closed_subj",
		ConfigAllowMessageLoss: "true",
	}
	for k, v := range extra {
		cfg[k] = v
	}

	src := &Source{}
	if err := src.Configure(context.Background(), cfg); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := src.Open(context.Background(), opencdc.Position(nil)); err != nil {
		t.Fatalf("open: %v", err)
	}

	return src
}

// Once reconnects are exhausted the connection is closed for good. Without a
// ClosedHandler Read kept returning ErrBackoffRetry and the pipeline looked
// healthy while nothing could ever arrive.
func TestSource_Read_ErrorsAfterConnectionClosedForGood(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()
	ignore := goleak.IgnoreCurrent()

	srv := test.StartServer(t)
	src := openSource(t, srv.URL, map[string]string{
		ConfigMaxReconnects: "2",
		ConfigReconnectWait: "100ms",
	})

	// Healthy and idle: backoff, not an error.
	_, err := src.Read(ctx)
	is.True(errors.Is(err, sdk.ErrBackoffRetry))

	srv.Stop()

	deadline := time.Now().Add(15 * time.Second)
	for {
		_, err = src.Read(ctx)
		if !errors.Is(err, sdk.ErrBackoffRetry) {
			break
		}
		is.True(time.Now().Before(deadline)) // Read never reported the closed connection
		time.Sleep(50 * time.Millisecond)
	}
	is.True(err != nil)
	is.True(errors.Is(err, nats.ErrConnectionClosed) || src.closedErr.Load() != nil)

	// Sticky: every later Read fails too.
	_, err = src.Read(ctx)
	is.True(err != nil && !errors.Is(err, sdk.ErrBackoffRetry))

	// Teardown on a closed connection must not hang or leak.
	_ = src.Teardown(ctx)
	is.NoErr(goleak.Find(ignore, goleak.IgnoreAnyFunction("github.com/nats-io/nats.go.(*Conn).waitForExits")))
}

// The async error handler runs on nats.go's callback goroutine. It must never
// block, whether or not Read is consuming errC.
func TestSource_AsyncErrorHandlerDoesNotBlock(t *testing.T) {
	is := is.New(t)

	src := openSource(t, test.TestURL, nil)
	t.Cleanup(func() { _ = src.Teardown(context.Background()) })

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			src.onAsyncError(errors.New("boom"))
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("onAsyncError blocked with a full errC")
	}

	_, err := src.Read(context.Background())
	is.True(err != nil)
	is.True(!errors.Is(err, sdk.ErrBackoffRetry))
}

// A normal open/read/teardown cycle leaves no goroutines behind.
func TestSource_Teardown_NoGoroutineLeak(t *testing.T) {
	is := is.New(t)
	ignore := goleak.IgnoreCurrent()

	src := openSource(t, test.TestURL, nil)
	_, err := src.Read(context.Background())
	is.True(errors.Is(err, sdk.ErrBackoffRetry))
	is.NoErr(src.Teardown(context.Background()))

	var lerr error
	for i := 0; i < 50; i++ { // nats.go exits its loops asynchronously
		if lerr = goleak.Find(ignore); lerr == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	is.NoErr(lerr)
}
