/*
 * Copyright (C) 2021 Red Hat, Inc.
 *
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
 *
 */

package elasticsearch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	elastic "github.com/olivere/elastic/v7"
)

func TestCheckServerVersionIgnoresQueryParameters(t *testing.T) {
	var requestedURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedURI = r.RequestURI
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"name": "test",
			"version": map[string]interface{}{
				"number": "7.10.2",
			},
		})
	}))
	defer server.Close()

	host := server.URL + "?sniff=false"
	esClient, err := elastic.NewSimpleClient(elastic.SetURL(host))
	if err != nil {
		t.Fatalf("failed to create elastic client: %s", err)
	}

	client := &Client{esClient: esClient}
	if err := client.checkServerVersion(host, minimalVersion); err != nil {
		t.Fatalf("checkServerVersion failed: %s", err)
	}

	if strings.Contains(requestedURI, "sniff") {
		t.Fatalf("version check leaked query parameters into the request URI: %s", requestedURI)
	}
	if requestedURI != "/" {
		t.Fatalf("expected version check on /, got %s", requestedURI)
	}
}
