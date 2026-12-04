package meadow

import (
	"context"
)

// morePublicCalls are the publicCalls of the operations the second round
// added: sidecars, code runs, recordings, accessibility, networks, secrets,
// provider templates and webhooks, and the rest.
func morePublicCalls() []publicCall {
	handle := func(c *Client) *Sandbox { return c.Sandboxes.handle(SandboxObject{ID: fmtID}) }
	code := CodeRunRequest{Language: CodeRunRequestLanguagePython, Code: "1 + 1"}
	sidecar := SandboxSidecarCreate{Name: "proxy", Image: "envoyproxy/envoy:v1"}
	sidecarExec := SandboxSidecarExec{Command: []string{"true"}}
	find := DesktopA11YFindRequest{Role: Ptr("button")}
	act := DesktopA11YActionRequest{ID: "node_0001", Type: DesktopA11YActionRequestTypeInvoke}
	egress := EgressSecretPut{Hosts: []string{"api.example.com"}, Header: Ptr("Authorization"), Value: Ptr("Bearer tok-0000")}
	mcp := MCPSecretPut{Field: "apiKey", ProviderKey: "default", Server: "exa", Value: Ptr("mcp-0000")}
	zdr := ProviderKeyZDRAttestationWrite{Basis: ProviderKeyZDRAttestationWriteBasisContract, Covers: []string{"chat"}, TermsVersion: "2026-12-04"}
	return []publicCall{
		{covers: []string{"SandboxesService.Fork"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Fork(ctx, fmtID, SandboxForkCreate{Count: Ptr(1)}, nil))
		}},
		{covers: []string{"Sandbox.Fork"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Fork(ctx, SandboxForkCreate{}, &ForkSandboxParams{Wait: Ptr(true)}))
		}},
		{covers: []string{"SandboxesService.Recover"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Recover(ctx, fmtID))
		}},
		{covers: []string{"Sandbox.Recover"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Recover(ctx))
		}},
		{covers: []string{"SandboxesService.ListLogs"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.ListLogs(ctx, fmtID, &GetSandboxLogsParams{Limit: Ptr(10)}))
		}},
		{covers: []string{"Sandbox.ListLogs"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).ListLogs(ctx, nil))
		}},
		{covers: []string{"SandboxesService.GetMetrics"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetMetrics(ctx, fmtID, nil))
		}},
		{covers: []string{"Sandbox.GetMetrics"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetMetrics(ctx, nil))
		}},
		{covers: []string{"SandboxesService.ReloadVolumes", "SandboxesService.Mount", "SandboxesService.Unmount", "SandboxesService.RevokeSSHAccess"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				return none(firstErr(
					c.Sandboxes.ReloadVolumes(ctx, fmtID),
					c.Sandboxes.Mount(ctx, fmtID, SandboxMountCreate{Path: "/data"}),
					c.Sandboxes.Unmount(ctx, fmtID, "/data"),
					c.Sandboxes.RevokeSSHAccess(ctx, fmtID),
				))
			}},
		{covers: []string{"Sandbox.ReloadVolumes", "SandboxMounts.Add", "SandboxMounts.Remove", "SandboxSSH.Revoke"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				h := handle(c)
				return none(firstErr(
					h.ReloadVolumes(ctx),
					h.Mounts.Add(ctx, SandboxMountCreate{Path: "/data", SnapshotID: Ptr(fmtID)}),
					h.Mounts.Remove(ctx, "/data"),
					h.SSH.Revoke(ctx),
				))
			}},
		{covers: []string{"SandboxSSH.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).SSH.Create(ctx, nil))
		}},
		{covers: []string{"SandboxesService.AttachExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.AttachExec(ctx, fmtID, fmtID, &AttachExecParams{Mode: Ptr(AttachExecParamsModeRead)}))
		}},
		{covers: []string{"Sandbox.AttachExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).AttachExec(ctx, fmtID, nil))
		}},
		{covers: []string{"SandboxesService.CreateMCPToken"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.CreateMCPToken(ctx, fmtID))
		}},
		{covers: []string{"Sandbox.CreateMCPToken"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).CreateMCPToken(ctx))
		}},
		{covers: []string{"SandboxesService.GetDesktopInfo"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetDesktopInfo(ctx, fmtID))
		}},
		{covers: []string{"Sandbox.GetDesktopInfo"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetDesktopInfo(ctx))
		}},
		{covers: []string{"SandboxesService.ListDesktopWindows"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.ListDesktopWindows(ctx, fmtID, &ListDesktopWindowsParams{Application: Ptr("xterm")}))
		}},
		{covers: []string{"Sandbox.ListDesktopWindows"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).ListDesktopWindows(ctx, nil))
		}},

		{covers: []string{"SidecarsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sidecars.List(ctx, fmtID))
		}},
		{covers: []string{"SidecarsService.Start"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sidecars.Start(ctx, fmtID, sidecar))
		}},
		{covers: []string{"SidecarsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sidecars.Get(ctx, fmtID, "proxy"))
		}},
		{covers: []string{"SidecarsService.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sidecars.Exec(ctx, fmtID, "proxy", sidecarExec))
		}},
		{covers: []string{"SidecarsService.ReadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sidecars.ReadFile(ctx, fmtID, "proxy", "/etc/hosts"))
		}},
		{covers: []string{"SidecarsService.Terminate", "SidecarsService.WriteFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(firstErr(c.Sidecars.Terminate(ctx, fmtID, "proxy"), c.Sidecars.WriteFile(ctx, fmtID, "proxy", "/f", []byte("x"))))
		}},
		{covers: []string{"SandboxSidecarOps.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Sidecars.List(ctx))
		}},
		{covers: []string{"SandboxSidecarOps.Start"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Sidecars.Start(ctx, sidecar))
		}},
		{covers: []string{"SandboxSidecarOps.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Sidecars.Get(ctx, "proxy"))
		}},
		{covers: []string{"SandboxSidecarOps.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Sidecars.Exec(ctx, "proxy", sidecarExec))
		}},
		{covers: []string{"SandboxSidecarOps.ReadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Sidecars.ReadFile(ctx, "proxy", "/etc/hosts"))
		}},
		{covers: []string{"SandboxSidecarOps.Terminate", "SandboxSidecarOps.WriteFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			sc := handle(c).Sidecars
			return none(firstErr(sc.Terminate(ctx, "proxy"), sc.WriteFile(ctx, "proxy", "/f", []byte("x"))))
		}},

		{covers: []string{"CodeService.Run"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Code.Run(ctx, fmtID, code))
		}},
		{covers: []string{"CodeService.RunStream", "CodeRunStream.Next", "CodeRunStream.Event", "CodeRunStream.Err", "CodeRunStream.Close"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				return drainCode(c.Code.RunStream(ctx, fmtID, code))
			}},
		{covers: []string{"CodeRunStream.Wait"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			st, err := c.Code.RunStream(ctx, fmtID, code)
			if err != nil {
				return nil, err
			}
			return one(st.Wait())
		}},
		{covers: []string{"CodeService.ListContexts"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Code.ListContexts(ctx, fmtID))
		}},
		{covers: []string{"CodeService.DeleteContext", "CodeService.RestartContext"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(firstErr(c.Code.DeleteContext(ctx, fmtID, fmtID), c.Code.RestartContext(ctx, fmtID, fmtID)))
		}},
		{covers: []string{"SandboxCode.Run"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Code.Run(ctx, code))
		}},
		{covers: []string{"SandboxCode.RunStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return drainCode(handle(c).Code.RunStream(ctx, code))
		}},
		{covers: []string{"SandboxCode.ListContexts"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Code.ListContexts(ctx))
		}},
		{covers: []string{"SandboxCode.DeleteContext", "SandboxCode.RestartContext"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			sc := handle(c).Code
			return none(firstErr(sc.DeleteContext(ctx, fmtID), sc.RestartContext(ctx, fmtID)))
		}},

		{covers: []string{"RecordingsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Recordings.List(ctx, fmtID))
		}},
		{covers: []string{"RecordingsService.Start"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Recordings.Start(ctx, fmtID, &DesktopRecordingStart{Label: Ptr("demo")}))
		}},
		{covers: []string{"RecordingsService.Stop"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Recordings.Stop(ctx, fmtID, fmtID))
		}},
		{covers: []string{"RecordingsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Recordings.Delete(ctx, fmtID, fmtID))
		}},
		{covers: []string{"RecordingsService.Download"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(c.Recordings.Download(ctx, fmtID, fmtID))
		}},
		{covers: []string{"SandboxRecordings.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Recordings.List(ctx))
		}},
		{covers: []string{"SandboxRecordings.Start"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Recordings.Start(ctx, nil))
		}},
		{covers: []string{"SandboxRecordings.Stop"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Recordings.Stop(ctx, fmtID))
		}},
		{covers: []string{"SandboxRecordings.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).Recordings.Delete(ctx, fmtID))
		}},
		{covers: []string{"SandboxRecordings.Download"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(handle(c).Recordings.Download(ctx, fmtID))
		}},

		{covers: []string{"AccessibilityService.GetTree"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Accessibility.GetTree(ctx, fmtID, &GetDesktopA11YTreeParams{MaxDepth: Ptr(3)}))
		}},
		{covers: []string{"AccessibilityService.FindNodes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Accessibility.FindNodes(ctx, fmtID, find))
		}},
		{covers: []string{"AccessibilityService.RunAction"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Accessibility.RunAction(ctx, fmtID, act))
		}},
		{covers: []string{"SandboxAccessibility.GetTree"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Accessibility.GetTree(ctx, nil))
		}},
		{covers: []string{"SandboxAccessibility.FindNodes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Accessibility.FindNodes(ctx, find))
		}},
		{covers: []string{"SandboxAccessibility.RunAction"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).Accessibility.RunAction(ctx, act))
		}},

		{covers: []string{"NetworksService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.Create(ctx, SandboxNetworkCreate{Name: "mesh", Provider: SandboxNetworkCreateProviderModal}))
		}},
		{covers: []string{"NetworksService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.List(ctx))
		}},
		{covers: []string{"NetworksService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.Get(ctx, fmtID))
		}},
		{covers: []string{"NetworksService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Networks.Delete(ctx, fmtID))
		}},
		{covers: []string{"EgressSecretsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.EgressSecrets.List(ctx))
		}},
		{covers: []string{"EgressSecretsService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.EgressSecrets.Put(ctx, "github", egress))
		}},
		{covers: []string{"EgressSecretsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.EgressSecrets.Delete(ctx, "github"))
		}},
		{covers: []string{"MCPSecretsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.MCPSecrets.List(ctx))
		}},
		{covers: []string{"MCPSecretsService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.MCPSecrets.Put(ctx, "exa", mcp))
		}},
		{covers: []string{"MCPSecretsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.MCPSecrets.Delete(ctx, "exa"))
		}},
		{covers: []string{"ProviderTemplatesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderTemplates.List(ctx, "e2b", &ListProviderTemplatesParams{MeadowOnly: Ptr(true)}))
		}},
		{covers: []string{"ProviderTemplatesService.Cleanup"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderTemplates.Cleanup(ctx, "e2b", nil))
		}},
		{covers: []string{"ProviderTemplatesService.ListTags"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderTemplates.ListTags(ctx, "e2b", "meadow-0000"))
		}},
		{covers: []string{"ProviderTemplatesService.AssignTags"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderTemplates.AssignTags(ctx, "e2b", ProviderTemplateTagsAssignRequest{Target: "meadow-0000:v1", Tags: []string{"prod"}}))
		}},
		{covers: []string{"ProviderTemplatesService.DeleteTags"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.ProviderTemplates.DeleteTags(ctx, "e2b", ProviderTemplateTagsDeleteRequest{Template: "meadow-0000", Tags: []string{"prod"}}))
		}},
		{covers: []string{"ProviderWebhooksService.ListE2B"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderWebhooks.ListE2B(ctx))
		}},
		{covers: []string{"ProviderWebhooksService.CreateE2B"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderWebhooks.CreateE2B(ctx))
		}},
		{covers: []string{"ProviderWebhooksService.DeleteE2B"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.ProviderWebhooks.DeleteE2B(ctx, fmtID))
		}},
		{covers: []string{"ProvidersService.GetAccountFacts"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Providers.GetAccountFacts(ctx, "blaxel", nil))
		}},
		{covers: []string{"ImagesService.GetBuildLogs"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.GetBuildLogs(ctx, fmtID, "modal", &GetImageBuildLogsParams{Limit: Ptr(10)}))
		}},
		{covers: []string{"VolumesService.Fork"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Volumes.Fork(ctx, fmtID, VolumeFork{Name: "copy"}, nil))
		}},
		{covers: []string{"ProviderKeysService.SetZDR"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.SetZDR(ctx, ProviderSlugAnthropic, "default", zdr))
		}},
		{covers: []string{"ProviderKeysService.DeleteZDR"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.ProviderKeys.DeleteZDR(ctx, ProviderSlugAnthropic, "default"))
		}},
	}
}

func drainCode(st *CodeRunStream, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	vals := []any{st}
	for st.Next() {
		vals = append(vals, st.Event())
	}
	if err := st.Err(); err != nil {
		return vals, err
	}
	return append(vals, st), st.Close()
}
