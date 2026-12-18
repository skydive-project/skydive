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

package flow

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/golang/protobuf/proto"

	"github.com/skydive-project/skydive/graffiti/logging"
	ws "github.com/skydive-project/skydive/graffiti/websocket"
)

// Namespace "Flow"
const (
	Namespace = "Flow"
)

// WSTableServer describes a mechanism to Query a flow table via Websocket
type WSTableServer struct {
	TableAllocator *TableAllocator
}

// A protobuf WebSocket envelope can carry JSON if its payload does not
// implement the custom protobuf marshaler. Use the payload's own format.
func decodeTableMessage(msg *ws.StructMessage, dst proto.Message) error {
	switch msg.Format {
	case ws.Format_Json:
		return json.Unmarshal(msg.Obj, dst)
	case ws.Format_Protobuf:
		return proto.Unmarshal(msg.Obj, dst)
	default:
		return fmt.Errorf("unsupported flow table message format %d", msg.Format)
	}
}

// OnTableQuery event
func (s *WSTableServer) OnTableQuery(c ws.Speaker, msg *ws.StructMessage) {
	var query TableQuery
	var result *TableReply
	if err := decodeTableMessage(msg, &query); err != nil {
		logging.GetLogger().Errorf("Unable to decode search flow message %s: %s", msg.UUID, err)
		result = &TableReply{Status: http.StatusBadRequest}
	} else if r := query.GetQuery().GetPaginationRange(); r != nil && (r.From < 0 || r.To < r.From || int64(int(r.To)) != r.To) {
		result = &TableReply{Status: http.StatusBadRequest}
	} else {
		result = s.TableAllocator.QueryTable(&query)
	}
	reply := msg.Reply(result, "TableResult", int(result.Status))
	c.SendMessage(reply)
}

// OnStructMessage TableQuery
func (s *WSTableServer) OnStructMessage(c ws.Speaker, msg *ws.StructMessage) {
	switch msg.Type {
	case "TableQuery":
		s.OnTableQuery(c, msg)
	}
}

// NewWSTableServer creates a new flow table query server based on websocket
func NewWSTableServer(allocator *TableAllocator, pool ws.StructSpeakerPool) *WSTableServer {
	s := &WSTableServer{
		TableAllocator: allocator,
	}
	pool.AddStructMessageHandler(s, []string{Namespace})
	return s
}
