/*
 * Copyright (C) 2016 Red Hat, Inc.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy ofthe License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specificlanguage governing permissions and
 * limitations under the License.
 *
 */

package graph

import (
	"errors"
	"fmt"
	"sync/atomic"

	etcd "github.com/skydive-project/skydive/graffiti/etcd/client"
	"github.com/skydive-project/skydive/graffiti/filters"
	"github.com/skydive-project/skydive/graffiti/service"
)

// Define the running cache mode, memory and/or persistent
const (
	CacheOnlyMode int = iota
	DefaultMode
)

// Cachebackend graph errors
var (
	ErrCacheBackendModeUnknown = errors.New("Cache backend mode unknown")
)

// CachedBackend describes a cache mechanism in memory and/or persistent database
type CachedBackend struct {
	host           string
	serviceType    service.Type
	memory         *MemoryBackend
	persistent     PersistentBackend
	cacheMode      atomic.Value
	listeners      []PersistentBackendListener
	masterElection etcd.MasterElection
	startErr       error
}

// SetMode set cache mode
func (c *CachedBackend) SetMode(mode int) {
	c.cacheMode.Store(mode)
}

// NodeAdded same the node in the cache
func (c *CachedBackend) NodeAdded(n *Node) error {
	mode := c.cacheMode.Load()

	if err := c.memory.NodeAdded(n); err != nil {
		return err
	}

	if mode != CacheOnlyMode && c.persistent != nil {
		if err := c.persistent.NodeAdded(n); err != nil {
			return err
		}
	}

	return nil
}

// NodeDeleted Delete the node in the cache
func (c *CachedBackend) NodeDeleted(n *Node) error {
	mode := c.cacheMode.Load()

	if err := c.memory.NodeDeleted(n); err != nil {
		return err
	}

	if mode != CacheOnlyMode && c.persistent != nil {
		if err := c.persistent.NodeDeleted(n); err != nil {
			return err
		}
	}

	return nil
}

// GetNode retrieve a node from the cache within a time slice
func (c *CachedBackend) GetNode(i Identifier, t Context) []*Node {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetNode(i, t)
	}

	return c.persistent.GetNode(i, t)
}

// GetNodesFromIDs retrieve the list of nodes for the list of identifiers from the cache within a time slice
func (c *CachedBackend) GetNodesFromIDs(i []Identifier, t Context) []*Node {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetNodesFromIDs(i, t)
	}

	return c.persistent.GetNodesFromIDs(i, t)
}

// GetNodeEdges retrieve a list of edges from a node within a time slice, matching metadata
func (c *CachedBackend) GetNodeEdges(n *Node, t Context, m ElementMatcher) (edges []*Edge) {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetNodeEdges(n, t, m)
	}

	return c.persistent.GetNodeEdges(n, t, m)
}

// GetNodesEdges return the list of all edges for a list of nodes within time slice, matching metadata
func (c *CachedBackend) GetNodesEdges(n []*Node, t Context, m ElementMatcher) (edges []*Edge) {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetNodesEdges(n, t, m)
	}

	return c.persistent.GetNodesEdges(n, t, m)
}

// EdgeAdded add an edge in the cache
func (c *CachedBackend) EdgeAdded(e *Edge) error {
	mode := c.cacheMode.Load()

	if err := c.memory.EdgeAdded(e); err != nil {
		return err
	}

	if mode != CacheOnlyMode && c.persistent != nil {
		if err := c.persistent.EdgeAdded(e); err != nil {
			return err
		}
	}

	return nil
}

// EdgeDeleted delete an edge in the cache
func (c *CachedBackend) EdgeDeleted(e *Edge) error {
	mode := c.cacheMode.Load()

	if err := c.memory.EdgeDeleted(e); err != nil {
		return err
	}

	if mode != CacheOnlyMode && c.persistent != nil {
		if err := c.persistent.EdgeDeleted(e); err != nil {
			return err
		}
	}

	return nil
}

// GetEdge retrieve an edge within a time slice
func (c *CachedBackend) GetEdge(i Identifier, t Context) []*Edge {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetEdge(i, t)
	}

	return c.persistent.GetEdge(i, t)
}

// GetEdgeNodes retrieve a list of nodes from an edge within a time slice, matching metadata
func (c *CachedBackend) GetEdgeNodes(e *Edge, t Context, parentMetadata, childMetadata ElementMatcher) ([]*Node, []*Node) {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetEdgeNodes(e, t, parentMetadata, childMetadata)
	}

	return c.persistent.GetEdgeNodes(e, t, parentMetadata, childMetadata)
}

// MetadataUpdated updates metadata
func (c *CachedBackend) MetadataUpdated(i interface{}) error {
	mode := c.cacheMode.Load()

	if err := c.memory.MetadataUpdated(i); err != nil {
		return err
	}

	if mode != CacheOnlyMode && c.persistent != nil {
		if err := c.persistent.MetadataUpdated(i); err != nil {
			return err
		}
	}
	return nil
}

// GetNodes returns a list of nodes with a time slice, matching metadata
func (c *CachedBackend) GetNodes(t Context, m ElementMatcher) []*Node {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetNodes(t, m)
	}

	return c.persistent.GetNodes(t, m)
}

// GetEdges returns a list of edges with a time slice, matching metadata
func (c *CachedBackend) GetEdges(t Context, m ElementMatcher) []*Edge {
	mode := c.cacheMode.Load()

	if t.TimeSlice == nil || mode == CacheOnlyMode || c.persistent == nil {
		return c.memory.GetEdges(t, m)
	}
	return c.persistent.GetEdges(t, m)
}

// IsHistorySupported returns whether the persistent backend supports history
func (c *CachedBackend) IsHistorySupported() bool {
	return c.persistent != nil && c.persistent.IsHistorySupported()
}

// OnStarted implements PersistentBackendListener interface
func (c *CachedBackend) OnStarted() {
	c.startErr = nil
	if c.persistent != nil && c.masterElection.IsMaster() {
		regexFilter, _ := filters.NewRegexFilter("Origin", string(c.serviceType)+"\\..*")
		originFilter := &filters.Filter{RegexFilter: regexFilter}

		if err := c.persistent.FlushElements(NewElementFilter(originFilter)); err != nil {
			c.startErr = fmt.Errorf("flush persistent graph: %w", err)
			return
		}

		g := NewGraph(c.host, c.memory, Origin(c.host, c.serviceType))
		elementFilter := NewElementFilter(filters.NewNotFilter(originFilter))
		if err := c.persistent.Sync(g, elementFilter); err != nil {
			c.startErr = fmt.Errorf("synchronize persistent graph: %w", err)
			return
		}
	}

	for _, listener := range c.listeners {
		listener.OnStarted()
	}
}

// Start the Backend
func (c *CachedBackend) Start() error {
	c.masterElection.StartAndWait()

	if c.persistent != nil {
		// Both persistent backends call OnStarted synchronously from Start.
		if err := c.persistent.Start(); err != nil {
			return err
		}
		return c.startErr
	} else {
		for _, listener := range c.listeners {
			listener.OnStarted()
		}
	}
	return nil
}

// Stop the backend
func (c *CachedBackend) Stop() {
	if c.persistent != nil {
		c.persistent.Stop()
	}
}

// AddListener registers a listener to the cached backend
func (c *CachedBackend) AddListener(listener PersistentBackendListener) {
	c.listeners = append(c.listeners, listener)
}

// NewCachedBackend creates new graph cache mechanism
func NewCachedBackend(persistent PersistentBackend, electionService etcd.MasterElectionService, host string, serviceType service.Type) (*CachedBackend, error) {
	memory, err := NewMemoryBackend()
	if err != nil {
		return nil, err
	}

	sb := &CachedBackend{
		host:           host,
		serviceType:    serviceType,
		persistent:     persistent,
		memory:         memory,
		masterElection: electionService.NewElection("/elections/cachedbackend-persistent"),
	}

	sb.cacheMode.Store(DefaultMode)

	if persistent != nil {
		persistent.AddListener(sb)
	}

	return sb, nil
}
