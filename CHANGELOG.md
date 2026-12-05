# Changelog

## Unreleased

### Breaking

- Source and destination now refuse to open unless `allowMessageLoss: true` is set. Open fails with `NATS_PUBSUB_LOSS_NOT_ACCEPTED`. Core NATS pub/sub is at-most-once. The source loses messages published while the pipeline is stopped, restarting or disconnected, messages dropped when its subscription buffer is full (slow consumer), received messages still buffered when the pipeline stops, and, after a crash, records already handed to Conduit that the destination had not durably written. The destination loses records published while no subscriber is connected, to a subscriber the server drops them for, or when the server restarts or a cluster link fails before delivering. A failed `Write` can have delivered part of its batch, so a retry can duplicate records. Migration: add `allowMessageLoss: true` to existing pipelines to keep the old behaviour, or move to [conduit-connector-jetstream](https://github.com/ConduitIO/conduit-connector-jetstream) for at-least-once delivery.
- The source's Teardown now returns `NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED` (and logs the count, even when the connection is already closed) when it discards received messages that were still buffered, instead of dropping them silently. The SDK has no hand-over at Teardown.

### Fixed

- Destination: a publish the server rejects (permissions violation) was dropped silently while `Write` returned success. The destination now registers the connection's async error handler and flushes before `Write` returns; a rejection, an unconfirmed flush or a down connection fails `Write`, and a rejection keeps failing every later `Write`. A record is only acked after the server has it, which also closes the crash-after-`Write` window. Cost: one server round trip per `Write` call.
