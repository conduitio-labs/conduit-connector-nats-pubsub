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

package common

import (
	"time"

	"github.com/google/uuid"
)

// Config contains configurable values
// shared between source and destination NATS PubSub connector.
type Config struct {
	// A comma-separated list of connection URLs pointing to NATS instances.
	URLs []string `json:"urls" validate:"required"`
	// The name of a subject which the connector should use to read/write records.
	Subject string `json:"subject" validate:"required"`
	// Optional connection name (can come in handy when it comes to monitoring).
	ConnectionName string `json:"connectionName"`
	// A path pointed to a NKey pair.
	NKeyPath string `json:"nkeyPath"`
	// A path pointed to a credentials file.
	CredentialsFilePath string `json:"credentialsFilePath"`
	// Sets the number of reconnect attempts that will be tried before giving up.
	// If negative, it will never give up trying to reconnect.
	MaxReconnects int `json:"maxReconnects" default:"5"`
	// Sets the time to backoff after attempting a reconnect to a server that we
	// were already connected to previously, formatted as a time.Duration string.
	ReconnectWait time.Duration `json:"reconnectWait" default:"5s"`

	// Accepts that core NATS pub/sub is at-most-once and loses messages.
	// Source: messages published while the pipeline is stopped, restarting or
	// disconnected; messages dropped when the subscription buffer is full
	// (slow consumer); received messages still buffered when the pipeline
	// stops (Teardown discards them and fails with
	// NATS_PUBSUB_BUFFERED_MESSAGES_DISCARDED); after a crash, records
	// already handed to Conduit that the destination has not durably written.
	// Destination: records published while no subscriber is connected, to a
	// slow subscriber the server drops them for, or lost when the server
	// restarts or a cluster link fails before delivering; a publish the server
	// rejects or a down connection fails Write instead of being acked. A
	// failed Write may still have delivered part of its batch, so a retry can
	// duplicate records. Open fails with
	// NATS_PUBSUB_LOSS_NOT_ACCEPTED unless this is true. Use
	// conduit-connector-jetstream for at-least-once delivery.
	AllowMessageLoss bool `json:"allowMessageLoss" default:"false"`

	TLS TLSConfig `json:"tls"`
}

type TLSConfig struct {
	// A path pointed to a TLS client certificate, must be present if
	// tls.clientPrivateKeyPath field is also present.
	ClientCertPath string `json:"clientCertPath"`
	// A path pointed to a TLS client private key, must be present if
	// tls.clientCertPath field is also present.
	ClientPrivateKeyPath string `json:"clientPrivateKeyPath"`
	// A path pointed to a TLS root certificate, provide it if you want to verify
	// the server's identity.
	RootCACertPath string `json:"rootCACertPath"`
}

func (c *Config) GetConnectionName() string {
	if c.ConnectionName == "" {
		c.ConnectionName = GenerateConnectionName()
	}
	return c.ConnectionName
}

const (
	// DefaultConnectionNamePrefix is the default connection name prefix.
	DefaultConnectionNamePrefix = "conduit-connection-"
)

// GenerateConnectionName generates a random connection name.
// The connection name will be made up of the default connection name and a random UUID.
func GenerateConnectionName() string {
	return DefaultConnectionNamePrefix + uuid.New().String()
}
