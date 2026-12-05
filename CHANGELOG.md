# Changelog

## Unreleased

### Breaking

- Source and destination now refuse to open unless `allowMessageLoss: true` is set. Open fails with `NATS_PUBSUB_LOSS_NOT_ACCEPTED`. Core NATS pub/sub is at-most-once: the source loses messages published while the pipeline is stopped, restarting or disconnected, messages dropped when its subscription buffer is full (slow consumer), and messages it received but had not handed to Conduit when it crashes; the destination loses records published while no subscriber is connected or the server connection is down, and records Conduit already acked that the client had not flushed when the process crashed. Migration: add `allowMessageLoss: true` to existing pipelines to keep the old behaviour, or move to [conduit-connector-jetstream](https://github.com/ConduitIO/conduit-connector-jetstream) for at-least-once delivery.
