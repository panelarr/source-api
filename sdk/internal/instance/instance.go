// SPDX-License-Identifier: Apache-2.0

// Package instance keeps what one served plugin needs to tell whether a
// caller still means this run of it.
package instance

import (
	"context"
	"sync"

	"google.golang.org/protobuf/proto"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
)

// Current is the instance ID given in the latest Health answer. The zero
// value has given none and is ready to use.
type Current struct {
	mu    sync.Mutex
	begun uint64 // Health calls begun
	from  uint64 // the call id came from
	id    string
}

// Health calls health, fills in own when the plugin set no ID of its own, and
// makes the ID of the answer the current one, unless a call that began later
// has been answered already.
func (c *Current) Health(ctx context.Context, req *sourcev1.HealthRequest, own string,
	health func(context.Context, *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error),
) (*sourcev1.HealthResponse, error) {
	c.mu.Lock()
	c.begun++
	call := c.begun
	c.mu.Unlock()

	res, err := health(ctx, req)
	if err != nil || res == nil {
		return res, err
	}
	if res.GetInstanceId() == "" {
		// A copy: the plugin may answer with the same message every time.
		res = proto.Clone(res).(*sourcev1.HealthResponse)
		res.InstanceId = own
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if call > c.from {
		c.from, c.id = call, res.GetInstanceId()
	}
	return res, nil
}

// Allows reports whether a call may run. expected holds the values the caller
// sent in the header: none means no check, otherwise each of them must be the
// current ID.
func (c *Current) Allows(expected []string) bool {
	if len(expected) == 0 {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range expected {
		if id == "" || id != c.id {
			return false
		}
	}
	return true
}
