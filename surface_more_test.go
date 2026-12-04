package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// This file tests the operations of the second round: every method sends
// its route, and the ones with a behaviour of their own (forks, code
// streams, hidden fields, retries) are tested one by one.

// morePathMethods are the pathMethods of the second round: each id a
// method puts in a path is checked before any request.
func morePathMethods() []pathMethod {
	ctx := context.Background()
	two := func(name string, f func(c *Client, a, b string) error) pathMethod {
		return pathMethod{name, 2, func(c *Client, ids []string) error { return f(c, ids[0], ids[1]) }}
	}
	one := func(name string, f func(c *Client, a string) error) pathMethod {
		return pathMethod{name, 1, func(c *Client, ids []string) error { return f(c, ids[0]) }}
	}
	ignore := func(_ any, err error) error { return err }
	return []pathMethod{
		one("Sandboxes.Pause", func(c *Client, a string) error { return ignore(c.Sandboxes.Pause(ctx, a, nil)) }),
		one("Sandboxes.Fork", func(c *Client, a string) error { return ignore(c.Sandboxes.Fork(ctx, a, SandboxForkCreate{}, nil)) }),
		one("Sandboxes.Recover", func(c *Client, a string) error { return ignore(c.Sandboxes.Recover(ctx, a)) }),
		one("Sandboxes.ListLogs", func(c *Client, a string) error { return ignore(c.Sandboxes.ListLogs(ctx, a, nil)) }),
		one("Sandboxes.GetMetrics", func(c *Client, a string) error { return ignore(c.Sandboxes.GetMetrics(ctx, a, nil)) }),
		one("Sandboxes.ReloadVolumes", func(c *Client, a string) error { return c.Sandboxes.ReloadVolumes(ctx, a) }),
		one("Sandboxes.Mount", func(c *Client, a string) error { return c.Sandboxes.Mount(ctx, a, SandboxMountCreate{Path: "/m"}) }),
		one("Sandboxes.Unmount", func(c *Client, a string) error { return c.Sandboxes.Unmount(ctx, a, "/m") }),
		one("Sandboxes.RevokeSSHAccess", func(c *Client, a string) error { return c.Sandboxes.RevokeSSHAccess(ctx, a) }),
		two("Sandboxes.AttachExec", func(c *Client, a, b string) error { return ignore(c.Sandboxes.AttachExec(ctx, a, b, nil)) }),
		one("Sandboxes.CreateMCPToken", func(c *Client, a string) error { return ignore(c.Sandboxes.CreateMCPToken(ctx, a)) }),
		one("Sandboxes.GetDesktopInfo", func(c *Client, a string) error { return ignore(c.Sandboxes.GetDesktopInfo(ctx, a)) }),
		one("Sandboxes.ListDesktopWindows", func(c *Client, a string) error { return ignore(c.Sandboxes.ListDesktopWindows(ctx, a, nil)) }),
		one("Sidecars.List", func(c *Client, a string) error { return ignore(c.Sidecars.List(ctx, a)) }),
		one("Sidecars.Start", func(c *Client, a string) error { return ignore(c.Sidecars.Start(ctx, a, SandboxSidecarCreate{})) }),
		two("Sidecars.Get", func(c *Client, a, b string) error { return ignore(c.Sidecars.Get(ctx, a, b)) }),
		two("Sidecars.Terminate", func(c *Client, a, b string) error { return c.Sidecars.Terminate(ctx, a, b) }),
		two("Sidecars.Exec", func(c *Client, a, b string) error { return ignore(c.Sidecars.Exec(ctx, a, b, SandboxSidecarExec{})) }),
		two("Sidecars.ReadFile", func(c *Client, a, b string) error { return ignore(c.Sidecars.ReadFile(ctx, a, b, "/f")) }),
		two("Sidecars.WriteFile", func(c *Client, a, b string) error { return c.Sidecars.WriteFile(ctx, a, b, "/f", nil) }),
		one("Code.Run", func(c *Client, a string) error { return ignore(c.Code.Run(ctx, a, CodeRunRequest{})) }),
		one("Code.RunStream", func(c *Client, a string) error {
			st, err := c.Code.RunStream(ctx, a, CodeRunRequest{})
			if st != nil {
				_ = st.Close()
			}
			return err
		}),
		one("Code.ListContexts", func(c *Client, a string) error { return ignore(c.Code.ListContexts(ctx, a)) }),
		two("Code.DeleteContext", func(c *Client, a, b string) error { return c.Code.DeleteContext(ctx, a, b) }),
		two("Code.RestartContext", func(c *Client, a, b string) error { return c.Code.RestartContext(ctx, a, b) }),
		one("Recordings.List", func(c *Client, a string) error { return ignore(c.Recordings.List(ctx, a)) }),
		one("Recordings.Start", func(c *Client, a string) error { return ignore(c.Recordings.Start(ctx, a, nil)) }),
		two("Recordings.Stop", func(c *Client, a, b string) error { return ignore(c.Recordings.Stop(ctx, a, b)) }),
		two("Recordings.Delete", func(c *Client, a, b string) error { return c.Recordings.Delete(ctx, a, b) }),
		two("Recordings.Download", func(c *Client, a, b string) error {
			r, err := c.Recordings.Download(ctx, a, b)
			if r != nil {
				_ = r.Close()
			}
			return err
		}),
		one("Accessibility.GetTree", func(c *Client, a string) error { return ignore(c.Accessibility.GetTree(ctx, a, nil)) }),
		one("Accessibility.FindNodes", func(c *Client, a string) error {
			return ignore(c.Accessibility.FindNodes(ctx, a, DesktopA11YFindRequest{}))
		}),
		one("Accessibility.RunAction", func(c *Client, a string) error {
			return c.Accessibility.RunAction(ctx, a, DesktopA11YActionRequest{})
		}),
		one("Networks.Get", func(c *Client, a string) error { return ignore(c.Networks.Get(ctx, a)) }),
		one("Networks.Delete", func(c *Client, a string) error { return c.Networks.Delete(ctx, a) }),
		one("EgressSecrets.Put", func(c *Client, a string) error { return ignore(c.EgressSecrets.Put(ctx, a, EgressSecretPut{})) }),
		one("EgressSecrets.Delete", func(c *Client, a string) error { return c.EgressSecrets.Delete(ctx, a) }),
		one("MCPSecrets.Put", func(c *Client, a string) error { return ignore(c.MCPSecrets.Put(ctx, a, MCPSecretPut{})) }),
		one("MCPSecrets.Delete", func(c *Client, a string) error { return c.MCPSecrets.Delete(ctx, a) }),
		one("ProviderTemplates.List", func(c *Client, a string) error { return ignore(c.ProviderTemplates.List(ctx, a, nil)) }),
		one("ProviderTemplates.Cleanup", func(c *Client, a string) error { return ignore(c.ProviderTemplates.Cleanup(ctx, a, nil)) }),
		one("ProviderTemplates.ListTags", func(c *Client, a string) error { return ignore(c.ProviderTemplates.ListTags(ctx, a, "t")) }),
		one("ProviderTemplates.AssignTags", func(c *Client, a string) error {
			return ignore(c.ProviderTemplates.AssignTags(ctx, a, ProviderTemplateTagsAssignRequest{}))
		}),
		one("ProviderTemplates.DeleteTags", func(c *Client, a string) error {
			return c.ProviderTemplates.DeleteTags(ctx, a, ProviderTemplateTagsDeleteRequest{})
		}),
		one("ProviderWebhooks.DeleteE2B", func(c *Client, a string) error { return c.ProviderWebhooks.DeleteE2B(ctx, a) }),
		one("Providers.GetAccountFacts", func(c *Client, a string) error { return ignore(c.Providers.GetAccountFacts(ctx, a, nil)) }),
		two("Images.GetBuildLogs", func(c *Client, a, b string) error { return ignore(c.Images.GetBuildLogs(ctx, a, b, nil)) }),
		one("Volumes.Fork", func(c *Client, a string) error { return ignore(c.Volumes.Fork(ctx, a, VolumeFork{}, nil)) }),
		two("ProviderKeys.SetZDR", func(c *Client, a, b string) error {
			return ignore(c.ProviderKeys.SetZDR(ctx, ProviderSlug(a), b, ProviderKeyZDRAttestationWrite{}))
		}),
		two("ProviderKeys.DeleteZDR", func(c *Client, a, b string) error { return c.ProviderKeys.DeleteZDR(ctx, ProviderSlug(a), b) }),
	}
}

// sameJSON reports whether two JSON texts hold the same value. Two empty
// texts are the same.
func sameJSON(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	var va, vb any
	return json.Unmarshal([]byte(a), &va) == nil && json.Unmarshal([]byte(b), &vb) == nil && reflect.DeepEqual(va, vb)
}

func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// TestRoundTwoRoutes checks the method, path, query and body that every
// operation of the second round sends.
func TestRoundTwoRoutes(t *testing.T) {
	ctx := context.Background()
	obj := jsonReply(`{"id":"obj_0001"}`)
	list := jsonReply(`{"object":"list","data":[]}`)
	sb := "/v1/sandboxes/" + sbx
	ignore := func(_ any, err error) error { return err }
	cases := []struct {
		name                string
		reply               func(http.ResponseWriter)
		run                 func(c *Client, h *Sandbox) error
		method, path, query string
		body                string
	}{
		{"Pause force", obj, func(_ *Client, h *Sandbox) error { return h.Pause(ctx, &SandboxPauseRequest{Force: Ptr(true)}) },
			"POST", sb + "/pause", "", `{"force":true}`},
		{"Pause nil", obj, func(_ *Client, h *Sandbox) error { return h.Pause(ctx, nil) }, "POST", sb + "/pause", "", `{}`},
		{"Resume reboot", obj, func(_ *Client, h *Sandbox) error { return h.Resume(ctx, &SandboxResumeRequest{Reboot: Ptr(true)}) },
			"POST", sb + "/resume", "", `{"reboot":true}`},
		{"Resume nil", obj, func(c *Client, _ *Sandbox) error { return ignore(c.Sandboxes.Resume(ctx, sbx, nil)) },
			"POST", sb + "/resume", "", `{}`},
		{"SSH ttl", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.SSH.Create(ctx, &SSHAccessRequest{TTLSeconds: Ptr(600)}))
		},
			"POST", sb + "/ssh", "", `{"ttl_seconds":600}`},
		{"SSH nil", obj, func(c *Client, _ *Sandbox) error { return ignore(c.Sandboxes.CreateSSHAccess(ctx, sbx, nil)) },
			"POST", sb + "/ssh", "", `{}`},
		{"SSH revoke", noContent, func(_ *Client, h *Sandbox) error { return h.SSH.Revoke(ctx) }, "DELETE", sb + "/ssh", "", ""},
		{"Fork", jsonReply(`{"object":"list","data":[]}`), func(_ *Client, h *Sandbox) error {
			return ignore(h.Fork(ctx, SandboxForkCreate{Count: Ptr(2)}, &ForkSandboxParams{Wait: Ptr(true)}))
		}, "POST", sb + "/fork", "wait=true", `{"count":2}`},
		{"Recover", obj, func(_ *Client, h *Sandbox) error { return h.Recover(ctx) }, "POST", sb + "/recover", "", ""},
		{"ListLogs", jsonReply(`{"object":"list","data":[],"has_more":false,"next_cursor":""}`), func(_ *Client, h *Sandbox) error {
			return ignore(h.ListLogs(ctx, &GetSandboxLogsParams{Limit: Ptr(50), Tail: Ptr(true)}))
		}, "GET", sb + "/logs", "limit=50&tail=true", ""},
		{"GetMetrics", obj, func(_ *Client, h *Sandbox) error { return ignore(h.GetMetrics(ctx, nil)) }, "GET", sb + "/metrics", "", ""},
		{"ReloadVolumes", noContent, func(_ *Client, h *Sandbox) error { return h.ReloadVolumes(ctx) }, "POST", sb + "/volumes/reload", "", ""},
		{"Mounts.Add", noContent, func(_ *Client, h *Sandbox) error {
			return h.Mounts.Add(ctx, SandboxMountCreate{Path: "/data", SnapshotID: Ptr("snp_0001")})
		}, "POST", sb + "/mounts", "", `{"path":"/data","snapshot_id":"snp_0001"}`},
		{"Mounts.Remove", noContent, func(_ *Client, h *Sandbox) error { return h.Mounts.Remove(ctx, "/data") },
			"DELETE", sb + "/mounts", "path=%2Fdata", ""},
		{"AttachExec", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.AttachExec(ctx, "exe_0001", &AttachExecParams{Mode: Ptr(AttachExecParamsModeRead)}))
		}, "GET", sb + "/execs/exe_0001/attach", "mode=read", ""},
		{"CreateMCPToken", obj, func(_ *Client, h *Sandbox) error { return ignore(h.CreateMCPToken(ctx)) }, "POST", sb + "/mcp/token", "", ""},
		{"GetDesktopInfo", obj, func(_ *Client, h *Sandbox) error { return ignore(h.GetDesktopInfo(ctx)) }, "GET", sb + "/desktop/info", "", ""},
		{"ListDesktopWindows", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.ListDesktopWindows(ctx, &ListDesktopWindowsParams{Application: Ptr("xterm")}))
		}, "GET", sb + "/desktop/windows", "application=xterm", ""},

		{"Sidecars.List", list, func(_ *Client, h *Sandbox) error { return ignore(h.Sidecars.List(ctx)) }, "GET", sb + "/sidecars", "", ""},
		{"Sidecars.Start", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Sidecars.Start(ctx, SandboxSidecarCreate{Name: "proxy", Image: "envoy"}))
		}, "POST", sb + "/sidecars", "", `{"name":"proxy","image":"envoy"}`},
		{"Sidecars.Get", obj, func(_ *Client, h *Sandbox) error { return ignore(h.Sidecars.Get(ctx, "proxy")) }, "GET", sb + "/sidecars/proxy", "", ""},
		{"Sidecars.Terminate", noContent, func(_ *Client, h *Sandbox) error { return h.Sidecars.Terminate(ctx, "proxy") },
			"DELETE", sb + "/sidecars/proxy", "", ""},
		{"Sidecars.Exec", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Sidecars.Exec(ctx, "proxy", SandboxSidecarExec{Command: []string{"cat", "/f"}, TimeoutSeconds: Ptr(5)}))
		}, "POST", sb + "/sidecars/proxy/exec", "", `{"command":["cat","/f"],"timeout_seconds":5}`},
		{"Sidecars.ReadFile", func(w http.ResponseWriter) { _, _ = io.WriteString(w, "bytes") }, func(_ *Client, h *Sandbox) error {
			data, err := h.Sidecars.ReadFile(ctx, "proxy", "/etc/hosts")
			if err == nil && string(data) != "bytes" {
				err = fmt.Errorf("read %q", data)
			}
			return err
		}, "GET", sb + "/sidecars/proxy/files", "path=%2Fetc%2Fhosts", ""},
		{"Sidecars.WriteFile", noContent, func(_ *Client, h *Sandbox) error {
			return h.Sidecars.WriteFile(ctx, "proxy", "/f", []byte("raw"))
		}, "PUT", sb + "/sidecars/proxy/files", "path=%2Ff", ""},

		{"Code.Run", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Code.Run(ctx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "1+1", Stream: Ptr(true)}))
		}, "POST", sb + "/code", "", `{"language":"python","code":"1+1"}`},
		{"Code.ListContexts", jsonReply(`{"contexts":[{"id":"ctx_1","language":"python"}]}`), func(_ *Client, h *Sandbox) error {
			got, err := h.Code.ListContexts(ctx)
			if err == nil && (len(got) != 1 || got[0].ID != "ctx_1") {
				err = fmt.Errorf("contexts %v", got)
			}
			return err
		}, "GET", sb + "/code/contexts", "", ""},
		{"Code.DeleteContext", noContent, func(_ *Client, h *Sandbox) error { return h.Code.DeleteContext(ctx, "ctx_1") },
			"DELETE", sb + "/code/contexts/ctx_1", "", ""},
		{"Code.RestartContext", noContent, func(_ *Client, h *Sandbox) error { return h.Code.RestartContext(ctx, "ctx_1") },
			"POST", sb + "/code/contexts/ctx_1/restart", "", ""},

		{"Recordings.List", list, func(_ *Client, h *Sandbox) error { return ignore(h.Recordings.List(ctx)) },
			"GET", sb + "/desktop/recordings", "", ""},
		{"Recordings.Start", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Recordings.Start(ctx, &DesktopRecordingStart{Label: Ptr("demo")}))
		}, "POST", sb + "/desktop/recordings", "", `{"label":"demo"}`},
		{"Recordings.Start nil", obj, func(c *Client, _ *Sandbox) error { return ignore(c.Recordings.Start(ctx, sbx, nil)) },
			"POST", sb + "/desktop/recordings", "", `{}`},
		{"Recordings.Stop", obj, func(_ *Client, h *Sandbox) error { return ignore(h.Recordings.Stop(ctx, "rec_1")) },
			"POST", sb + "/desktop/recordings/rec_1/stop", "", ""},
		{"Recordings.Delete", noContent, func(_ *Client, h *Sandbox) error { return h.Recordings.Delete(ctx, "rec_1") },
			"DELETE", sb + "/desktop/recordings/rec_1", "", ""},
		{"Recordings.Download", func(w http.ResponseWriter) { _, _ = io.WriteString(w, "mp4") }, func(_ *Client, h *Sandbox) error {
			r, err := h.Recordings.Download(ctx, "rec_1")
			if err != nil {
				return err
			}
			data, err := io.ReadAll(r)
			if closeErr := r.Close(); err == nil {
				err = closeErr
			}
			if err == nil && string(data) != "mp4" {
				err = fmt.Errorf("read %q", data)
			}
			return err
		}, "GET", sb + "/desktop/recordings/rec_1/download", "", ""},

		{"Accessibility.GetTree", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Accessibility.GetTree(ctx, &GetDesktopA11YTreeParams{MaxDepth: Ptr(2)}))
		}, "GET", sb + "/desktop/a11y/tree", "max_depth=2", ""},
		{"Accessibility.FindNodes", obj, func(_ *Client, h *Sandbox) error {
			return ignore(h.Accessibility.FindNodes(ctx, DesktopA11YFindRequest{Role: Ptr("button")}))
		}, "POST", sb + "/desktop/a11y/find", "", `{"role":"button"}`},
		{"Accessibility.RunAction", noContent, func(_ *Client, h *Sandbox) error {
			return h.Accessibility.RunAction(ctx, DesktopA11YActionRequest{ID: "n1", Type: DesktopA11YActionRequestTypeInvoke})
		}, "POST", sb + "/desktop/a11y/action", "", `{"id":"n1","type":"invoke"}`},

		{"Networks.Create", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.Networks.Create(ctx, SandboxNetworkCreate{Name: "mesh", Provider: SandboxNetworkCreateProviderModal}))
		}, "POST", "/v1/networks", "", `{"name":"mesh","provider":"modal"}`},
		{"Networks.List", list, func(c *Client, _ *Sandbox) error { return ignore(c.Networks.List(ctx)) }, "GET", "/v1/networks", "", ""},
		{"Networks.Get", obj, func(c *Client, _ *Sandbox) error { return ignore(c.Networks.Get(ctx, "net_1")) }, "GET", "/v1/networks/net_1", "", ""},
		{"Networks.Delete", noContent, func(c *Client, _ *Sandbox) error { return c.Networks.Delete(ctx, "net_1") },
			"DELETE", "/v1/networks/net_1", "", ""},
		{"EgressSecrets.List", list, func(c *Client, _ *Sandbox) error { return ignore(c.EgressSecrets.List(ctx)) },
			"GET", "/v1/egress-secrets", "", ""},
		{"EgressSecrets.Put", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.EgressSecrets.Put(ctx, "github", EgressSecretPut{Hosts: []string{"api.github.com"}, Value: Ptr("Bearer t")}))
		}, "PUT", "/v1/egress-secrets/github", "", `{"hosts":["api.github.com"],"value":"Bearer t"}`},
		{"EgressSecrets.Delete", noContent, func(c *Client, _ *Sandbox) error { return c.EgressSecrets.Delete(ctx, "github") },
			"DELETE", "/v1/egress-secrets/github", "", ""},
		{"MCPSecrets.List", list, func(c *Client, _ *Sandbox) error { return ignore(c.MCPSecrets.List(ctx)) }, "GET", "/v1/mcp-secrets", "", ""},
		{"MCPSecrets.Put", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.MCPSecrets.Put(ctx, "exa", MCPSecretPut{Field: "apiKey", ProviderKey: "default", Server: "exa"}))
		}, "PUT", "/v1/mcp-secrets/exa", "", `{"field":"apiKey","provider_key":"default","server":"exa"}`},
		{"MCPSecrets.Delete", noContent, func(c *Client, _ *Sandbox) error { return c.MCPSecrets.Delete(ctx, "exa") },
			"DELETE", "/v1/mcp-secrets/exa", "", ""},
		{"ProviderTemplates.List", list, func(c *Client, _ *Sandbox) error {
			return ignore(c.ProviderTemplates.List(ctx, "e2b", &ListProviderTemplatesParams{MeadowOnly: Ptr(true)}))
		}, "GET", "/v1/providers/e2b/templates", "meadow_only=true", ""},
		{"ProviderTemplates.Cleanup", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.ProviderTemplates.Cleanup(ctx, "e2b", &ProviderTemplateCleanupRequest{OlderThanSeconds: Ptr(3600)}))
		}, "POST", "/v1/providers/e2b/templates/cleanup", "", `{"older_than_seconds":3600}`},
		{"ProviderTemplates.ListTags", list, func(c *Client, _ *Sandbox) error {
			return ignore(c.ProviderTemplates.ListTags(ctx, "e2b", "meadow-1"))
		}, "GET", "/v1/providers/e2b/templates/tags", "template=meadow-1", ""},
		{"ProviderTemplates.AssignTags", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.ProviderTemplates.AssignTags(ctx, "e2b", ProviderTemplateTagsAssignRequest{Target: "meadow-1:v1", Tags: []string{"prod"}}))
		}, "POST", "/v1/providers/e2b/templates/tags", "", `{"target":"meadow-1:v1","tags":["prod"]}`},
		{"ProviderTemplates.DeleteTags", noContent, func(c *Client, _ *Sandbox) error {
			return c.ProviderTemplates.DeleteTags(ctx, "e2b", ProviderTemplateTagsDeleteRequest{Template: "meadow-1", Tags: []string{"prod"}})
		}, "DELETE", "/v1/providers/e2b/templates/tags", "", `{"template":"meadow-1","tags":["prod"]}`},
		{"ProviderWebhooks.ListE2B", list, func(c *Client, _ *Sandbox) error { return ignore(c.ProviderWebhooks.ListE2B(ctx)) },
			"GET", "/v1/webhooks/providers/e2b", "", ""},
		{"ProviderWebhooks.CreateE2B", obj, func(c *Client, _ *Sandbox) error { return ignore(c.ProviderWebhooks.CreateE2B(ctx)) },
			"POST", "/v1/webhooks/providers/e2b", "", ""},
		{"ProviderWebhooks.DeleteE2B", noContent, func(c *Client, _ *Sandbox) error { return c.ProviderWebhooks.DeleteE2B(ctx, "pwh_1") },
			"DELETE", "/v1/webhooks/providers/e2b/pwh_1", "", ""},
		{"Providers.GetAccountFacts", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.Providers.GetAccountFacts(ctx, "blaxel", &GetProviderAccountFactsParams{Region: Ptr("us-pdx-1")}))
		}, "GET", "/v1/providers/blaxel/account", "region=us-pdx-1", ""},
		{"Images.GetBuildLogs", list, func(c *Client, _ *Sandbox) error {
			return ignore(c.Images.GetBuildLogs(ctx, "img_1", "modal", &GetImageBuildLogsParams{Limit: Ptr(100)}))
		}, "GET", "/v1/images/img_1/builds/modal/logs", "limit=100", ""},
		{"Volumes.Fork", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.Volumes.Fork(ctx, "vol_1", VolumeFork{Name: "copy"}, nil))
		}, "POST", "/v1/volumes/vol_1/fork", "", `{"name":"copy"}`},
		{"ProviderKeys.SetZDR", obj, func(c *Client, _ *Sandbox) error {
			return ignore(c.ProviderKeys.SetZDR(ctx, ProviderSlugAnthropic, "default", ProviderKeyZDRAttestationWrite{
				Basis: ProviderKeyZDRAttestationWriteBasisContract, Covers: []string{"chat"}, TermsVersion: "2026-12-04",
			}))
		}, "PUT", "/v1/provider-keys/anthropic/keys/default/zdr", "", `{"basis":"contract","covers":["chat"],"terms_version":"2026-12-04"}`},
		{"ProviderKeys.DeleteZDR", noContent, func(c *Client, _ *Sandbox) error {
			return c.ProviderKeys.DeleteZDR(ctx, ProviderSlugAnthropic, "default")
		}, "DELETE", "/v1/provider-keys/anthropic/keys/default/zdr", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeAPI(t, tc.reply)
			h := c.Sandboxes.handle(SandboxObject{ID: sbx})
			if err := tc.run(c, h); err != nil {
				t.Fatal(err)
			}
			got := f.calls[0]
			body := got.Body
			if tc.name == "Sidecars.WriteFile" {
				if body != "raw" || got.Header.Get("Content-Type") != "application/octet-stream" {
					t.Fatalf("sent %q as %s", body, got.Header.Get("Content-Type"))
				}
				body = ""
			}
			if got.Method != tc.method || got.Path != tc.path || !sameQuery(got.Query, tc.query) || !sameJSON(body, tc.body) {
				t.Fatalf("sent %s %s?%s %q, want %s %s?%s %q", got.Method, got.Path, got.Query, got.Body, tc.method, tc.path, tc.query, tc.body)
			}
		})
	}
}

// TestRoundTwoSandboxMethodsReturnHandles checks that Fork and Recover
// return Sandbox handles with their sub-objects, and that Recover and
// Pause on a handle update its fields.
func TestRoundTwoSandboxMethodsReturnHandles(t *testing.T) {
	ctx := context.Background()
	fork := `{"object":"list","source_sandbox_id":"` + sbx + `","data":[` +
		`{"index":0,"sandbox":{"id":"sbx_fork_1","status":"running"}},{"index":1,"sandbox":{"id":"sbx_fork_2","status":"starting"}}]}`
	_, c := newFakeAPI(t,
		reply(http.StatusAccepted, fork),
		jsonReply(`{"id":"`+sbx+`","status":"running"}`),
		jsonReply(`{"id":"`+sbx+`","status":"paused"}`))
	h := c.Sandboxes.handle(SandboxObject{ID: sbx, Status: SandboxStatusFailed})
	forks, err := h.Fork(ctx, SandboxForkCreate{Count: Ptr(2)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(forks) != 2 || forks[0].ID != "sbx_fork_1" || forks[1].ID != "sbx_fork_2" {
		t.Fatalf("forks %v", forks)
	}
	for _, f := range forks {
		if f.Files == nil || f.Ports == nil || f.Sidecars == nil || f.Code == nil || f.Recordings == nil ||
			f.Accessibility == nil || f.Mounts == nil || f.SSH == nil || f.service == nil {
			t.Fatalf("fork %s is not a whole handle", f.ID)
		}
	}
	if err := h.Recover(ctx); err != nil || h.Status != SandboxStatusRunning {
		t.Fatalf("recover: %v, status %s", err, h.Status)
	}
	if err := h.Pause(ctx, &SandboxPauseRequest{Force: Ptr(true)}); err != nil || h.Status != SandboxStatusPaused {
		t.Fatalf("pause: %v, status %s", err, h.Status)
	}
}

// TestForkWithAFailedCopy checks that a fork batch with a failed entry
// returns a SandboxFailedError with the forks that started, and hides what
// the request sent.
func TestForkWithAFailedCopy(t *testing.T) {
	label := "fork-label-0000"
	fork := `{"object":"list","data":[{"index":0,"sandbox":{"id":"sbx_fork_1","status":"running"}},` +
		`{"index":1,"error":{"code":"provider_error","message":"refused ` + label + `"}}]}`
	_, c := newFakeAPI(t, reply(http.StatusAccepted, fork, "X-Request-Id", "req_0001"))
	_, err := c.Sandboxes.Fork(context.Background(), sbx, SandboxForkCreate{Count: Ptr(2), Labels: &map[string]string{"team": label}}, nil)
	var failed *SandboxFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("got %v", err)
	}
	if failed.Failed != 1 || len(failed.StartedIDs) != 1 || failed.StartedIDs[0] != "sbx_fork_1" || failed.RequestID != "req_0001" {
		t.Fatalf("error %+v", failed)
	}
	if strings.Contains(err.Error(), label) || strings.Contains(fmt.Sprintf("%+v", failed), label) {
		t.Fatalf("the error repeats what the request sent: %v", err)
	}
}

func TestForkSendsOneIdempotencyKeyAcrossRetries(t *testing.T) {
	f, c := newFakeAPI(t, reply(http.StatusInternalServerError, `{"error":{"message":"x"}}`), reply(http.StatusAccepted, `{"object":"list","data":[]}`))
	if _, err := c.Sandboxes.Fork(context.Background(), sbx, SandboxForkCreate{}, nil); err != nil {
		t.Fatal(err)
	}
	first, second := f.calls[0].Header.Get("Idempotency-Key"), f.calls[1].Header.Get("Idempotency-Key")
	if len(f.calls) != 2 || first == "" || first != second {
		t.Fatalf("%d calls, keys %q %q", len(f.calls), first, second)
	}
}

// TestRoundTwoCallsThatRunSomethingAreSentOnce checks that the calls that
// would run or make something twice are not sent again after a 5xx, and
// that a safe one is.
func TestRoundTwoCallsThatRunSomethingAreSentOnce(t *testing.T) {
	ctx := context.Background()
	fail := reply(http.StatusInternalServerError, `{"error":{"message":"boom"}}`)
	once := map[string]func(c *Client) error{
		"Code.Run": func(c *Client) error {
			_, err := c.Code.Run(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "x"})
			return err
		},
		"Sidecars.Exec": func(c *Client) error {
			_, err := c.Sidecars.Exec(ctx, sbx, "proxy", SandboxSidecarExec{Command: []string{"true"}})
			return err
		},
		"Sidecars.Start":   func(c *Client) error { _, err := c.Sidecars.Start(ctx, sbx, SandboxSidecarCreate{}); return err },
		"Recordings.Start": func(c *Client) error { _, err := c.Recordings.Start(ctx, sbx, nil); return err },
		"Accessibility.RunAction": func(c *Client) error {
			return c.Accessibility.RunAction(ctx, sbx, DesktopA11YActionRequest{ID: "n", Type: DesktopA11YActionRequestTypeInvoke})
		},
		"Networks.Create":            func(c *Client) error { _, err := c.Networks.Create(ctx, SandboxNetworkCreate{}); return err },
		"ProviderWebhooks.CreateE2B": func(c *Client) error { _, err := c.ProviderWebhooks.CreateE2B(ctx); return err },
		"Sandboxes.Mount":            func(c *Client) error { return c.Sandboxes.Mount(ctx, sbx, SandboxMountCreate{Path: "/m"}) },
	}
	for name, run := range once {
		t.Run(name, func(t *testing.T) {
			f, c := newFakeAPI(t, fail)
			if err := run(c); err == nil || f.callCount() != 1 {
				t.Fatalf("%d calls, error %v", f.callCount(), err)
			}
		})
	}
	f, c := newFakeAPI(t, fail, jsonReply(`{"name":"github"}`))
	if _, err := c.EgressSecrets.Put(ctx, "github", EgressSecretPut{Hosts: []string{"h"}}); err != nil || f.callCount() != 2 {
		t.Fatalf("a PUT is retried: %d calls, %v", f.callCount(), err)
	}
}

// TestSecretValuesStayOutOfErrors checks that an error answer that echoes
// a secret value of the request prints without it.
func TestSecretValuesStayOutOfErrors(t *testing.T) {
	ctx := context.Background()
	secret := "egress-value-0000-0000"
	echo := reply(http.StatusBadRequest, `{"error":{"type":"invalid_request","code":"bad","message":"refused `+secret+`"}}`)
	runs := map[string]func(c *Client) error{
		"EgressSecrets.Put": func(c *Client) error {
			_, err := c.EgressSecrets.Put(ctx, "github", EgressSecretPut{Hosts: []string{"h"}, Value: Ptr(secret)})
			return err
		},
		"MCPSecrets.Put": func(c *Client) error {
			_, err := c.MCPSecrets.Put(ctx, "exa", MCPSecretPut{Field: "apiKey", ProviderKey: "p", Server: "exa", Value: Ptr(secret)})
			return err
		},
		"Code.Run": func(c *Client) error {
			_, err := c.Code.Run(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: secret})
			return err
		},
		"Sidecars.WriteFile": func(c *Client) error { return c.Sidecars.WriteFile(ctx, sbx, "proxy", "/f", []byte(secret)) },
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			_, c := newFakeAPI(t, echo)
			err := run(c)
			if err == nil {
				t.Fatal("no error")
			}
			for _, out := range formats(err) {
				if strings.Contains(out, secret) {
					t.Fatalf("the error printed the value: %s", out)
				}
			}
		})
	}
}

// TestRoundTwoHiddenFields checks that the new types that hold a credential
// or output print it hidden, and that encoding/json keeps it.
func TestRoundTwoHiddenFields(t *testing.T) {
	values := map[string]struct {
		v      any
		hidden string
		shown  string
	}{
		"ExecAttach":             {ExecAttach{Ticket: "mdw_pty_0000", WebsocketURL: "wss://t.example/0000"}, "mdw_pty_0000", "[redacted]"},
		"MCPGatewayToken":        {MCPGatewayToken{Token: "mcp-token-0000", URL: "https://gw.example/mcp"}, "mcp-token-0000", "[redacted]"},
		"MCPGatewayToken URL":    {MCPGatewayToken{Token: "t", URL: "https://gw.example/mcp-0000"}, "gw.example/mcp-0000", "[redacted]"},
		"ProviderWebhookCreated": {ProviderWebhookCreated{ID: "pwh_1", Secret: "whsec_0000"}, "whsec_0000", "[redacted]"},
		"EgressSecretPut":        {EgressSecretPut{Hosts: []string{"h"}, Value: Ptr("Bearer egress-0000")}, "egress-0000", "[redacted]"},
		"MCPSecretPut":           {MCPSecretPut{Server: "exa", Value: Ptr("mcp-value-0000")}, "mcp-value-0000", "[redacted]"},
		"SandboxSidecarExecResult": {SandboxSidecarExecResult{Stdout: "sidecar-output-0000"}, "sidecar-output-0000",
			"[19 bytes]"},
		"CodeRunResult": {CodeRunResult{Stdout: "code-output-0000", Results: []CodeResult{{Main: true, Text: Ptr("code-result-0000")}}},
			"code-output-0000", "[16 bytes]"},
		"CodeRunResult result": {CodeRunResult{Results: []CodeResult{{Main: true, Text: Ptr("code-result-0000")}}},
			"code-result-0000", "[16 bytes]"},
		"SandboxLogEntry":   {SandboxLogEntry{Message: "log-line-0000"}, "log-line-0000", "[13 bytes]"},
		"ImageBuildLogList": {ImageBuildLogList{Data: []ImageBuildLogEntry{{Message: "build-line-0000"}}}, "build-line-0000", "[15 bytes]"},
		"CodeRunEvent":      {CodeRunEvent{Event: "stdout", Text: "event-output-0000"}, "event-output-0000", "[17 bytes]"},
	}
	for name, tt := range values {
		t.Run(name, func(t *testing.T) {
			for _, out := range formats(tt.v) {
				if strings.Contains(out, tt.hidden) || !strings.Contains(out, tt.shown) {
					t.Fatalf("printed %s", out)
				}
			}
			if name == "CodeRunEvent" {
				return
			}
			raw, err := json.Marshal(tt.v)
			if err != nil || !strings.Contains(string(raw), tt.hidden) {
				t.Fatalf("encoding/json must keep the value: %s %v", raw, err)
			}
		})
	}
}

func TestRoundTwoSpecExamples(t *testing.T) {
	ctx := context.Background()
	t.Run("CreateMCPToken", func(t *testing.T) {
		_, c := newFakeAPI(t, jsonReply(specExample(t, "post", "/v1/sandboxes/{sandbox_id}/mcp/token", "200", "application/json", "")))
		got, err := c.Sandboxes.CreateMCPToken(ctx, sbx)
		if err != nil || got.Token == "" || got.URL == "" || len(got.McpServers) != 1 {
			t.Fatalf("%v %v", got, err)
		}
		if out := fmt.Sprint(got); strings.Contains(out, got.Token) {
			t.Fatalf("printed the token: %s", out)
		}
	})
	t.Run("CreateE2B", func(t *testing.T) {
		_, c := newFakeAPI(t, reply(http.StatusCreated, specExample(t, "post", "/v1/webhooks/providers/e2b", "201", "application/json", "")))
		got, err := c.ProviderWebhooks.CreateE2B(ctx)
		if err != nil || got.Secret == "" || got.Provider != "e2b" {
			t.Fatalf("%v %v", got, err)
		}
		if out := fmt.Sprintf("%+v", got); strings.Contains(out, got.Secret) {
			t.Fatalf("printed the secret: %s", out)
		}
	})
	t.Run("EgressSecrets.List", func(t *testing.T) {
		_, c := newFakeAPI(t, jsonReply(specExample(t, "get", "/v1/egress-secrets", "200", "application/json", "")))
		got, err := c.EgressSecrets.List(ctx)
		if err != nil || len(got) != 1 || got[0].Name != "github" || len(got[0].Hosts) != 1 {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("ListE2B", func(t *testing.T) {
		_, c := newFakeAPI(t, jsonReply(specExample(t, "get", "/v1/webhooks/providers/e2b", "200", "application/json", "")))
		got, err := c.ProviderWebhooks.ListE2B(ctx)
		if err != nil || len(got) != 1 || got[0].ID == "" {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("Code.Run", func(t *testing.T) {
		_, c := newFakeAPI(t, jsonReply(specExample(t, "post", "/v1/sandboxes/{sandbox_id}/code", "200", "application/json", "")))
		got, err := c.Code.Run(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "x = 41\nx + 1"})
		if err != nil || len(got.Results) != 1 || got.Results[0].Text == nil || *got.Results[0].Text != "42" || !got.Results[0].Main {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("Recordings.Stop", func(t *testing.T) {
		body := specExample(t, "post", "/v1/sandboxes/{sandbox_id}/desktop/recordings/{recording_id}/stop", "200", "application/json", "")
		_, c := newFakeAPI(t, jsonReply(body))
		got, err := c.Recordings.Stop(ctx, sbx, "rec_1")
		if err != nil || got.ID == "" || got.Status == "" {
			t.Fatalf("%v %v", got, err)
		}
	})
}

func TestListLogsPages(t *testing.T) {
	f, c := newFakeAPI(t,
		jsonReply(`{"object":"list","provider":"e2b","sandbox_id":"`+sbx+`","data":[{"timestamp":"2026-01-01T00:00:00Z","message":"a","truncated":false,"level":null,"stream":null}],"has_more":true,"next_cursor":"cur_1"}`),
		jsonReply(`{"object":"list","data":[{"timestamp":"2026-01-01T00:00:01Z","message":"b","truncated":false,"level":null,"stream":null}],"has_more":false,"next_cursor":"cur_2"}`))
	page, err := c.Sandboxes.ListLogs(context.Background(), sbx, &GetSandboxLogsParams{Limit: Ptr(1)})
	if err != nil {
		t.Fatal(err)
	}
	var messages []string
	for entry, err := range page.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		messages = append(messages, entry.Message)
	}
	if strings.Join(messages, ",") != "a,b" || !sameQuery(f.calls[1].Query, "cursor=cur_1&limit=1") {
		t.Fatalf("messages %v, second query %s", messages, f.calls[1].Query)
	}
}

func TestCodeRunStream(t *testing.T) {
	ctx := context.Background()
	events := "event: stdout\ndata: \"hello \"\n\n" +
		"event: stdout\ndata: {\"text\":\"world\"}\n\n" +
		"event: stderr\ndata: warn\n\n" +
		"event: result\ndata: {\"main\":true,\"text\":\"42\"}\n\n" +
		"event: error\ndata: {\"name\":\"ZeroDivisionError\",\"value\":\"division by zero\",\"traceback\":\"tb\"}\n\n" +
		"event: done\ndata: {\"context_id\":\"ctx_1\",\"duration_ms\":12}\n\n"
	t.Run("Next", func(t *testing.T) {
		f, c := newFakeAPI(t, sseReply(events))
		st, err := c.Code.RunStream(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "1/0"})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var names []string
		for st.Next() {
			names = append(names, st.Event().Event)
		}
		if err := st.Err(); err != nil {
			t.Fatal(err)
		}
		if strings.Join(names, ",") != "stdout,stdout,stderr,result,error,done" {
			t.Fatalf("events %v", names)
		}
		if !sameJSON(f.calls[0].Body, `{"language":"python","code":"1/0","stream":true}`) || f.calls[0].Header.Get("Accept") != "text/event-stream" {
			t.Fatalf("sent %s with Accept %s", f.calls[0].Body, f.calls[0].Header.Get("Accept"))
		}
	})
	t.Run("Wait", func(t *testing.T) {
		_, c := newFakeAPI(t, sseReply(events))
		st, err := c.Code.RunStream(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "1/0"})
		if err != nil {
			t.Fatal(err)
		}
		got, err := st.Wait()
		if err != nil {
			t.Fatal(err)
		}
		if got.Stdout != "hello world" || got.Stderr != "warn" || len(got.Results) != 1 || got.Error == nil ||
			got.Error.Name != "ZeroDivisionError" || got.ContextID == nil || *got.ContextID != "ctx_1" || got.DurationMs != 12 {
			t.Fatalf("result %+v", got)
		}
	})
	t.Run("API error", func(t *testing.T) {
		secret := "code-secret-0000"
		_, c := newFakeAPI(t, sseReply("event: error\ndata: {\"error\":{\"code\":\"internal\",\"message\":\"failed on "+secret+"\"}}\n\n"))
		st, err := c.Code.RunStream(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: secret})
		if err != nil {
			t.Fatal(err)
		}
		_, err = st.Wait()
		var streamErr *StreamError
		if !errors.As(err, &streamErr) {
			t.Fatalf("got %v", err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("the error repeats the code: %v", err)
		}
	})
	t.Run("no done event", func(t *testing.T) {
		_, c := newFakeAPI(t, sseReply("event: stdout\ndata: \"x\"\n\n"))
		st, err := c.Code.RunStream(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "x"})
		if err != nil {
			t.Fatal(err)
		}
		var streamErr *StreamError
		if _, err := st.Wait(); !errors.As(err, &streamErr) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("bad result", func(t *testing.T) {
		_, c := newFakeAPI(t, sseReply("event: result\ndata: [1]\n\n"))
		st, err := c.Code.RunStream(ctx, sbx, CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "x"})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if st.Next() {
			t.Fatal("a bad result was returned")
		}
		var streamErr *StreamError
		if !errors.As(st.Err(), &streamErr) {
			t.Fatalf("got %v", st.Err())
		}
	})
}
