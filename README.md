# Conduit Connector NATS PubSub

### General

The [NATS](https://nats.io/) PubSub connector is one of [Conduit](https://github.com/ConduitIO/conduit) plugins. It provides both, a source and a destination NATS PubSub connector.

### Delivery semantics: at-most-once

**This connector loses messages, and it refuses to open unless `allowMessageLoss: true` is set** (error `NATS_PUBSUB_LOSS_NOT_ACCEPTED`).

Core NATS pub/sub delivers a message only to the subscribers connected at the moment it is published. Nothing is stored.

- **Source:**
  - Messages published while the pipeline is stopped, restarting or disconnected are lost. The connector keeps no position and ignores the position passed to Open, so a restart cannot resume.
  - Slow consumer: the connector subscribes with a channel of `bufferSize` messages and sets no pending limit or slow-consumer handler. When the channel is full, nats.go drops the incoming message. nats.go reports it once to the connection's async error handler, which makes the next `Read` fail with `got an async error`. The dropped messages are gone and a restart does not bring them back. Raising `bufferSize` only makes it less likely.
  - A stop discards up to `bufferSize` messages that were already received but not yet read. On Teardown the source unsubscribes first, so nothing new arrives, but the SDK makes no more `Read` calls once Teardown runs (`Source.Teardown`: "there will be no more calls to any other function") and there is no hand-over, so the buffered messages cannot reach Conduit. Teardown logs the count and returns `NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED` instead of dropping them silently. A stop after a slow-consumer error loses the dropped messages plus this buffer.
  - After a crash, every record the source already handed to Conduit that the destination has not durably written is lost. There is no `Ack` and no position, so nothing is redelivered.
- **Destination:** the connector publishes with core NATS publish and flushes before `Write` returns, so the server has every record Conduit acks. Core NATS still delivers only to the subscribers connected when the server receives the message and gives the publisher no delivery acknowledgement.
  - A message published while no subscriber is connected is lost, and Conduit has already acked the record. The same applies to a subscriber that is too slow (the server drops the message for it) and to a server that restarts, or a cluster route, gateway or leafnode link that fails, before delivering.
  - `Write` fails, so the record is not acked and the pipeline stops, when the server rejects a publish (for example a permissions violation, reported as `-ERR 'Permissions Violation for Publish'`), when the flush is not confirmed within 10s, or when the connection is down or reconnecting. A rejection cannot be attributed to a single record, so once one is observed every later `Write` fails. Any failed `Write` can have delivered part of its batch (an earlier record before a mid-batch publish error, or the whole batch when only the flush confirmation timed out), and records published during a reconnect may be delivered later. Conduit nacks the whole batch, so a retry or DLQ can duplicate those records.
  - A graceful stop has nothing left to flush: `Write` already flushed. The cost is one server round trip per `Write` call (per batch).

For at-least-once delivery use [conduit-connector-jetstream](https://github.com/ConduitIO/conduit-connector-jetstream) (NATS JetStream).

Breaking change: pipelines that used this connector before must add `allowMessageLoss: true` to the source and the destination. See [CHANGELOG.md](CHANGELOG.md).

### How to build it

Run `make`.

### Testing

Run `make test` to run all the unit and integration tests, which require Docker and Docker Compose to be installed and running. The command will handle starting and stopping docker containers for you.

## Source

### Connection and authentication

The NATS PubSub connector connects to a NATS server or a cluster with the required parameters `urls`, `subject` and `mode`. If your NATS server has a configured authentication you can pass an authentication details in the connection URL. For example, for a token authentication the url will look like: `nats://mytoken@127.0.0.1:4222`, and for a username/password authentication: `nats://username:password@127.0.0.1:4222`. But if your server is using [NKey](https://docs.nats.io/using-nats/developer/connecting/nkey) or [Credentials file](https://docs.nats.io/using-nats/developer/connecting/creds) for authentication you must configure them via seperate [configuration](#configuration) parameters.

### Receiving messages

The connector listening on a subject receives messages published on that subject. If the connector is stopped and restarted after a while, it will not get the messages which were published meanwhile.

The connector can use the [wildcard](https://docs.nats.io/nats-concepts/subjects#wildcards) tokens such as `*` and `>` to match a single token or to match the tail of a subject.

### Position handling

The position is a random binary marshaled UUIDv4. This is because the NATS PubSub model doesn't persist messages and it's not possible to read messages from a specific position.

### Configuration

The config passed to Configure can contain the following fields.

| name                       | description                                                                                                                                                                                                                                       | required | default                            |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------- | ---------------------------------- |
| `urls`                     | A list of connection URLs joined by comma. Must be a valid URLs.<br />Examples:<br />`nats://127.0.0.1:1222`<br />`nats://127.0.0.1:1222,nats://127.0.0.1:1223`<br />`nats://myname:password@127.0.0.1:4222`<br />`nats://mytoken@127.0.0.1:4222` | **true** |                                    |
| `subject`                  | A name of a subject from which or to which the connector should read write.                                                                                                                                                                       | **true** |                                    |
| `connectionName`           | Optional connection name which will come in handy when it comes to monitoring                                                                                                                                                                     | false    | `conduit-connection-<random_uuid>` |
| `nkeyPath`                 | A path pointed to a [NKey](https://docs.nats.io/using-nats/developer/connecting/nkey) pair. Must be a valid file path. Required if your NATS server is using NKey authentication.                                                                 | false    |                                    |
| `credentialsFilePath`      | A path pointed to a [credentials file](https://docs.nats.io/using-nats/developer/connecting/creds). Must be a valid file path. Required if your NATS server is using file credentials authentication.                                             | false    |                                    |
| `tls.clientCertPath`       | A path pointed to a TLS client certificate, must be present if tls.clientPrivateKeyPath field is also present. Must be a valid file path. Required if your NATS server is using TLS.                                                              | false    |                                    |
| `tls.clientPrivateKeyPath` | A path pointed to a TLS client private key, must be present if tls.clientCertPath field is also present. Must be a valid file path. Required if your NATS server is using TLS.                                                                    | false    |                                    |
| `tls.rootCACertPath`       | A path pointed to a TLS root certificate, provide if you want to verify server’s identity. Must be a valid file path                                                                                                                              | false    |                                    |
| `maxReconnects`            | Sets the number of NATS server reconnect attempts that will be tried before giving up. If negative, then it will never give up trying to reconnect.                                                                                               | false    | `5`                                |
| `reconnectWait`            | Sets the time to backoff after attempting a reconnect to a NATS server that the connector was already connected to previously.                                                                                                                    | false    | `5s`                               |
| `bufferSize`               | A buffer size for consumed messages. It must be set to avoid the [slow consumers](https://docs.nats.io/running-a-nats-service/nats_admin/slow_consumers) problem. Minimum allowed value is `64`                                                   | false    | `1024`                             |
| `allowMessageLoss`         | Must be `true` to open the connector: core NATS pub/sub is at-most-once and loses messages (see [Delivery semantics](#delivery-semantics-at-most-once)). Without it Open fails with `NATS_PUBSUB_LOSS_NOT_ACCEPTED`. | **true** (in practice) | `false`                            |

## Destination

### Sending messages

The connector sends message synchronously, one by one.

### Configuration

The config passed to Configure can contain the following fields.

| name                       | description                                                                                                                                                                                                                                       | required | default                            |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------- | ---------------------------------- |
| `urls`                     | A list of connection URLs joined by comma. Must be a valid URLs.<br />Examples:<br />`nats://127.0.0.1:1222`<br />`nats://127.0.0.1:1222,nats://127.0.0.1:1223`<br />`nats://myname:password@127.0.0.1:4222`<br />`nats://mytoken@127.0.0.1:4222` | **true** |                                    |
| `subject`                  | A name of a subject from which or to which the connector should read write.                                                                                                                                                                       | **true** |                                    |
| `connectionName`           | Optional connection name which will come in handy when it comes to monitoring                                                                                                                                                                     | false    | `conduit-connection-<random_uuid>` |
| `nkeyPath`                 | A path pointed to a [NKey](https://docs.nats.io/using-nats/developer/connecting/nkey) pair. Must be a valid file path. Required if your NATS server is using NKey authentication.                                                                 | false    |                                    |
| `credentialsFilePath`      | A path pointed to a [credentials file](https://docs.nats.io/using-nats/developer/connecting/creds). Must be a valid file path. Required if your NATS server is using file credentials authentication.                                             | false    |                                    |
| `tls.clientCertPath`       | A path pointed to a TLS client certificate, must be present if tls.clientPrivateKeyPath field is also present. Must be a valid file path. Required if your NATS server is using TLS.                                                              | false    |                                    |
| `tls.clientPrivateKeyPath` | A path pointed to a TLS client private key, must be present if tls.clientCertPath field is also present. Must be a valid file path. Required if your NATS server is using TLS.                                                                    | false    |                                    |
| `tls.rootCACertPath`       | A path pointed to a TLS root certificate, provide if you want to verify server’s identity. Must be a valid file path                                                                                                                              | false    |                                    |
| `maxReconnects`            | Sets the number of NATS server reconnect attempts that will be tried before giving up. If negative, then it will never give up trying to reconnect.                                                                                               | false    | `5`                                |
| `reconnectWait`            | Sets the time to backoff after attempting a reconnect to a NATS server that the connector was already connected to previously.                                                                                                                    | false    | `5s`                               |
| `allowMessageLoss`         | Must be `true` to open the connector: core NATS pub/sub is at-most-once and loses messages (see [Delivery semantics](#delivery-semantics-at-most-once)). Without it Open fails with `NATS_PUBSUB_LOSS_NOT_ACCEPTED`. | **true** (in practice) | `false`                            |
