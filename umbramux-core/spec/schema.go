package spec

func JSONSchema() map[string]any {
	return map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     "https://schema.local/core/v1.json",
		"title":   "Core Declarative Configuration",
		"type":    "object",
		"required": []string{
			"schema_version",
		},
		"properties": map[string]any{
			"schema_version": map[string]any{
				"type": "string",
				"enum": []string{"core/v1", "core/v1alpha1", "umbramux-core/v1alpha1"},
			},
			"cluster": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"role": map[string]any{
						"type": "string",
						"enum": []string{"standalone", "master", "agent"},
					},
					"node_id":         map[string]any{"type": "string"},
					"region":          map[string]any{"type": "string"},
					"labels":          map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"master_endpoint": map[string]any{"type": "string", "format": "uri"},
				},
			},
			"panel": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mode":          map[string]any{"type": "string", "enum": []string{"random_high_port", "port_443_sync", "localhost_only", "headless_cli"}},
					"listen_addr":   map[string]any{"type": "string"},
					"tls_tier":      map[string]any{"type": "string", "enum": []string{"none", "self_signed", "ip_cert", "domain_acme"}},
					"tls_domain":    map[string]any{"type": "string"},
					"panel_path":    map[string]any{"type": "string"},
					"sub_path":      map[string]any{"type": "string"},
					"sub_base_url":  map[string]any{"type": "string"},
					"allowed_hosts": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"decoy_mode":    map[string]any{"type": "string", "enum": []string{"html", "404"}},
					"edition":         map[string]any{"type": "string", "enum": []string{"standard", "full"}},
					"proxy_edition":   map[string]any{"type": "string", "enum": []string{"standard", "full"}},
					"runtime_edition": map[string]any{"type": "string", "enum": []string{"standard", "full"}},
					"language":      map[string]any{"type": "string"},
					"ui_language":   map[string]any{"type": "string"},
					"cli_language":  map[string]any{"type": "string"},
				},
			},
			"gateway": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mode":                  map[string]any{"type": "string", "enum": []string{"managed", "hybrid", "raw_override"}},
					"global_stream_snippet": map[string]any{"type": "string"},
					"global_http_snippet":   map[string]any{"type": "string"},
					"raw_config":            map[string]any{"type": "string"},
				},
			},
			"tls": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"auto_renew_days": map[string]any{"type": "integer", "minimum": 0, "maximum": 90},
					"bindings": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"domain"},
							"properties": map[string]any{
								"domain":      map[string]any{"type": "string"},
								"alt_domains": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
								"provider":    map[string]any{"type": "string"},
								"auto_renew":  map[string]any{"type": "boolean"},
							},
						},
					},
				},
			},
			"ports": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"port", "protocol", "mode"},
					"properties": map[string]any{
						"port":             map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
						"protocol":         map[string]any{"type": "string", "enum": []string{"tcp", "udp"}},
						"mode":             map[string]any{"type": "string", "enum": []string{"direct", "mux", "raw"}},
						"bypass_instance":  map[string]any{"type": "string"},
						"default_action":   map[string]any{"type": "string", "enum": []string{"default_backend", "mid_nginx", "external_site", "drop", "internal_http", "camouflage_static", "instance", "panel_backend", "unix_socket"}},
						"default_target":   map[string]any{"type": "string"},
						"probe_monitoring": map[string]any{"type": "boolean"},
						"custom_snippet":   map[string]any{"type": "string"},
						"rules": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type":     "object",
								"required": []string{"target_type"},
								"properties": map[string]any{
									"id":           map[string]any{"type": "string"},
									"name":         map[string]any{"type": "string"},
									"enabled":      map[string]any{"type": "boolean"},
									"priority":     map[string]any{"type": "integer", "minimum": 0},
									"sni":          map[string]any{"type": "string"},
									"http_host":    map[string]any{"type": "string"},
									"http_path":    map[string]any{"type": "string"},
									"alpn":         map[string]any{"type": "string"},
									"cert_domain":  map[string]any{"type": "string"},
									"source_cidrs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
									"deny_cidrs":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
									"target_type":  map[string]any{"type": "string", "enum": []string{"instance", "mid_nginx", "https_proxy", "unix_socket", "internal_http", "external_site", "panel_backend", "camouflage_static", "drop"}},
									"target":       map[string]any{"type": "string"},
								},
							},
						},
					},
				},
			},
			"domains": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"domain", "target_type"},
					"properties": map[string]any{
						"id":          map[string]any{"type": "string"},
						"domain":      map[string]any{"type": "string"},
						"cert_domain": map[string]any{"type": "string"},
						"http_path":   map[string]any{"type": "string"},
						"target_type": map[string]any{"type": "string", "enum": []string{"instance", "internal_http", "external_site", "webroot", "panel_backend"}},
						"target":      map[string]any{"type": "string"},
						"enable_ws":   map[string]any{"type": "boolean"},
						"enabled":     map[string]any{"type": "boolean"},
					},
				},
			},
			"port_hopping": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"protocol", "start_port", "end_port", "target_port"},
					"properties": map[string]any{
						"id":          map[string]any{"type": "string"},
						"name":        map[string]any{"type": "string"},
						"protocol":    map[string]any{"type": "string", "enum": []string{"udp", "tcp"}},
						"start_port":  map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
						"end_port":    map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
						"target_port": map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
						"interface":   map[string]any{"type": "string"},
						"instance_id": map[string]any{"type": "string"},
						"enabled":     map[string]any{"type": "boolean"},
					},
				},
			},
			"workloads": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"id"},
					"properties": map[string]any{
						"id":              map[string]any{"type": "string"},
						"module_id":       map[string]any{"type": "string"},
						"image":           map[string]any{"type": "string"},
						"tag":             map[string]any{"type": "string"},
						"enabled":         map[string]any{"type": "boolean"},
						"tls_cert_domain": map[string]any{"type": "string"},
						"fallback_target": map[string]any{"type": "string"},
						"internal_port":   map[string]any{"type": "integer", "minimum": 0, "maximum": 65535},
						"loopback_port":   map[string]any{"type": "integer", "minimum": 0, "maximum": 65535},
						"ports":           map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
						"env":             map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					},
				},
			},
			"proxies": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"id", "kernel", "protocol_id"},
					"properties": map[string]any{
						"id":              map[string]any{"type": "string"},
						"kernel":          map[string]any{"type": "string"},
						"protocol_id":     map[string]any{"type": "string"},
						"pinned_tag":      map[string]any{"type": "string"},
						"domain":          map[string]any{"type": "string"},
						"port":            map[string]any{"type": "integer", "minimum": 0, "maximum": 65535},
						"sni":             map[string]any{"type": "string"},
						"network":         map[string]any{"type": "string"},
						"path":            map[string]any{"type": "string"},
						"tls_cert_domain": map[string]any{"type": "string"},
						"fallback_target": map[string]any{"type": "string"},
						"management_mode": map[string]any{"type": "string", "enum": []string{"managed", "unlocked"}},
						"managed_drift":   map[string]any{"type": "boolean"},
						"params":          map[string]any{"type": "object"},
					},
				},
			},
			"identities": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"instance_id", "name"},
					"properties": map[string]any{
						"instance_id":   map[string]any{"type": "string"},
						"name":          map[string]any{"type": "string"},
						"quota_gb":      map[string]any{"type": "number", "minimum": 0},
						"reset_day":     map[string]any{"type": "integer", "minimum": 0, "maximum": 28},
						"exceed_action": map[string]any{"type": "string", "enum": []string{"disable", "alert"}},
						"enabled":       map[string]any{"type": "boolean"},
					},
				},
			},
		},
	}
}
