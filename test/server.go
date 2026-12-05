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

package test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// natsImage matches test/docker-compose.yml.
const natsImage = "nats:2.10.20-alpine3.20"

// Server is a throwaway nats-server a test can stop at will.
type Server struct {
	// URL is the client URL of the server.
	URL string

	id string
}

// StartServer runs a nats-server container on a random local port and waits
// until it accepts connections. The container is removed on test cleanup.
func StartServer(t *testing.T) *Server {
	t.Helper()

	out, err := exec.CommandContext(context.Background(), "docker", "run", "-d", "--rm", "-p", "127.0.0.1::4222", natsImage).CombinedOutput()
	if err != nil {
		t.Fatalf("start nats container: %v: %s", err, out)
	}

	srv := &Server{id: strings.TrimSpace(string(out))}
	t.Cleanup(srv.Stop)

	port, err := exec.CommandContext(context.Background(), "docker", "port", srv.id, "4222/tcp").Output() //nolint:gosec // id comes from docker run
	if err != nil {
		t.Fatalf("get nats container port: %v", err)
	}
	// "127.0.0.1:49153", possibly followed by an IPv6 line.
	addr := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	srv.URL = "nats://" + addr

	deadline := time.Now().Add(30 * time.Second)
	for {
		conn, err := nats.Connect(srv.URL)
		if err == nil {
			conn.Close()

			return srv
		}
		if time.Now().After(deadline) {
			t.Fatalf("nats container not ready: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Stop kills and removes the container. It is safe to call more than once.
func (s *Server) Stop() {
	_ = exec.CommandContext(context.Background(), "docker", "rm", "-f", s.id).Run() //nolint:gosec // id comes from docker run
}
