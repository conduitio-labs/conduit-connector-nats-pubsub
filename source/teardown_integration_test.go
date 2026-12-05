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
	"testing"
	"time"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/common"
	"github.com/conduitio-labs/conduit-connector-nats-pubsub/test"
	"github.com/matryer/is"
)

// A graceful stop with messages still buffered must not discard them silently.
// Without the fix Teardown returned nil and the 4 buffered messages vanished.
func TestSource_Teardown_ReportsBufferedMessages(t *testing.T) {
	is := is.New(t)
	ctx := context.Background()
	subject := "teardown_buffered_subj"

	src, err := createTestPubSub(map[string]string{
		ConfigUrls:             test.TestURL,
		ConfigSubject:          subject,
		ConfigAllowMessageLoss: "true",
	})
	is.NoErr(err)

	pub, err := test.GetTestConnection(test.TestURL)
	is.NoErr(err)
	t.Cleanup(pub.Close)
	for i := 0; i < 5; i++ {
		is.NoErr(pub.Publish(subject, []byte("m")))
	}
	is.NoErr(pub.Flush())

	// Wait until all five reached the source's buffer, then read one.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err = src.Read(ctx); err == nil {
			break
		}
		is.True(time.Now().Before(deadline))
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)

	err = src.Teardown(ctx)
	is.True(err != nil)
	is.Equal(common.ErrorCode(err), common.ErrCodeBufferedMessagesDiscarded)
}

func TestSource_Teardown_DrainedBufferIsClean(t *testing.T) {
	is := is.New(t)

	src, err := createTestPubSub(map[string]string{
		ConfigUrls:             test.TestURL,
		ConfigSubject:          "teardown_empty_subj",
		ConfigAllowMessageLoss: "true",
	})
	is.NoErr(err)
	is.NoErr(src.Teardown(context.Background()))
}
