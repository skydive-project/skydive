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
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

package js

import (
	"strings"
	"testing"
)

func TestExecute(t *testing.T) {
	runtime, err := NewRuntime(nil)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Start()
	defer runtime.Stop()

	value, err := runtime.Exec(`execute("sh", "-c", "printf hello")`)
	if err != nil {
		t.Fatal(err)
	}
	output, err := value.ToString()
	if err != nil {
		t.Fatal(err)
	}
	if output != "hello" {
		t.Fatalf("expected command output hello, got %q", output)
	}

	value, err = runtime.Exec(`execute("sh", "-c", "echo failed >&2; exit 3").message`)
	if err != nil {
		t.Fatal(err)
	}
	message, _ := value.ToString()
	if !strings.Contains(message, "exit status 3") || !strings.Contains(message, "failed") {
		t.Fatalf("expected command failure message, got %q", message)
	}

	value, err = runtime.Exec(`execute().name`)
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := value.ToString(); name != "MissingArgument" {
		t.Fatalf("expected MissingArgument error, got %q", name)
	}

	value, err = runtime.Exec(`execute("sh", 42).name`)
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := value.ToString(); name != "WrongArgument" {
		t.Fatalf("expected WrongArgument error, got %q", name)
	}
}
