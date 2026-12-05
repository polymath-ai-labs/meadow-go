package meadow

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// operationMethods maps every operation id of openapi.yaml to the method that
// sends it, as Service.Method on [Client]. The Python and Node SDKs have the
// same table, with their own casing. AgentCredentials.Put and Delete send
// the named route when they get a name, and the unnamed one otherwise.
// createSandbox with count is also sent by Sandboxes.CreateBatch, and
// createImage with builds by Images.Register.
var operationMethods = map[string]string{
	"createSandbox":              "Sandboxes.Create",
	"listSandboxes":              "Sandboxes.List",
	"routeSandbox":               "Sandboxes.PreviewRoute",
	"getSandbox":                 "Sandboxes.Get",
	"updateSandbox":              "Sandboxes.Update",
	"deleteSandbox":              "Sandboxes.Delete",
	"execInSandbox":              "Sandboxes.Exec",
	"getExec":                    "Sandboxes.GetExec",
	"killExec":                   "Sandboxes.KillExec",
	"writeExecStdin":             "Sandboxes.WriteStdin",
	"getPort":                    "Sandboxes.GetPortAccess",
	"createSshAccess":            "Sandboxes.CreateSSHAccess",
	"uploadFile":                 "Sandboxes.UploadFile",
	"downloadFile":               "Sandboxes.DownloadFile",
	"pauseSandbox":               "Sandboxes.Pause",
	"resumeSandbox":              "Sandboxes.Resume",
	"createSnapshot":             "Sandboxes.Snapshot",
	"getDesktopScreen":           "Sandboxes.GetDesktopScreen",
	"sendDesktopInput":           "Sandboxes.SendDesktopInput",
	"getDesktopStream":           "Sandboxes.GetDesktopStream",
	"listSnapshots":              "Snapshots.List",
	"getSnapshot":                "Snapshots.Get",
	"deleteSnapshot":             "Snapshots.Delete",
	"createVolume":               "Volumes.Create",
	"listVolumes":                "Volumes.List",
	"getVolume":                  "Volumes.Get",
	"deleteVolume":               "Volumes.Delete",
	"listProviders":              "Providers.List",
	"getProvider":                "Providers.Get",
	"createImage":                "Images.Create",
	"listImages":                 "Images.List",
	"getImage":                   "Images.Get",
	"deleteImage":                "Images.Delete",
	"createBuildContext":         "Images.CreateBuildContext",
	"createProject":              "Projects.Create",
	"listProjects":               "Projects.List",
	"getProject":                 "Projects.Get",
	"updateProject":              "Projects.Update",
	"deleteProject":              "Projects.Delete",
	"listProjectMembers":         "Projects.ListMembers",
	"addProjectMember":           "Projects.AddMember",
	"removeProjectMember":        "Projects.RemoveMember",
	"getProjectBudget":           "Budgets.GetProject",
	"putProjectBudget":           "Budgets.SetProject",
	"deleteProjectBudget":        "Budgets.DeleteProject",
	"getAccountBudget":           "Budgets.Get",
	"putAccountBudget":           "Budgets.Set",
	"deleteAccountBudget":        "Budgets.Delete",
	"createKey":                  "Keys.Create",
	"listKeys":                   "Keys.List",
	"getCurrentKey":              "Keys.GetCurrent",
	"getKey":                     "Keys.Get",
	"updateKey":                  "Keys.Update",
	"revokeKey":                  "Keys.Revoke",
	"rotateKey":                  "Keys.Rotate",
	"listProviderKeys":           "ProviderKeys.List",
	"putProviderKey":             "ProviderKeys.Set",
	"deleteProviderKey":          "ProviderKeys.Delete",
	"verifyProviderKey":          "ProviderKeys.Verify",
	"putNamedProviderKey":        "ProviderKeys.SetKey",
	"updateNamedProviderKey":     "ProviderKeys.UpdateKey",
	"deleteNamedProviderKey":     "ProviderKeys.DeleteKey",
	"verifyNamedProviderKey":     "ProviderKeys.VerifyKey",
	"reorderProviderKeys":        "ProviderKeys.Reorder",
	"listModalEnvironments":      "ProviderKeys.ListModalEnvironments",
	"listAgentCredentials":       "AgentCredentials.List",
	"putAgentCredential":         "AgentCredentials.Put",
	"putNamedAgentCredential":    "AgentCredentials.Put",
	"deleteAgentCredential":      "AgentCredentials.Delete",
	"deleteNamedAgentCredential": "AgentCredentials.Delete",
	"listAuditLogs":              "AuditLogs.List",
	"getUsage":                   "Usage.Get",
	"listUsageRequests":          "Usage.ListRequests",
	"getPricing":                 "Usage.GetPricing",
	"getRetention":               "Usage.GetRetention",
	"getGeneration":              "Usage.GetGeneration",
	"createAccessRequest":        "AccessRequests.Create",
	"getInviteLink":              "Invites.GetLink",
	"listInvites":                "Invites.List",
	"createInvite":               "Invites.Create",
	"revokeInvite":               "Invites.Revoke",
	"acceptInvite":               "Invites.Accept",
	"resendInvite":               "Invites.Resend",
	"getMe":                      "Me.Get",
	"getMyPreferences":           "Me.GetPreferences",
	"putMyPreferences":           "Me.SetPreferences",
	"listMembers":                "Members.List",
	"updateMember":               "Members.Update",
	"removeMember":               "Members.Remove",
	"bulkReadFiles":              "Files.ReadMany",
	"bulkWriteFiles":             "Files.WriteMany",
	"chmodFile":                  "Files.Chmod",
	"copyFile":                   "Files.Copy",
	"createSymlink":              "Files.Symlink",
	"deleteFile":                 "Files.Delete",
	"findInFiles":                "Files.Find",
	"listFiles":                  "Files.List",
	"makeDirectory":              "Files.Mkdir",
	"moveFile":                   "Files.Move",
	"replaceInFiles":             "Files.Replace",
	"revokeFileLinks":            "Files.RevokeLinks",
	"searchFileContents":         "Files.SearchContents",
	"searchFiles":                "Files.Search",
	"setFilePermissions":         "Files.SetPermissions",
	"signFileLink":               "Files.SignLink",
	"statFile":                   "Files.Stat",
	"watchFiles":                 "Files.Watch",
	"listModels":                 "Models.List",
	"getModel":                   "Models.Get",
	"listGeminiModels":           "Models.ListGemini",
	"getGeminiModel":             "Models.GetGemini",
	"publishPort":                "Sandboxes.PublishPort",
	"unpublishPort":              "Sandboxes.UnpublishPort",
	"listExecPorts":              "Sandboxes.ListExecPorts",
	"forkSandbox":                "Sandboxes.Fork",
	"recoverSandbox":             "Sandboxes.Recover",
	"getSandboxLogs":             "Sandboxes.ListLogs",
	"getSandboxMetrics":          "Sandboxes.GetMetrics",
	"reloadSandboxVolumes":       "Sandboxes.ReloadVolumes",
	"mountSandboxSnapshot":       "Sandboxes.Mount",
	"unmountSandboxSnapshot":     "Sandboxes.Unmount",
	"revokeSshAccess":            "Sandboxes.RevokeSSHAccess",
	"attachExec":                 "Sandboxes.AttachExec",
	"createMCPToken":             "Sandboxes.CreateMCPToken",
	"getDesktopInfo":             "Sandboxes.GetDesktopInfo",
	"listDesktopWindows":         "Sandboxes.ListDesktopWindows",
	"listSandboxSidecars":        "Sidecars.List",
	"startSandboxSidecar":        "Sidecars.Start",
	"getSandboxSidecar":          "Sidecars.Get",
	"terminateSandboxSidecar":    "Sidecars.Terminate",
	"execInSandboxSidecar":       "Sidecars.Exec",
	"downloadSandboxSidecarFile": "Sidecars.ReadFile",
	"uploadSandboxSidecarFile":   "Sidecars.WriteFile",
	"runSandboxCode":             "Code.Run",
	"listSandboxCodeContexts":    "Code.ListContexts",
	"deleteSandboxCodeContext":   "Code.DeleteContext",
	"restartSandboxCodeContext":  "Code.RestartContext",
	"listDesktopRecordings":      "Recordings.List",
	"startDesktopRecording":      "Recordings.Start",
	"stopDesktopRecording":       "Recordings.Stop",
	"deleteDesktopRecording":     "Recordings.Delete",
	"downloadDesktopRecording":   "Recordings.Download",
	"getDesktopA11yTree":         "Accessibility.GetTree",
	"findDesktopA11yNodes":       "Accessibility.FindNodes",
	"runDesktopA11yAction":       "Accessibility.RunAction",
	"createSandboxNetwork":       "Networks.Create",
	"listSandboxNetworks":        "Networks.List",
	"getSandboxNetwork":          "Networks.Get",
	"deleteSandboxNetwork":       "Networks.Delete",
	"listEgressSecrets":          "EgressSecrets.List",
	"putEgressSecret":            "EgressSecrets.Put",
	"deleteEgressSecret":         "EgressSecrets.Delete",
	"listMCPSecrets":             "MCPSecrets.List",
	"putMCPSecret":               "MCPSecrets.Put",
	"deleteMCPSecret":            "MCPSecrets.Delete",
	"listProviderTemplates":      "ProviderTemplates.List",
	"cleanupProviderTemplates":   "ProviderTemplates.Cleanup",
	"listProviderTemplateTags":   "ProviderTemplates.ListTags",
	"assignProviderTemplateTags": "ProviderTemplates.AssignTags",
	"deleteProviderTemplateTags": "ProviderTemplates.DeleteTags",
	"listE2BWebhooks":            "ProviderWebhooks.ListE2B",
	"createE2BWebhook":           "ProviderWebhooks.CreateE2B",
	"deleteE2BWebhook":           "ProviderWebhooks.DeleteE2B",
	"getProviderAccountFacts":    "Providers.GetAccountFacts",
	"getImageBuildLogs":          "Images.GetBuildLogs",
	"forkVolume":                 "Volumes.Fork",
	"putProviderKeyZDR":          "ProviderKeys.SetZDR",
	"deleteProviderKeyZDR":       "ProviderKeys.DeleteZDR",
}

// noMethod lists the operations of openapi.yaml that no client calls, each
// with the reason it has no SDK method. It was reviewed by hand: an
// operation goes here only when a program using this SDK has no reason to
// send it. TestEveryOperationHasAMethod fails on an operation that is in
// neither table, and on one of these that gets a method.
var noMethod = map[string]string{
	"getHealth":           "a liveness probe for load balancers; it needs no key and says nothing about an account",
	"getReady":            "a readiness probe for load balancers; it needs no key and says nothing about an account",
	"getOpenAPISpec":      "serves the spec this SDK is generated from; scripts/update-spec takes it from the API repository",
	"receiveE2BWebhook":   "an inbound provider webhook: E2B calls it, signed with the receiver's secret, never a client",
	"startBoatOAuth":      "a browser sign-in flow: the dashboard opens Boat's consent page for a signed-in person",
	"finishBoatOAuth":     "a browser sign-in flow: Boat sends the browser back with a code the dashboard passes on",
	"createPlaygroundKey": "dashboard session only: the web playground mints a single-request key for one model; API keys get 403",
}

// TestEveryOperationHasAMethod reads every operation id in openapi.yaml and
// checks that each has a method on the client, or is listed in noMethod
// with a reason.
func TestEveryOperationHasAMethod(t *testing.T) {
	raw, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(WithAPIKey(testKey))
	if err != nil {
		t.Fatal(err)
	}
	client := reflect.ValueOf(c).Elem()
	inSpec := map[string]bool{}
	var unwrapped []string
	for _, item := range spec.Paths {
		for _, value := range item {
			op, _ := value.(map[string]any)
			id, _ := op["operationId"].(string)
			if id == "" {
				continue
			}
			inSpec[id] = true
			name, ok := operationMethods[id]
			if !ok {
				if noMethod[id] == "" {
					unwrapped = append(unwrapped, id)
				}
				continue
			}
			if _, listed := noMethod[id]; listed {
				t.Errorf("%s has a method, %s: remove it from noMethod", id, name)
			}
			service, fn, _ := strings.Cut(name, ".")
			field := client.FieldByName(service)
			if !field.IsValid() || field.IsNil() || !field.MethodByName(fn).IsValid() {
				t.Errorf("%s maps to %s, which the client does not have", id, name)
			}
		}
	}
	sort.Strings(unwrapped)
	if len(unwrapped) != 0 {
		t.Errorf("operations with no method and not in noMethod: %v", unwrapped)
	}
	for id, reason := range noMethod {
		if !inSpec[id] {
			t.Errorf("%s is in noMethod but not in openapi.yaml", id)
		}
		if reason == "" {
			t.Errorf("%s is in noMethod with no reason", id)
		}
	}
	for id := range operationMethods {
		if !inSpec[id] {
			t.Errorf("%s is in operationMethods but not in openapi.yaml", id)
		}
	}
	if len(operationMethods)+len(noMethod) != len(inSpec) {
		t.Errorf("%d operations in operationMethods and %d in noMethod, for %d in openapi.yaml", len(operationMethods), len(noMethod), len(inSpec))
	}
	if len(inSpec) != 175 {
		t.Errorf("openapi.yaml has %d operations; update this count and operationMethods together", len(inSpec))
	}
}
