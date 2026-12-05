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

package pubsub

import (
	"errors"
	"testing"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/common"
	"github.com/matryer/is"
	"github.com/nats-io/nats.go"
)

func TestIterator_Stop_ReportsBufferedMessages(t *testing.T) {
	is := is.New(t)

	messages := make(chan *nats.Msg, 8)
	for i := 0; i < 3; i++ {
		messages <- &nats.Msg{Data: []byte("x")}
	}

	err := (&Iterator{messages: messages}).Stop()

	var discarded *common.BufferedMessagesDiscardedError
	is.True(errors.As(err, &discarded))
	is.Equal(discarded.Count, 3)
	is.Equal(common.ErrorCode(err), common.ErrCodeBufferedMessagesDiscarded)
}

func TestIterator_Stop_EmptyBufferIsClean(t *testing.T) {
	is := is.New(t)
	is.NoErr((&Iterator{messages: make(chan *nats.Msg, 8)}).Stop())
}
