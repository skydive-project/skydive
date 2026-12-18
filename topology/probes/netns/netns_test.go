//go:build linux

/*
 * Copyright (C) 2026 Red Hat, Inc.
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

package netns

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckNamespace(t *testing.T) {
	handler := &ProbeHandler{}

	regularFile := filepath.Join(t.TempDir(), "netns")
	if err := os.WriteFile(regularFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := handler.checkNamespace(regularFile); err == nil {
		t.Fatalf("expected a regular file to be rejected as a network namespace")
	}

	if err := handler.checkNamespace("/proc/self/ns/net"); err != nil {
		t.Fatalf("expected /proc/self/ns/net to be accepted: %s", err)
	}
}
