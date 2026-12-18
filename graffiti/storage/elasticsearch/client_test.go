/*
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package elasticsearch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/olivere/elastic/v7"

	"github.com/skydive-project/skydive/graffiti/filters"
)

func TestScrollEmptyPage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"empty", `{"hits":{"hits":[]}}`, false},
		{"failed shard", `{"_shards":{"failed":1},"hits":{"hits":[]}}`, true},
		{"timeout", `{"timed_out":true,"hits":{"hits":[]}}`, true},
		{"terminated", `{"terminated_early":true,"hits":{"hits":[]}}`, true},
		{"missing hits", `{}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			client, err := elastic.NewSimpleClient(elastic.SetURL(srv.URL))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Stop()
			c := &Client{esClient: client}
			hits := make(chan *elastic.SearchHit, 1)
			err = c.Scroll(hits, elastic.NewMatchAllQuery(), filters.SearchQuery{}, "test")
			if (err != nil) != tc.wantErr {
				t.Fatalf("Scroll returned %v, want error=%t", err, tc.wantErr)
			}
		})
	}
}
