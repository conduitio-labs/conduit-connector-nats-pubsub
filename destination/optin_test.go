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

package destination

import (
	"context"
	"strings"
	"testing"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/common"
	"github.com/matryer/is"
)

func TestDestination_Open_RequiresOptIn(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()

	d := NewDestination()
	is.NoErr(d.Configure(ctx, map[string]string{
		ConfigUrls:    "nats://127.0.0.1:1",
		ConfigSubject: "foo",
	}))

	err := d.Open(ctx)
	is.True(err != nil)
	is.Equal(common.ErrorCode(err), common.ErrCodeLossNotAccepted)
	is.True(strings.Contains(err.Error(), "when no subscriber is connected"))
	is.True(strings.Contains(err.Error(), "subscriber is too slow and the server drops the message"))
	is.True(strings.Contains(err.Error(), "server restarts or a cluster route, gateway or leafnode link fails"))
	is.True(strings.Contains(err.Error(), "rejects (permissions violation)"))
	is.True(strings.Contains(err.Error(), "retry can duplicate records"))
	is.True(strings.Contains(err.Error(), "down or reconnecting fails Write"))
	is.True(strings.Contains(err.Error(), "conduit-connector-jetstream"))
}

func TestDestination_Open_OptInPassesTheGuard(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()

	d := NewDestination()
	is.NoErr(d.Configure(ctx, map[string]string{
		ConfigUrls:             "nats://127.0.0.1:1",
		ConfigSubject:          "foo",
		ConfigAllowMessageLoss: "true",
	}))

	err := d.Open(ctx)
	is.True(err != nil)
	is.Equal(common.ErrorCode(err), "")
}
