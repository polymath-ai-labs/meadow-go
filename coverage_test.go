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
// same table, with their own casing. AgentCredentials.Put,
// AgentCredentials.Delete, UserAPIKeys.Put, and UserAPIKeys.Delete send
// the named route when they get a name, and the unnamed one otherwise.
// createMachine with count is also sent by Machines.CreateBatch, and
// createImage with builds by Images.Register.
var operationMethods = map[string]string{
	"createBusChannel":                      "Bus.CreateChannel",
	"listBusChannels":                       "Bus.ListChannels",
	"deleteBusChannel":                      "Bus.DeleteChannel",
	"postBusChannelMessage":                 "Bus.PostMessage",
	"listBusChannelMessages":                "Bus.ListMessages",
	"renameAgentCredential":                 "AgentCredentials.Rename",
	"startUserAgentLogin":                   "UserAgentLogins.Start",
	"getUserAgentLogin":                     "UserAgentLogins.Get",
	"cancelUserAgentLogin":                  "UserAgentLogins.Cancel",
	"submitUserAgentLoginCode":              "UserAgentLogins.SubmitCode",
	"listAgentProfiles":                     "AgentProfiles.List",
	"createAgentProfile":                    "AgentProfiles.Create",
	"getAgentProfile":                       "AgentProfiles.Get",
	"updateAgentProfile":                    "AgentProfiles.Update",
	"deleteAgentProfile":                    "AgentProfiles.Delete",
	"listUserAPIKeys":                       "UserAPIKeys.List",
	"putUserAPIKey":                         "UserAPIKeys.Put",
	"putNamedUserAPIKey":                    "UserAPIKeys.Put",
	"deleteUserAPIKey":                      "UserAPIKeys.Delete",
	"deleteNamedUserAPIKey":                 "UserAPIKeys.Delete",
	"sendMachineInboxMessage":               "Machines.SendInboxMessage",
	"listMachineInboxMessages":              "Machines.ListInboxMessages",
	"ackMachineInboxMessage":                "Machines.AckInboxMessage",
	"detachMachineAgentSignIn":              "Machines.DetachAgentSignIn",
	"rotateMachineAgentSignIn":              "Machines.RotateAgentSignIn",
	"verifyAgentCredential":                 "AgentCredentials.Verify",
	"copyAgentCredentials":                  "Projects.CopyAgentCredentials",
	"startProjectAgentLogin":                "Projects.StartAgentLogin",
	"getProjectAgentLogin":                  "Projects.GetAgentLogin",
	"cancelProjectAgentLogin":               "Projects.CancelAgentLogin",
	"submitProjectAgentLoginCode":           "Projects.SubmitAgentLoginCode",
	"createMachine":                         "Machines.Create",
	"listMachines":                          "Machines.List",
	"routeMachine":                          "Machines.PreviewRoute",
	"getMachine":                            "Machines.Get",
	"getMachineStatus":                      "Machines.Status",
	"updateMachine":                         "Machines.Update",
	"deleteMachine":                         "Machines.Delete",
	"execInMachine":                         "Machines.Exec",
	"getExec":                               "Machines.GetExec",
	"killExec":                              "Machines.KillExec",
	"writeExecStdin":                        "Machines.WriteStdin",
	"getPort":                               "Machines.GetPortAccess",
	"createSshAccess":                       "Machines.CreateSSHAccess",
	"uploadFile":                            "Machines.UploadFile",
	"downloadFile":                          "Machines.DownloadFile",
	"pauseMachine":                          "Machines.Pause",
	"resumeMachine":                         "Machines.Resume",
	"createSnapshot":                        "Machines.Snapshot",
	"getDesktopScreen":                      "Machines.GetDesktopScreen",
	"sendDesktopInput":                      "Machines.SendDesktopInput",
	"getDesktopStream":                      "Machines.GetDesktopStream",
	"listSnapshots":                         "Snapshots.List",
	"getSnapshot":                           "Snapshots.Get",
	"deleteSnapshot":                        "Snapshots.Delete",
	"createVolume":                          "Volumes.Create",
	"listVolumes":                           "Volumes.List",
	"getVolume":                             "Volumes.Get",
	"deleteVolume":                          "Volumes.Delete",
	"listProviders":                         "Providers.List",
	"getProvider":                           "Providers.Get",
	"createImage":                           "Images.Create",
	"listImages":                            "Images.List",
	"getImage":                              "Images.Get",
	"deleteImage":                           "Images.Delete",
	"createBuildContext":                    "Images.CreateBuildContext",
	"createProject":                         "Projects.Create",
	"listProjects":                          "Projects.List",
	"getProject":                            "Projects.Get",
	"updateProject":                         "Projects.Update",
	"deleteProject":                         "Projects.Delete",
	"listProjectMembers":                    "Projects.ListMembers",
	"addProjectMember":                      "Projects.AddMember",
	"removeProjectMember":                   "Projects.RemoveMember",
	"getProjectAlertPreferences":            "Projects.GetAlertPreferences",
	"putProjectAlertPreferences":            "Projects.SetAlertPreferences",
	"getProjectBudget":                      "Budgets.GetProject",
	"putProjectBudget":                      "Budgets.SetProject",
	"deleteProjectBudget":                   "Budgets.DeleteProject",
	"patchProjectBudgetNotificationChannel": "Budgets.UpdateProjectNotificationChannel",
	"getAccountBudget":                      "Budgets.Get",
	"putAccountBudget":                      "Budgets.Set",
	"deleteAccountBudget":                   "Budgets.Delete",
	"createKey":                             "Keys.Create",
	"listKeys":                              "Keys.List",
	"getCurrentKey":                         "Keys.GetCurrent",
	"getKey":                                "Keys.Get",
	"updateKey":                             "Keys.Update",
	"revokeKey":                             "Keys.Revoke",
	"rotateKey":                             "Keys.Rotate",
	"listProviderKeys":                      "ProviderKeys.List",
	"putProviderKey":                        "ProviderKeys.Set",
	"deleteProviderKey":                     "ProviderKeys.Delete",
	"verifyProviderKey":                     "ProviderKeys.Verify",
	"putNamedProviderKey":                   "ProviderKeys.SetKey",
	"updateNamedProviderKey":                "ProviderKeys.UpdateKey",
	"deleteNamedProviderKey":                "ProviderKeys.DeleteKey",
	"verifyNamedProviderKey":                "ProviderKeys.VerifyKey",
	"reorderProviderKeys":                   "ProviderKeys.Reorder",
	"listModalEnvironments":                 "ProviderKeys.ListModalEnvironments",
	"listAgentCredentials":                  "AgentCredentials.List",
	"putAgentCredential":                    "AgentCredentials.Put",
	"putNamedAgentCredential":               "AgentCredentials.Put",
	"deleteAgentCredential":                 "AgentCredentials.Delete",
	"deleteNamedAgentCredential":            "AgentCredentials.Delete",
	"listAuditLogs":                         "AuditLogs.List",
	"getUsage":                              "Usage.Get",
	"listUsageRequests":                     "Usage.ListRequests",
	"getPricing":                            "Usage.GetPricing",
	"getRetention":                          "Usage.GetRetention",
	"getGeneration":                         "Usage.GetGeneration",
	"createAccessRequest":                   "AccessRequests.Create",
	"getInviteLink":                         "Invites.GetLink",
	"listInvites":                           "Invites.List",
	"createInvite":                          "Invites.Create",
	"revokeInvite":                          "Invites.Revoke",
	"acceptInvite":                          "Invites.Accept",
	"resendInvite":                          "Invites.Resend",
	"getMe":                                 "Me.Get",
	"getMyPreferences":                      "Me.GetPreferences",
	"putMyPreferences":                      "Me.SetPreferences",
	"listMembers":                           "Members.List",
	"updateMember":                          "Members.Update",
	"removeMember":                          "Members.Remove",
	"forkMachine":                           "Machines.Fork",
	"recoverMachine":                        "Machines.Recover",
	"getMachineLogs":                        "Machines.Logs",
	"getMachineMetrics":                     "Machines.Metrics",
	"reloadMachineVolumes":                  "Machines.ReloadVolumes",
	"publishPort":                           "Machines.PublishPort",
	"unpublishPort":                         "Machines.UnpublishPort",
	"revokeSshAccess":                       "Machines.RevokeSSHAccess",
	"attachMachineAgentSignIn":              "Machines.AttachAgentSignIn",
	"attachMachineSecret":                   "Machines.AttachMachineSecret",
	"listFiles":                             "Machines.ListFiles",
	"statFile":                              "Machines.StatFile",
	"deleteFile":                            "Machines.DeleteFile",
	"moveFile":                              "Machines.MoveFile",
	"copyFile":                              "Machines.CopyFile",
	"makeDirectory":                         "Machines.MakeDirectory",
	"runMachineCode":                        "Machines.RunCode",
	"runDesktopActions":                     "Machines.DesktopActions",
	"createMachineNetwork":                  "Networks.Create",
	"listMachineNetworks":                   "Networks.List",
	"getMachineNetwork":                     "Networks.Get",
	"deleteMachineNetwork":                  "Networks.Delete",
	"listEgressSecrets":                     "EgressSecrets.List",
	"putEgressSecret":                       "EgressSecrets.Put",
	"deleteEgressSecret":                    "EgressSecrets.Delete",
	"listMachineSecrets":                    "MachineSecrets.List",
	"putMachineSecret":                      "MachineSecrets.Put",
	"deleteMachineSecret":                   "MachineSecrets.Delete",
}

// TestEveryOperationHasAMethod reads every operation id in openapi.yaml and
// checks that each has a method on the client. The list of operations with
// no method must be empty.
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
				unwrapped = append(unwrapped, id)
				continue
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
		t.Errorf("operations with no method: %v", unwrapped)
	}
	for id := range operationMethods {
		if !inSpec[id] {
			t.Errorf("%s is in operationMethods but not in openapi.yaml", id)
		}
	}
	if len(inSpec) != 152 {
		t.Errorf("openapi.yaml has %d operations; update this count and operationMethods together", len(inSpec))
	}
}
