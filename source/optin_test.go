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
	"strings"
	"testing"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/common"
	"github.com/conduitio/conduit-commons/opencdc"
	"github.com/matryer/is"
)

func TestSource_Open_RequiresOptIn(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()

	s := NewSource()
	// allowMessageLoss is not set; the server address is unreachable on
	// purpose: Open must refuse before it connects.
	is.NoErr(s.Configure(ctx, map[string]string{
		ConfigUrls:    "nats://127.0.0.1:1",
		ConfigSubject: "foo",
	}))

	err := s.Open(ctx, opencdc.Position(nil))
	is.True(err != nil)
	is.Equal(common.ErrorCode(err), common.ErrCodeLossNotAccepted)
	is.True(strings.Contains(err.Error(), "stopped, restarting or disconnected"))
	is.True(strings.Contains(err.Error(), "slow consumer"))
	is.True(strings.Contains(err.Error(), "still buffered"))
	is.True(strings.Contains(err.Error(), "NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED"))
	is.True(strings.Contains(err.Error(), "already handed to Conduit that the destination has not durably written"))
	is.True(strings.Contains(err.Error(), "conduit-connector-jetstream"))
	is.True(strings.Contains(err.Error(), "allowMessageLoss"))
}

func TestSource_Open_OptInPassesTheGuard(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()

	s := NewSource()
	is.NoErr(s.Configure(ctx, map[string]string{
		ConfigUrls:             "nats://127.0.0.1:1",
		ConfigSubject:          "foo",
		ConfigAllowMessageLoss: "true",
	}))

	// With the opt-in Open gets past the guard and fails only on the
	// unreachable server. TestSource_Open (integration) covers success.
	err := s.Open(ctx, opencdc.Position(nil))
	is.True(err != nil)
	is.Equal(common.ErrorCode(err), "")
}
