package meadow

import "fmt"

// The services print their name only, never the client they hold.

// Format prints "meadow.SandboxesService".
func (SandboxesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.SandboxesService") }

// Format prints "meadow.ImagesService".
func (ImagesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ImagesService") }

// Format prints "meadow.ProjectsService".
func (ProjectsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ProjectsService") }

// Format prints "meadow.KeysService".
func (KeysService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.KeysService") }

// Format prints "meadow.ProviderKeysService".
func (ProviderKeysService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.ProviderKeysService")
}

// Format prints "meadow.UsageService".
func (UsageService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.UsageService") }

// Format prints "meadow.BudgetsService".
func (BudgetsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.BudgetsService") }

// Format prints "meadow.AuditLogsService".
func (AuditLogsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.AuditLogsService") }

// Format prints "meadow.MembersService".
func (MembersService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.MembersService") }

// Format prints "meadow.InvitesService".
func (InvitesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.InvitesService") }

// Format prints "meadow.MeService".
func (MeService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.MeService") }

// Format prints "meadow.AccessRequestsService".
func (AccessRequestsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.AccessRequestsService")
}

// Format prints "meadow.SnapshotsService".
func (SnapshotsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.SnapshotsService") }

// Format prints "meadow.VolumesService".
func (VolumesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.VolumesService") }

// Format prints "meadow.ProvidersService".
func (ProvidersService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ProvidersService") }

// Format prints "meadow.AgentCredentialsService".
func (AgentCredentialsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.AgentCredentialsService")
}

// Format prints "meadow.FilesService".
func (FilesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.FilesService") }

// Format prints "meadow.ModelsService".
func (ModelsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ModelsService") }

// Format prints "meadow.SidecarsService".
func (SidecarsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.SidecarsService") }

// Format prints "meadow.CodeService".
func (CodeService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.CodeService") }

// Format prints "meadow.RecordingsService".
func (RecordingsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.RecordingsService")
}

// Format prints "meadow.AccessibilityService".
func (AccessibilityService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.AccessibilityService")
}

// Format prints "meadow.NetworksService".
func (NetworksService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.NetworksService") }

// Format prints "meadow.EgressSecretsService".
func (EgressSecretsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.EgressSecretsService")
}

// Format prints "meadow.MCPSecretsService".
func (MCPSecretsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.MCPSecretsService")
}

// Format prints "meadow.ProviderTemplatesService".
func (ProviderTemplatesService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.ProviderTemplatesService")
}

// Format prints "meadow.ProviderWebhooksService".
func (ProviderWebhooksService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.ProviderWebhooksService")
}
