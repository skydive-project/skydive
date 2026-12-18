// SPDX-License-Identifier: Apache-2.0

package flow

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/golang/protobuf/proto"

	"github.com/skydive-project/skydive/graffiti/filters"
	ws "github.com/skydive-project/skydive/graffiti/websocket"
)

type tableReplyRecorder struct {
	ws.Speaker
	reply ws.Message
}

func (r *tableReplyRecorder) SendMessage(msg ws.Message) error {
	r.reply = msg
	return nil
}

func tableWireMessage(t *testing.T, msg ws.Message, protocol ws.Protocol) *ws.StructMessage {
	t.Helper()
	data, err := msg.Bytes(protocol)
	if err != nil {
		t.Fatal(err)
	}
	var wire ws.StructMessage
	if protocol == ws.ProtobufProtocol {
		err = wire.Unmarshal(data)
	} else {
		err = json.Unmarshal(data, &wire)
	}
	if err != nil {
		t.Fatal(err)
	}
	return &wire
}

func TestTableQueryWireFormats(t *testing.T) {
	query := &TableQuery{Type: "SearchQuery", Query: &filters.SearchQuery{
		Filter:          filters.NewTermStringFilter("CaptureID", "test-capture"),
		PaginationRange: &filters.Range{To: 30},
		Dedup:           true,
	}}
	for _, protocol := range []ws.Protocol{ws.JSONProtocol, ws.ProtobufProtocol} {
		t.Run(string(protocol), func(t *testing.T) {
			request := ws.NewStructMessage(Namespace, "TableQuery", query)
			wire := tableWireMessage(t, request, protocol)
			var decoded TableQuery
			if err := decodeTableMessage(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(query, &decoded) {
				t.Fatalf("changed query: %v", &decoded)
			}

			server := WSTableServer{TableAllocator: &TableAllocator{}}
			recorder := &tableReplyRecorder{}
			server.OnTableQuery(recorder, wire)
			if recorder.reply == nil {
				t.Fatal("missing reply")
			}
			reply := tableWireMessage(t, recorder.reply, protocol)
			if reply.UUID != request.UUID || reply.Type != "TableResult" || reply.Status != http.StatusOK {
				t.Fatalf("unexpected reply: %s", reply.Debug())
			}
			if _, err := decodeTableReply(reply, MergeContext{}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTableReplyPayloadFormats(t *testing.T) {
	flows := &FlowSet{Flows: []*Flow{{UUID: "test-flow"}}, Start: 10, End: 15}
	data, err := proto.Marshal(flows)
	if err != nil {
		t.Fatal(err)
	}
	reply := &TableReply{Status: http.StatusOK, FlowSetBytes: [][]byte{data}}
	for _, format := range []ws.Format{ws.Format_Json, ws.Format_Protobuf} {
		t.Run(format.String(), func(t *testing.T) {
			var payload []byte
			var err error
			if format == ws.Format_Json {
				payload, err = json.Marshal(reply)
			} else {
				payload, err = proto.Marshal(reply)
			}
			if err != nil {
				t.Fatal(err)
			}
			msg := &ws.StructMessage{Format: format, Obj: payload, Status: http.StatusOK}
			got, err := decodeTableReply(msg, MergeContext{})
			if err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(got, flows) {
				t.Fatalf("unexpected flow set: %v", got)
			}
		})
	}
}

func TestInvalidTableQueryRepliesImmediately(t *testing.T) {
	server := WSTableServer{}
	recorder := &tableReplyRecorder{}
	wire := &ws.StructMessage{UUID: "bad-query", Format: ws.Format_Json, Obj: []byte("{")}
	server.OnTableQuery(recorder, wire)
	if recorder.reply == nil {
		t.Fatal("invalid request would time out")
	}
	reply := tableWireMessage(t, recorder.reply, ws.JSONProtocol)
	if reply.UUID != wire.UUID || reply.Status != http.StatusBadRequest {
		t.Fatalf("unexpected reply: %s", reply.Debug())
	}
	if _, err := decodeTableReply(reply, MergeContext{}); err == nil {
		t.Fatal("accepted a failed table query")
	}
}

func TestInvalidTableQueryRange(t *testing.T) {
	for _, r := range []*filters.Range{{From: -1, To: 1}, {From: 2, To: 1}} {
		query := &TableQuery{Type: "SearchQuery", Query: &filters.SearchQuery{PaginationRange: r}}
		msg := ws.NewStructMessage(Namespace, "TableQuery", query)
		recorder := &tableReplyRecorder{}
		server := WSTableServer{TableAllocator: &TableAllocator{}}
		server.OnTableQuery(recorder, tableWireMessage(t, msg, ws.JSONProtocol))
		if recorder.reply == nil || tableWireMessage(t, recorder.reply, ws.JSONProtocol).Status != http.StatusBadRequest {
			t.Fatalf("expected a bad request for range %v", r)
		}
	}
}
