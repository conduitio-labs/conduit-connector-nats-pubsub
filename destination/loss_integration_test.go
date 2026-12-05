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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/conduitio-labs/conduit-connector-nats-pubsub/test"
	"github.com/conduitio/conduit-commons/opencdc"
	"github.com/matryer/is"
	"github.com/nats-io/nats.go"
)

func permissionsDestination(t *testing.T, subject string) (*nats.Subscription, func(...string) (int, error)) {
	t.Helper()
	is := is.New(t)

	reader, err := nats.Connect(test.TestURLPermissionsReader)
	is.NoErr(err)
	t.Cleanup(reader.Close)
	sub, err := reader.SubscribeSync(subject)
	is.NoErr(err)
	is.NoErr(reader.Flush())

	d := NewDestination()
	is.NoErr(d.Configure(context.Background(), map[string]string{
		ConfigUrls:             test.TestURLPermissionsWriter,
		ConfigSubject:          subject,
		ConfigAllowMessageLoss: "true",
	}))
	is.NoErr(d.Open(context.Background()))
	t.Cleanup(func() { _ = d.Teardown(context.Background()) })

	return sub, func(payloads ...string) (int, error) {
		recs := make([]opencdc.Record, len(payloads))
		for i, p := range payloads {
			recs[i] = opencdc.Record{Payload: opencdc.Change{After: opencdc.RawData(p)}}
		}
		return d.Write(context.Background(), recs)
	}
}

// A publish the server rejects must not be acked. Without the async error
// handler and the flush, Write returned (1, nil) and the record was dropped
// with a subscriber connected.
func TestDestination_Write_RejectedPublishFails(t *testing.T) {
	is := is.New(t)

	sub, write := permissionsDestination(t, "denied.foo")

	n, err := write("hello")
	is.True(err != nil)
	is.Equal(n, 0)
	is.True(errors.Is(err, nats.ErrPermissionViolation))

	_, err = sub.NextMsg(500 * time.Millisecond)
	is.True(errors.Is(err, nats.ErrTimeout)) // the server really did drop it

	// Sticky: it cannot be attributed to a record, so no later Write is acked.
	n, err = write("again")
	is.True(err != nil)
	is.Equal(n, 0)
	// Refused before publishing, not merely failed again at the flush.
	is.True(strings.Contains(err.Error(), "refusing to publish"))
}

// The flush must not turn a permitted publish into a failure.
func TestDestination_Write_PermittedPublishSucceeds(t *testing.T) {
	is := is.New(t)

	sub, write := permissionsDestination(t, "allowed.foo")

	n, err := write("one", "two")
	is.NoErr(err)
	is.Equal(n, 2)

	for _, want := range []string{"one", "two"} {
		msg, err := sub.NextMsg(2 * time.Second)
		is.NoErr(err)
		is.Equal(string(msg.Data), want)
	}
}

// A publish error mid-batch must report 0 written: the earlier records are
// published but not flushed, so acking them would ack unflushed data. Returning
// the index instead made this return n=1.
func TestDestination_Write_MidBatchErrorAcksNothing(t *testing.T) {
	is := is.New(t)

	conn, err := nats.Connect(test.TestURL)
	is.NoErr(err)
	t.Cleanup(conn.Close)

	d := NewDestination()
	is.NoErr(d.Configure(context.Background(), map[string]string{
		ConfigUrls:             test.TestURL,
		ConfigSubject:          "mid_batch_subj",
		ConfigAllowMessageLoss: "true",
	}))
	is.NoErr(d.Open(context.Background()))
	t.Cleanup(func() { _ = d.Teardown(context.Background()) })

	tooBig := make([]byte, 2<<20) // server max_payload is 1 MiB
	n, err := d.Write(context.Background(), []opencdc.Record{
		{Payload: opencdc.Change{After: opencdc.RawData("ok")}},
		{Payload: opencdc.Change{After: opencdc.RawData(tooBig)}},
	})
	is.True(errors.Is(err, nats.ErrMaxPayload))
	is.Equal(n, 0)
}
