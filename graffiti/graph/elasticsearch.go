//go:generate go run github.com/mailru/easyjson/easyjson $GOFILE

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
	"encoding/json"
	"fmt"

	"github.com/olivere/elastic/v7"

	etcd "github.com/skydive-project/skydive/graffiti/etcd/client"
	"github.com/skydive-project/skydive/graffiti/filters"
	"github.com/skydive-project/skydive/graffiti/logging"
	es "github.com/skydive-project/skydive/graffiti/storage/elasticsearch"
)

// graphElementMapping  elasticsearch db mapping scheme
const graphElementMapping = `
{
	"dynamic_templates": [
		{
			"strings": {
				"path_match": "*",
				"match_mapping_type": "string",
				"mapping": {
					"type": "keyword"
				}
			}
		},
		{
			"archivedat": {
				"match": "ArchivedAt",
				"mapping": {
					"type": "date",
					"format": "epoch_millis"
				}
			}
		},
		{
			"updatedat": {
				"match": "UpdatedAt",
				"mapping": {
					"type": "date",
					"format": "epoch_millis"
				}
			}
		},
		{
			"createdat": {
				"match": "CreatedAt",
				"mapping": {
					"type": "date",
					"format": "epoch_millis"
				}
			}
		},
		{
			"deletedat": {
				"match":"DeletedAt",
				"mapping": {
					"type": "date",
					"format": "epoch_millis"
				}
			}
		}
	]
}
`

const (
	nodeType = "node"
	edgeType = "edge"
	// maxClauseCount limit the number of clauses in one query to ES
	maxClauseCount = 512
)

// ElasticSearchBackend describes a persistent backend based on ElasticSearch
type ElasticSearchBackend struct {
	client       es.ClientInterface
	prevRevision map[Identifier]*rawData
	liveIndex    es.Index
	archiveIndex es.Index
	logger       logging.Logger
	listeners    []PersistentBackendListener
	indexPrefix  string
}

// TimedSearchQuery describes a search query within a time slice and metadata filters
type TimedSearchQuery struct {
	filters.SearchQuery
	TimeFilter    *filters.Filter
	ElementFilter *filters.Filter
}

// easyjson:json
type rawData struct {
	Type       string `json:"_Type,omitempty"`
	ID         string
	Host       string
	Origin     string
	CreatedAt  int64
	UpdatedAt  int64
	Metadata   json.RawMessage
	Revision   int64
	DeletedAt  int64  `json:"DeletedAt,omitempty"`
	ArchivedAt int64  `json:"ArchivedAt,omitempty"`
	Parent     string `json:"Parent,omitempty"`
	Child      string `json:"Child,omitempty"`
}

func normalizeKey(key string) string {
	if key[0] == '@' {
		return key[1:]
	}
	return MetadataPrefix + key
}

func graphElementToRaw(typ string, e *graphElement) (*rawData, error) {
	data, err := json.Marshal(e.Metadata)
	if err != nil {
		return nil, fmt.Errorf("Error while adding graph element %s: %s", e.ID, err)
	}

	raw := &rawData{
		Type:      typ,
		ID:        string(e.ID),
		Host:      e.Host,
		Origin:    e.Origin,
		CreatedAt: e.CreatedAt.UnixMilli(),
		UpdatedAt: e.UpdatedAt.UnixMilli(),
		Metadata:  json.RawMessage(data),
		Revision:  e.Revision,
	}

	if !e.DeletedAt.IsZero() {
		raw.DeletedAt = e.DeletedAt.UnixMilli()
	}

	return raw, nil
}

func nodeToRaw(n *Node) (*rawData, error) {
	return graphElementToRaw(nodeType, &n.graphElement)
}

func edgeToRaw(e *Edge) (*rawData, error) {
	raw, err := graphElementToRaw(edgeType, &e.graphElement)
	if err != nil {
		return nil, err
	}
	raw.Parent = string(e.Parent)
	raw.Child = string(e.Child)
	return raw, nil
}

func (b *ElasticSearchBackend) archive(raw *rawData, at Time) error {
	raw.ArchivedAt = at.UnixMilli()

	data, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("Error while adding graph element %s: %s", raw.ID, err)
	}

	if err := b.client.BulkIndex(b.archiveIndex, "", json.RawMessage(data)); err != nil {
		return fmt.Errorf("Error while archiving %v: %s", raw, err)
	}
	return nil
}

func (b *ElasticSearchBackend) indexNode(n *Node) error {
	raw, err := nodeToRaw(n)
	if err != nil {
		return fmt.Errorf("Error while adding node %s: %s", n.ID, err)
	}

	data, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("Error while adding node %s: %s", n.ID, err)
	}

	if err := b.client.BulkIndex(b.liveIndex, string(n.ID), json.RawMessage(data)); err != nil {
		return fmt.Errorf("Error while adding node %s: %s", n.ID, err)
	}
	b.prevRevision[n.ID] = raw

	return nil
}

// NodeAdded add a node
func (b *ElasticSearchBackend) NodeAdded(n *Node) error {
	return b.indexNode(n)
}

// NodeDeleted delete a node
func (b *ElasticSearchBackend) NodeDeleted(n *Node) error {
	raw, err := nodeToRaw(n)
	if err != nil {
		return fmt.Errorf("Error while deleting node %s: %s", n.ID, err)
	}

	err = b.archive(raw, n.DeletedAt)

	if errBulk := b.client.BulkDelete(b.liveIndex, string(n.ID)); err != nil {
		err = fmt.Errorf("Error while deleting node %s: %s", n.ID, errBulk)
	}

	delete(b.prevRevision, n.ID)

	return err
}

// GetNode get a node within a time slice
func (b *ElasticSearchBackend) GetNode(i Identifier, t Context) []*Node {
	nodes := b.searchNodes(&TimedSearchQuery{
		SearchQuery: filters.SearchQuery{
			Filter: filters.NewTermStringFilter("ID", string(i)),
			Sort:   true,
			SortBy: "Revision",
		},
		TimeFilter: getTimeFilter(t.TimeSlice),
	}, false)

	if len(nodes) > 1 && t.TimePoint {
		return []*Node{nodes[len(nodes)-1]}
	}

	return nodes
}

// GetNodesFromIDs get the list of nodes for the list of identifiers within a time slice
func (b *ElasticSearchBackend) GetNodesFromIDs(identifiersList []Identifier, t Context) []*Node {
	if len(identifiersList) == 0 {
		return []*Node{}
	}

	// ES default max number of clauses is set by default to 1024
	// https://www.elastic.co/guide/en/elasticsearch/reference/current/search-settings.html
	// Group queries in a maximum of half of the max.
	// Other filters (time), will be also in the query.
	identifiersBatch := batchIdentifiers(identifiersList, maxClauseCount)

	nodes := []*Node{}

	for _, idList := range identifiersBatch {
		identifiersFilter := []*filters.Filter{}
		for _, i := range idList {
			identifiersFilter = append(identifiersFilter, filters.NewTermStringFilter("ID", string(i)))
		}
		identifiersORFilter := filters.NewOrFilter(identifiersFilter...)

		nodes = append(nodes, b.searchNodes(&TimedSearchQuery{
			SearchQuery: filters.SearchQuery{
				Filter: identifiersORFilter,
				Sort:   true,
				SortBy: "Revision",
			},
			TimeFilter: getTimeFilter(t.TimeSlice),
		}, false)...)
	}

	if len(nodes) > 1 && t.TimePoint {
		return []*Node{nodes[len(nodes)-1]}
	}

	return nodes
}

func (b *ElasticSearchBackend) indexEdge(e *Edge) error {
	raw, err := edgeToRaw(e)
	if err != nil {
		return fmt.Errorf("Error while adding edge %s: %s", e.ID, err)
	}

	data, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("Error while adding edge %s: %s", e.ID, err)
	}

	if err := b.client.BulkIndex(b.liveIndex, string(e.ID), json.RawMessage(data)); err != nil {
		return fmt.Errorf("Error while indexing edge %s: %s", e.ID, err)
	}
	b.prevRevision[e.ID] = raw

	return nil
}

// EdgeAdded add an edge in the database
func (b *ElasticSearchBackend) EdgeAdded(e *Edge) error {
	return b.indexEdge(e)
}

// EdgeDeleted delete an edge in the database
func (b *ElasticSearchBackend) EdgeDeleted(e *Edge) error {
	raw, err := edgeToRaw(e)
	if err != nil {
		return fmt.Errorf("Error while deleting edge %s: %s", e.ID, err)
	}

	err = b.archive(raw, e.DeletedAt)

	if errBulk := b.client.BulkDelete(b.liveIndex, string(e.ID)); err != nil {
		err = fmt.Errorf("Error while deleting edge %s: %s", e.ID, errBulk)
	}

	delete(b.prevRevision, e.ID)

	return err
}

// GetEdge get an edge within a time slice
func (b *ElasticSearchBackend) GetEdge(i Identifier, t Context) []*Edge {
	edges := b.searchEdges(&TimedSearchQuery{
		SearchQuery: filters.SearchQuery{
			Filter: filters.NewTermStringFilter("ID", string(i)),
			Sort:   true,
			SortBy: "Revision",
		},
		TimeFilter: getTimeFilter(t.TimeSlice),
	}, false)

	if len(edges) > 1 && t.TimePoint {
		return []*Edge{edges[len(edges)-1]}
	}

	return edges
}

// MetadataUpdated updates a node metadata in the database
func (b *ElasticSearchBackend) MetadataUpdated(i interface{}) error {
	var err error

	switch i := i.(type) {
	case *Node:
		obj := b.prevRevision[i.ID]
		if obj == nil {
			return fmt.Errorf("Unable to update an unkwown node: %s", i.ID)
		}

		if err := b.archive(obj, i.UpdatedAt); err != nil {
			return err
		}

		err = b.indexNode(i)
	case *Edge:
		obj := b.prevRevision[i.ID]
		if obj == nil {
			return fmt.Errorf("Unable to update an unkwown edge: %s", i.ID)
		}

		if err := b.archive(obj, i.UpdatedAt); err != nil {
			return err
		}

		err = b.indexEdge(i)
	}

	return err
}

// Query streams node or edge hits and closes the channel on completion.
func (b *ElasticSearchBackend) Query(typ string, tsq *TimedSearchQuery, scrollAPI bool, hits chan<- *elastic.SearchHit) {
	if err := b.query(typ, tsq, scrollAPI, hits); err != nil {
		b.logger.Errorf("Failed to query Elasticsearch for %s: %v", typ, err)
	}
}

func (b *ElasticSearchBackend) query(typ string, tsq *TimedSearchQuery, scrollAPI bool, hits chan<- *elastic.SearchHit) error {
	defer close(hits)

	fltrs := []elastic.Query{
		es.FormatFilter(filters.NewTermStringFilter("_Type", typ), nil),
	}

	if tf := es.FormatFilter(tsq.TimeFilter, nil); tf != nil {
		fltrs = append(fltrs, tf)
	}

	if f := es.FormatFilter(tsq.Filter, nil); f != nil {
		fltrs = append(fltrs, f)
	}

	if mf := es.FormatFilter(tsq.ElementFilter, normalizeKey); mf != nil {
		fltrs = append(fltrs, mf)
	}

	mustQuery := elastic.NewBoolQuery().Must(fltrs...)

	if scrollAPI {
		return b.client.Scroll(hits, mustQuery, tsq.SearchQuery, b.liveIndex.Alias(b.indexPrefix), b.archiveIndex.IndexWildcard(b.indexPrefix))
	}
	out, err := b.client.Search(mustQuery, tsq.SearchQuery, b.liveIndex.Alias(b.indexPrefix), b.archiveIndex.IndexWildcard(b.indexPrefix))
	if err != nil {
		return err
	}
	for _, h := range out.Hits.Hits {
		hits <- h
	}
	return nil
}

// Closing hits alone cannot distinguish an empty index from a failed scroll.
func searchElements[T Node | Edge](b *ElasticSearchBackend, typ string, tsq *TimedSearchQuery, scrollAPI bool) ([]*T, error) {
	hits := make(chan *elastic.SearchHit, 100)
	done := make(chan error, 1)
	go func() {
		done <- b.query(typ, tsq, scrollAPI, hits)
	}()

	var elements []*T
	var decodeErr error
	// Always drain the producer, even if an earlier hit could not be decoded.
	for hit := range hits {
		var element T
		if err := json.Unmarshal(hit.Source, &element); err != nil {
			if decodeErr == nil {
				decodeErr = fmt.Errorf("decode %s %q: %w", typ, hit.Id, err)
			}
			continue
		}
		elements = append(elements, &element)
	}
	if err := <-done; err != nil {
		return nil, err
	}
	return elements, decodeErr
}

func (b *ElasticSearchBackend) searchNodes(tsq *TimedSearchQuery, scrollAPI bool) []*Node {
	nodes, err := searchElements[Node](b, nodeType, tsq, scrollAPI)
	if err != nil {
		b.logger.Errorf("Failed to read Elasticsearch nodes: %v", err)
	}
	return nodes
}

func (b *ElasticSearchBackend) searchEdges(tsq *TimedSearchQuery, scrollAPI bool) []*Edge {
	edges, err := searchElements[Edge](b, edgeType, tsq, scrollAPI)
	if err != nil {
		b.logger.Errorf("Failed to read Elasticsearch edges: %v", err)
	}
	return edges
}

// GetEdges returns a list of edges within time slice, matching metadata
func (b *ElasticSearchBackend) GetEdges(t Context, m ElementMatcher) []*Edge {
	var filter *filters.Filter
	if m != nil {
		f, err := m.Filter()
		if err != nil {
			return []*Edge{}
		}
		filter = f
	}

	var searchQuery filters.SearchQuery
	if !t.TimePoint {
		searchQuery = filters.SearchQuery{Sort: true, SortBy: "UpdatedAt"}
	}

	edges := b.searchEdges(&TimedSearchQuery{
		SearchQuery:   searchQuery,
		TimeFilter:    getTimeFilter(t.TimeSlice),
		ElementFilter: filter,
	}, false)

	if t.TimePoint {
		edges = dedupEdges(edges)
	}

	return edges
}

// GetNodes returns a list of nodes within time slice, matching metadata
func (b *ElasticSearchBackend) GetNodes(t Context, m ElementMatcher) []*Node {
	var filter *filters.Filter
	if m != nil {
		f, err := m.Filter()
		if err != nil {
			return []*Node{}
		}
		filter = f
	}

	var searchQuery filters.SearchQuery
	if !t.TimePoint {
		searchQuery = filters.SearchQuery{Sort: true, SortBy: "UpdatedAt"}
	}

	nodes := b.searchNodes(&TimedSearchQuery{
		SearchQuery:   searchQuery,
		TimeFilter:    getTimeFilter(t.TimeSlice),
		ElementFilter: filter,
	}, false)

	if len(nodes) > 1 && t.TimePoint {
		nodes = dedupNodes(nodes)
	}

	return nodes
}

// GetEdgeNodes returns the parents and child nodes of an edge within time slice, matching metadatas
func (b *ElasticSearchBackend) GetEdgeNodes(e *Edge, t Context, parentMetadata, childMetadata ElementMatcher) (parents []*Node, children []*Node) {
	for _, parent := range b.GetNode(e.Parent, t) {
		if parent.MatchMetadata(parentMetadata) {
			parents = append(parents, parent)
		}
	}

	for _, child := range b.GetNode(e.Child, t) {
		if child.MatchMetadata(childMetadata) {
			children = append(children, child)
		}
	}

	return
}

// GetNodeEdges returns a list of a node edges within time slice
func (b *ElasticSearchBackend) GetNodeEdges(n *Node, t Context, m ElementMatcher) (edges []*Edge) {
	var filter *filters.Filter
	if m != nil {
		f, err := m.Filter()
		if err != nil {
			return []*Edge{}
		}
		filter = f
	}

	var searchQuery filters.SearchQuery
	if !t.TimePoint {
		searchQuery = filters.SearchQuery{Sort: true, SortBy: "UpdatedAt"}
	}
	searchQuery.Filter = NewFilterForEdge(n.ID, n.ID)

	edges = b.searchEdges(&TimedSearchQuery{
		SearchQuery:   searchQuery,
		TimeFilter:    getTimeFilter(t.TimeSlice),
		ElementFilter: filter,
	}, false)

	if len(edges) > 1 && t.TimePoint {
		edges = dedupEdges(edges)
	}

	return
}

// GetNodesEdges return the list of all edges for a list of nodes within time slice
func (b *ElasticSearchBackend) GetNodesEdges(nodeList []*Node, t Context, m ElementMatcher) (edges []*Edge) {
	if len(nodeList) == 0 {
		return []*Edge{}
	}

	// See comment at GetNodesFromIDs
	// As we are adding two operations per item, make small batches
	nodesBatch := batchNodes(nodeList, maxClauseCount/2)

	for _, nList := range nodesBatch {
		var filter *filters.Filter
		if m != nil {
			f, err := m.Filter()
			if err != nil {
				return []*Edge{}
			}
			filter = f
		}

		var searchQuery filters.SearchQuery
		if !t.TimePoint {
			searchQuery = filters.SearchQuery{Sort: true, SortBy: "UpdatedAt"}
		}

		nodesFilter := []*filters.Filter{}
		for _, n := range nList {
			nodesFilter = append(nodesFilter, filters.NewTermStringFilter("Parent", string(n.ID)))
			nodesFilter = append(nodesFilter, filters.NewTermStringFilter("Child", string(n.ID)))
		}
		searchQuery.Filter = filters.NewOrFilter(nodesFilter...)

		edges = append(edges, b.searchEdges(&TimedSearchQuery{
			SearchQuery:   searchQuery,
			TimeFilter:    getTimeFilter(t.TimeSlice),
			ElementFilter: filter,
		}, false)...)

	}

	if len(edges) > 1 && t.TimePoint {
		edges = dedupEdges(edges)
	}

	return
}

// IsHistorySupported returns that this backend does support history
func (b *ElasticSearchBackend) IsHistorySupported() bool {
	return true
}

// Start backend
func (b *ElasticSearchBackend) Start() error {
	b.client.AddEventListener(b)
	b.client.Start()
	return nil
}

// Stop backend
func (b *ElasticSearchBackend) Stop() {}

// FlushElements deletes a set of nodes and edges
func (b *ElasticSearchBackend) FlushElements(m ElementMatcher) error {
	b.logger.Info("Flush graph elements")

	filter, err := m.Filter()
	if err != nil {
		return err
	}

	andFilter := filters.NewAndFilter(
		filter,
		filters.NewNullFilter("@DeletedAt"),
	)
	query := es.FormatFilter(andFilter, normalizeKey)

	script := elastic.NewScript("ctx._source.DeletedAt = params.now; ctx._source.ArchivedAt = params.now;")
	script.Lang("painless")
	script.Params(map[string]interface{}{
		"now": TimeUTC().UnixMilli(),
	})

	return b.client.UpdateByScript(query, script, b.liveIndex.Alias(b.indexPrefix), b.archiveIndex.IndexWildcard(b.indexPrefix))
}

// Sync adds matching live nodes and edges to another graph.
func (b *ElasticSearchBackend) Sync(g *Graph, elementFilter *ElementFilter) error {
	// Complete both scrolls before changing the graph or its revision cache.
	q := &TimedSearchQuery{TimeFilter: getTimeFilter(nil)}
	if elementFilter != nil {
		q.ElementFilter = elementFilter.filter
	}
	nodes, err := searchElements[Node](b, nodeType, q, true)
	if err != nil {
		return fmt.Errorf("load Elasticsearch nodes: %w", err)
	}
	edges, err := searchElements[Edge](b, edgeType, q, true)
	if err != nil {
		return fmt.Errorf("load Elasticsearch edges: %w", err)
	}

	for _, node := range nodes {
		raw, err := nodeToRaw(node)
		if err != nil {
			return err
		}
		if err := g.NodeAdded(node); err != nil {
			return fmt.Errorf("restore node %s: %w", node.ID, err)
		}
		b.prevRevision[node.ID] = raw
	}

	for _, edge := range edges {
		raw, err := edgeToRaw(edge)
		if err != nil {
			return err
		}
		if err := g.EdgeAdded(edge); err != nil {
			return fmt.Errorf("restore edge %s: %w", edge.ID, err)
		}
		b.prevRevision[edge.ID] = raw
	}

	return nil
}

// OnStarted implements storage client listener interface
func (b *ElasticSearchBackend) OnStarted() {
	for _, listener := range b.listeners {
		listener.OnStarted()
	}
}

// AddListener implement PersistentBackendListener interface
func (b *ElasticSearchBackend) AddListener(listener PersistentBackendListener) {
	b.listeners = append(b.listeners, listener)
}

// newElasticSearchBackendFromClient creates a new graph backend using the given elasticsearch
// client connection
func newElasticSearchBackendFromClient(client es.ClientInterface, indexPrefix string, liveIndex, archiveIndex es.Index, logger logging.Logger) *ElasticSearchBackend {
	if logger == nil {
		logger = logging.GetLogger()
	}

	backend := &ElasticSearchBackend{
		client:       client,
		prevRevision: make(map[Identifier]*rawData),
		liveIndex:    liveIndex,
		archiveIndex: archiveIndex,
		logger:       logger,
		indexPrefix:  indexPrefix,
	}

	return backend
}

// NewElasticSearchBackendFromConfig creates a new graph backend from an ES configuration structure
func NewElasticSearchBackendFromConfig(cfg es.Config, extraDynamicTemplates map[string]interface{}, electionService etcd.MasterElectionService, logger logging.Logger) (*ElasticSearchBackend, error) {
	mapping := make(map[string]interface{})
	if err := json.Unmarshal([]byte(graphElementMapping), &mapping); err != nil {
		return nil, err
	}

	i := 0
	templates := make([]interface{}, len(extraDynamicTemplates))
	for name, definition := range extraDynamicTemplates {
		templates[i] = map[string]interface{}{name: definition}
		i++
	}
	mapping["dynamic_templates"] = append(templates, mapping["dynamic_templates"].([]interface{})...)

	content, err := json.Marshal(mapping)
	if err != nil {
		return nil, err
	}

	liveIndex := es.Index{
		Name:    "topology_live",
		Mapping: string(content),
	}

	archiveIndex := es.Index{
		Name:      "topology_archive",
		Mapping:   string(content),
		RollIndex: true,
	}

	indices := []es.Index{
		liveIndex,
		archiveIndex,
	}

	client, err := es.NewClient(indices, cfg, electionService)
	if err != nil {
		return nil, err
	}

	return newElasticSearchBackendFromClient(client, cfg.IndexPrefix, liveIndex, archiveIndex, logger), nil
}

func batchNodes(items []*Node, batchSize int) [][]*Node {
	batches := make([][]*Node, 0, (len(items)+batchSize-1)/batchSize)

	for batchSize < len(items) {
		items, batches = items[batchSize:], append(batches, items[0:batchSize:batchSize])
	}
	batches = append(batches, items)

	return batches

}

func batchIdentifiers(items []Identifier, batchSize int) [][]Identifier {
	batches := make([][]Identifier, 0, (len(items)+batchSize-1)/batchSize)

	for batchSize < len(items) {
		items, batches = items[batchSize:], append(batches, items[0:batchSize:batchSize])
	}
	batches = append(batches, items)

	return batches
}
