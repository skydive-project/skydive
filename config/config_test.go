/*
 * Copyright (C) 2018 Red Hat, Inc.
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

package config

import (
	"bytes"
	"strings"
	"testing"

	capturer "github.com/kami-zh/go-capturer"
	"github.com/spf13/viper"
)

func TestStorageURLs(t *testing.T) {
	prev := cfg
	defer func() { cfg = prev }()
	for _, tc := range []struct {
		name, driver         string
		hosts                []string
		legacy, addr, badKey string
	}{
		{name: "signed port", driver: "elasticsearch", hosts: []string{"https://index:-1"}, badKey: "hosts[0]"},
		{name: "multiple hosts", driver: "elasticsearch", hosts: []string{"https://index", "http://127.0.0.1:9200", "https://[::1]:9200/base"}},
		{name: "missing scheme", driver: "elasticsearch", hosts: []string{"http://index", "example.org:9200"}, badKey: "hosts[1]"},
		{name: "empty host", driver: "elasticsearch", hosts: []string{"https://:9200"}, badKey: "hosts[0]"},
		{name: "empty list", driver: "elasticsearch", hosts: []string{}, badKey: "hosts"},
		{name: "legacy override", driver: "elasticsearch", legacy: "index:9200", hosts: []string{"ignored"}},
		{name: "legacy double scheme", driver: "elasticsearch", legacy: "http://index:9200", badKey: "host"},
		{name: "embedded port", driver: "elasticsearch", hosts: []string{"http://index:9200:9200"}, badKey: "hosts[0]"},
		{name: "invalid IPv6", driver: "elasticsearch", hosts: []string{"http://[:::1]:9200"}, badKey: "hosts[0]"},
		{name: "bracketed DNS name", driver: "elasticsearch", hosts: []string{"http://[example.org]"}, badKey: "hosts[0]"},
		{name: "IPv6 zone", driver: "elasticsearch", hosts: []string{"http://[fe80::1%25eth0]:9200"}},
		{name: "invalid port", driver: "orientdb", addr: "http://db:65536", badKey: "addr"},
		{name: "invalid scheme", driver: "orientdb", addr: "ftp://user:secret@db", badKey: "addr"},
		{name: "query", driver: "orientdb", addr: "http://db?x=1", badKey: "addr"},
		{name: "fragment", driver: "orientdb", addr: "http://db#frag", badKey: "addr"},
		{name: "orientdb", driver: "orientdb", addr: "http://db:2480"},
		{name: "different driver", driver: "memory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg = &SkydiveConfig{Viper: viper.New()}
			cfg.Set("flow.expire", 60)
			cfg.Set("flow.update", 30)
			cfg.Set("storage.primary.driver", tc.driver)
			cfg.Set("storage.primary.hosts", tc.hosts)
			cfg.Set("storage.primary.host", tc.legacy)
			cfg.Set("storage.primary.addr", tc.addr)
			err := checkConfig()
			if tc.badKey == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "storage.primary."+tc.badKey) || strings.Contains(err.Error(), "secret") {
				t.Errorf("expected a redacted error identifying %s, got %v", tc.badKey, err)
			}
		})
	}
}

func TestRelocation(t *testing.T) {
	cfg.SetConfigType("yaml")

	relocationMap = map[string][]string{
		"openstack.auth_url": {
			"auth.keystone.auth_url",
			"agent.topology.neutron.auth_url",
		},
		"openstack.tenant_name": {
			"auth.keystone.tenant_name",
			"agent.topology.neutron.tenant_name",
		},
	}

	var yamlv1 = []byte(`
auth:
  keystone:
    auth_url: "http://test.test"
    tenant_name: "test"
`)

	cfg.ReadConfig(bytes.NewBuffer(yamlv1))
	out := capturer.CaptureStderr(func() {
		value := Get("openstack.auth_url")
		if value != "http://test.test" {
			t.Fatal("Relocation failed")
		}
	})
	if len(out) == 0 {
		t.Fatal("A warning should have been raised")
	}

	value := Get("openstack.tenant_name")
	if value != "test" {
		t.Fatal("Relocation with default failed")
	}

	var yamlv2 = []byte(`
openstack:
  auth_url: "http://test.test"
`)

	cfg.ReadConfig(bytes.NewBuffer(yamlv2))
	out = capturer.CaptureStderr(func() {
		value := Get("openstack.auth_url")
		if value != "http://test.test" {
			t.Fatal("Relocation failed")
		}
	})
	if len(out) != 0 {
		t.Fatal("A warning shouldn't have been raised")
	}

	value = Get("openstack.tenant_name")
	if value != "admin" {
		t.Fatal("Relocation with default failed")
	}
}
