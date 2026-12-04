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
}

// notYetCovered lists the operations of openapi.yaml that have no SDK
// method yet. TestEveryOperationHasAMethod prints them, fails on an
// operation that is in neither table, and fails when one of these gets a
// method, so this list only shrinks. Add a method and move its operation
// to operationMethods.
var notYetCovered = map[string]bool{
	"assignProviderTemplateTags": true, "attachExec": true, "cleanupProviderTemplates": true,
	"createE2BWebhook": true, "createMCPToken": true, "createSandboxNetwork": true,
	"deleteDesktopRecording": true, "deleteE2BWebhook": true, "deleteEgressSecret": true,
	"deleteMCPSecret": true, "deleteProviderKeyZDR": true, "deleteProviderTemplateTags": true,
	"deleteSandboxCodeContext": true, "deleteSandboxNetwork": true, "downloadDesktopRecording": true,
	"downloadSandboxSidecarFile": true, "execInSandboxSidecar": true, "findDesktopA11yNodes": true,
	"finishBoatOAuth": true, "forkSandbox": true, "forkVolume": true,
	"getDesktopA11yTree": true, "getDesktopInfo": true, "getHealth": true,
	"getImageBuildLogs": true, "getOpenAPISpec": true, "getProviderAccountFacts": true,
	"getReady": true, "getSandboxLogs": true, "getSandboxMetrics": true,
	"getSandboxNetwork": true, "getSandboxSidecar": true, "listDesktopRecordings": true,
	"listDesktopWindows": true, "listE2BWebhooks": true, "listEgressSecrets": true,
	"listMCPSecrets": true, "listProviderTemplateTags": true, "listProviderTemplates": true,
	"listSandboxCodeContexts": true, "listSandboxNetworks": true, "listSandboxSidecars": true,
	"mountSandboxSnapshot": true, "putEgressSecret": true, "putMCPSecret": true,
	"putProviderKeyZDR": true, "receiveE2BWebhook": true, "recoverSandbox": true,
	"reloadSandboxVolumes": true, "restartSandboxCodeContext": true, "revokeSshAccess": true,
	"runDesktopA11yAction": true, "runSandboxCode": true, "startBoatOAuth": true,
	"startDesktopRecording": true, "startSandboxSidecar": true, "stopDesktopRecording": true,
	"terminateSandboxSidecar": true, "unmountSandboxSnapshot": true, "uploadSandboxSidecarFile": true,
}

// TestEveryOperationHasAMethod reads every operation id in openapi.yaml and
// checks that each has a method on the client, or is listed in
// notYetCovered. It logs the operations with no method.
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
				if !notYetCovered[id] {
					unwrapped = append(unwrapped, id)
				}
				continue
			}
			if notYetCovered[id] {
				t.Errorf("%s has a method, %s: remove it from notYetCovered", id, name)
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
		t.Errorf("operations with no method and not in notYetCovered: %v", unwrapped)
	}
	var pending []string
	for id := range notYetCovered {
		if !inSpec[id] {
			t.Errorf("%s is in notYetCovered but not in openapi.yaml", id)
		}
		pending = append(pending, id)
	}
	sort.Strings(pending)
	t.Logf("%d spec operations with no SDK method yet: %v", len(pending), pending)
	for id := range operationMethods {
		if !inSpec[id] {
			t.Errorf("%s is in operationMethods but not in openapi.yaml", id)
		}
	}
	if len(inSpec) != 174 {
		t.Errorf("openapi.yaml has %d operations; update this count and operationMethods together", len(inSpec))
	}
}
