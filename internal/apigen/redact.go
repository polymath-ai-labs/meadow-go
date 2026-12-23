package apigen

// This file is written by hand. scripts/generate does not touch it.
//
// The generated types that carry a credential, an address that grants access,
// environment values or command output print them hidden with fmt (%v, %+v,
// %#v, %s and String), so a log line of a response or a request cannot leak
// them. Credentials print as [redacted], command output as its length.
// encoding/json still writes the real values, so requests keep working.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Redacted replaces a hidden value when a value is printed.
const Redacted = "[redacted]"

// lengthPrefix marks a path whose string value prints as its length.
const lengthPrefix = "len:"

// FormatRedacted prints typeName and the JSON of plain with each listed
// field hidden. A path is a JSON field name, or names joined by dots for a
// field of a nested object, or of each object of a list. A field that is an
// object keeps its keys, and each value becomes [redacted]. A path that
// starts with "len:" prints a string as "[N bytes]".
func FormatRedacted(f fmt.State, typeName string, plain any, paths ...string) {
	_, _ = io.WriteString(f, typeName+RedactedJSON(plain, paths...))
}

// RedactedJSON is the JSON of plain with the listed fields hidden.
func RedactedJSON(plain any, paths ...string) string {
	raw, err := json.Marshal(plain)
	if err != nil {
		return "{" + Redacted + "}"
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "{" + Redacted + "}"
	}
	for _, path := range paths {
		if rest, ok := strings.CutPrefix(path, lengthPrefix); ok {
			hidePath(doc, rest, true)
			continue
		}
		hidePath(doc, path, false)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return "{" + Redacted + "}"
	}
	return string(out)
}

func hidePath(doc map[string]any, path string, length bool) {
	if head, rest, nested := strings.Cut(path, "."); nested {
		switch inner := doc[head].(type) {
		case map[string]any:
			hidePath(inner, rest, length)
		case []any:
			for _, item := range inner {
				if m, ok := item.(map[string]any); ok {
					hidePath(m, rest, length)
				}
			}
		}
		return
	}
	switch v := doc[path].(type) {
	case nil:
	case string:
		if length {
			doc[path] = fmt.Sprintf("[%d bytes]", len(v))
		} else {
			doc[path] = Redacted
		}
	case map[string]any:
		for k := range v {
			v[k] = Redacted
		}
	default:
		doc[path] = Redacted
	}
}

// Format prints the project with webhook_secret hidden.
func (p Project) Format(f fmt.State, _ rune) {
	type plain Project
	FormatRedacted(f, "meadow.Project", plain(p), "webhook_secret")
}

// String prints the project with webhook_secret hidden.
func (p Project) String() string { return fmt.Sprint(p) }

// GoString prints the project with webhook_secret hidden.
func (p Project) GoString() string { return fmt.Sprint(p) }

// Format prints the SSH access with the username and private_key hidden: on
// some providers the username is the credential.
func (a SSHAccess) Format(f fmt.State, _ rune) {
	type plain SSHAccess
	FormatRedacted(f, "meadow.SSHAccess", plain(a), "username", "private_key")
}

// String prints the SSH access with the username and private_key hidden.
func (a SSHAccess) String() string { return fmt.Sprint(a) }

// GoString prints the SSH access with the username and private_key hidden.
func (a SSHAccess) GoString() string { return fmt.Sprint(a) }

// Format prints the port access with the url and headers hidden: they grant
// access to the port.
func (a PortAccess) Format(f fmt.State, _ rune) {
	type plain PortAccess
	FormatRedacted(f, "meadow.PortAccess", plain(a), "url", "headers")
}

// String prints the port access with the url and headers hidden.
func (a PortAccess) String() string { return fmt.Sprint(a) }

// GoString prints the port access with the url and headers hidden.
func (a PortAccess) GoString() string { return fmt.Sprint(a) }

// Format prints the provider key write with every credential value hidden.
func (w ProviderKeyWrite) Format(f fmt.State, _ rune) {
	type plain ProviderKeyWrite
	FormatRedacted(f, "meadow.ProviderKeyWrite", plain(w), "credentials")
}

// String prints the provider key write with every credential value hidden.
func (w ProviderKeyWrite) String() string { return fmt.Sprint(w) }

// GoString prints the provider key write with every credential value hidden.
func (w ProviderKeyWrite) GoString() string { return fmt.Sprint(w) }

// Format prints the named provider key write with every credential value
// hidden.
func (w NamedProviderKeyWrite) Format(f fmt.State, _ rune) {
	type plain NamedProviderKeyWrite
	FormatRedacted(f, "meadow.NamedProviderKeyWrite", plain(w), "credentials")
}

// String prints the named provider key write with every credential value
// hidden.
func (w NamedProviderKeyWrite) String() string { return fmt.Sprint(w) }

// GoString prints the named provider key write with every credential value
// hidden.
func (w NamedProviderKeyWrite) GoString() string { return fmt.Sprint(w) }

// Format prints the image create with the registry secrets hidden.
func (c ImageCreate) Format(f fmt.State, _ rune) {
	type plain ImageCreate
	FormatRedacted(f, "meadow.ImageCreate", plain(c), "registry_auth.password", "registry_auth.aws_secret_access_key", "registry_auth.gcp_service_account_json")
}

// String prints the image create with the registry secrets hidden.
func (c ImageCreate) String() string { return fmt.Sprint(c) }

// GoString prints the image create with the registry secrets hidden.
func (c ImageCreate) GoString() string { return fmt.Sprint(c) }

// Format prints the machine create with the env values, registry secrets,
// Daytona proxy URL and E2B MCP server credentials hidden.
func (c MachineCreate) Format(f fmt.State, _ rune) {
	type plain MachineCreate
	FormatRedacted(f, "meadow.MachineCreate", plain(c),
		"webhook_secret",
		"env",
		"registry_auth.password",
		"registry_auth.aws_secret_access_key",
		"registry_auth.gcp_service_account_json",
		"provider.options.daytona.outbound_proxy_url",
		"provider.options.e2b.mcp",
	)
}

// String prints the machine create with its sensitive fields hidden.
func (c MachineCreate) String() string { return fmt.Sprint(c) }

// GoString prints the machine create with its sensitive fields hidden.
func (c MachineCreate) GoString() string { return fmt.Sprint(c) }

// Format prints the exec request with the env values hidden.
func (r ExecRequest) Format(f fmt.State, _ rune) {
	type plain ExecRequest
	FormatRedacted(f, "meadow.ExecRequest", plain(r), "env")
}

// String prints the exec request with the env values hidden.
func (r ExecRequest) String() string { return fmt.Sprint(r) }

// GoString prints the exec request with the env values hidden.
func (r ExecRequest) GoString() string { return fmt.Sprint(r) }

// Format prints the exec result with the length of stdout and stderr in place
// of the output.
func (r ExecResult) Format(f fmt.State, _ rune) {
	type plain ExecResult
	FormatRedacted(f, "meadow.ExecResult", plain(r), lengthPrefix+"stdout", lengthPrefix+"stderr")
}

// String prints the exec result with the length of the output.
func (r ExecResult) String() string { return fmt.Sprint(r) }

// GoString prints the exec result with the length of the output.
func (r ExecResult) GoString() string { return fmt.Sprint(r) }

// Format prints the background command with the length of stdout and stderr
// in place of the output.
func (e Exec) Format(f fmt.State, _ rune) {
	type plain Exec
	FormatRedacted(f, "meadow.Exec", plain(e), lengthPrefix+"stdout", lengthPrefix+"stderr")
}

// String prints the background command with the length of the output.
func (e Exec) String() string { return fmt.Sprint(e) }

// GoString prints the background command with the length of the output.
func (e Exec) GoString() string { return fmt.Sprint(e) }

// The response types below hold no credential. They print as their JSON, so
// that every type a public method returns has a Format and prints the same
// way, whether by value or by pointer.

// Format prints the machine.
func (s Machine) Format(f fmt.State, _ rune) {
	type plain Machine
	FormatRedacted(f, "meadow.MachineObject", plain(s))
}

// String prints the machine.
func (s Machine) String() string { return fmt.Sprint(s) }

// GoString prints the machine.
func (s Machine) GoString() string { return fmt.Sprint(s) }

// Format prints the image.
func (i Image) Format(f fmt.State, _ rune) {
	type plain Image
	FormatRedacted(f, "meadow.Image", plain(i))
}

// String prints the image.
func (i Image) String() string { return fmt.Sprint(i) }

// GoString prints the image.
func (i Image) GoString() string { return fmt.Sprint(i) }

// Format prints the build context.
func (b BuildContext) Format(f fmt.State, _ rune) {
	type plain BuildContext
	FormatRedacted(f, "meadow.BuildContext", plain(b))
}

// String prints the build context.
func (b BuildContext) String() string { return fmt.Sprint(b) }

// GoString prints the build context.
func (b BuildContext) GoString() string { return fmt.Sprint(b) }

// Format prints the key.
func (k Key) Format(f fmt.State, _ rune) {
	type plain Key
	FormatRedacted(f, "meadow.Key", plain(k))
}

// String prints the key.
func (k Key) String() string { return fmt.Sprint(k) }

// GoString prints the key.
func (k Key) GoString() string { return fmt.Sprint(k) }

// Format prints the provider key.
func (p ProviderKey) Format(f fmt.State, _ rune) {
	type plain ProviderKey
	FormatRedacted(f, "meadow.ProviderKey", plain(p))
}

// String prints the provider key.
func (p ProviderKey) String() string { return fmt.Sprint(p) }

// GoString prints the provider key.
func (p ProviderKey) GoString() string { return fmt.Sprint(p) }

// Format prints the usage report.
func (u UsageReport) Format(f fmt.State, _ rune) {
	type plain UsageReport
	FormatRedacted(f, "meadow.UsageReport", plain(u))
}

// String prints the usage report.
func (u UsageReport) String() string { return fmt.Sprint(u) }

// GoString prints the usage report.
func (u UsageReport) GoString() string { return fmt.Sprint(u) }

// Format prints the usage record.
func (u UsageRequest) Format(f fmt.State, _ rune) {
	type plain UsageRequest
	FormatRedacted(f, "meadow.UsageRequest", plain(u))
}

// String prints the usage record.
func (u UsageRequest) String() string { return fmt.Sprint(u) }

// GoString prints the usage record.
func (u UsageRequest) GoString() string { return fmt.Sprint(u) }

// Format prints the budget.
func (b Budget) Format(f fmt.State, _ rune) {
	type plain Budget
	FormatRedacted(f, "meadow.Budget", plain(b))
}

// String prints the budget.
func (b Budget) String() string { return fmt.Sprint(b) }

// GoString prints the budget.
func (b Budget) GoString() string { return fmt.Sprint(b) }

// Format prints the audit log entry with the values of details hidden.
func (a AuditLog) Format(f fmt.State, _ rune) {
	type plain AuditLog
	FormatRedacted(f, "meadow.AuditLog", plain(a), "details.values")
}

// String prints the audit log entry with the values of details hidden.
func (a AuditLog) String() string { return fmt.Sprint(a) }

// GoString prints the audit log entry with the values of details hidden.
func (a AuditLog) GoString() string { return fmt.Sprint(a) }

// Format prints the machine route.
func (s MachineRoute) Format(f fmt.State, _ rune) {
	type plain MachineRoute
	FormatRedacted(f, "meadow.MachineRoute", plain(s))
}

// String prints the machine route.
func (s MachineRoute) String() string { return fmt.Sprint(s) }

// GoString prints the machine route.
func (s MachineRoute) GoString() string { return fmt.Sprint(s) }

// Format prints the price table.
func (p PricingTable) Format(f fmt.State, _ rune) {
	type plain PricingTable
	FormatRedacted(f, "meadow.PricingTable", plain(p))
}

// String prints the price table.
func (p PricingTable) String() string { return fmt.Sprint(p) }

// GoString prints the price table.
func (p PricingTable) GoString() string { return fmt.Sprint(p) }

// Format prints the model call.
func (g Generation) Format(f fmt.State, _ rune) {
	type plain Generation
	FormatRedacted(f, "meadow.Generation", plain(g))
}

// String prints the model call.
func (g Generation) String() string { return fmt.Sprint(g) }

// GoString prints the model call.
func (g Generation) GoString() string { return fmt.Sprint(g) }

// Format prints the retention settings.
func (r Retention) Format(f fmt.State, _ rune) {
	type plain Retention
	FormatRedacted(f, "meadow.Retention", plain(r))
}

// String prints the retention settings.
func (r Retention) String() string { return fmt.Sprint(r) }

// GoString prints the retention settings.
func (r Retention) GoString() string { return fmt.Sprint(r) }

// Format prints the project member.
func (m ProjectMember) Format(f fmt.State, _ rune) {
	type plain ProjectMember
	FormatRedacted(f, "meadow.ProjectMember", plain(m))
}

// String prints the project member.
func (m ProjectMember) String() string { return fmt.Sprint(m) }

// GoString prints the project member.
func (m ProjectMember) GoString() string { return fmt.Sprint(m) }

// Format prints the member.
func (m Member) Format(f fmt.State, _ rune) {
	type plain Member
	FormatRedacted(f, "meadow.Member", plain(m))
}

// String prints the member.
func (m Member) String() string { return fmt.Sprint(m) }

// GoString prints the member.
func (m Member) GoString() string { return fmt.Sprint(m) }

// Format prints the invite.
func (i Invite) Format(f fmt.State, _ rune) {
	type plain Invite
	FormatRedacted(f, "meadow.Invite", plain(i))
}

// String prints the invite.
func (i Invite) String() string { return fmt.Sprint(i) }

// GoString prints the invite.
func (i Invite) GoString() string { return fmt.Sprint(i) }

// Format prints the invite link.
func (l InviteLink) Format(f fmt.State, _ rune) {
	type plain InviteLink
	FormatRedacted(f, "meadow.InviteLink", plain(l))
}

// String prints the invite link.
func (l InviteLink) String() string { return fmt.Sprint(l) }

// GoString prints the invite link.
func (l InviteLink) GoString() string { return fmt.Sprint(l) }

// Format prints the signed-in person.
func (m Me) Format(f fmt.State, _ rune) {
	type plain Me
	FormatRedacted(f, "meadow.Me", plain(m))
}

// String prints the signed-in person.
func (m Me) String() string { return fmt.Sprint(m) }

// GoString prints the signed-in person.
func (m Me) GoString() string { return fmt.Sprint(m) }

// Format prints the membership.
func (m Membership) Format(f fmt.State, _ rune) {
	type plain Membership
	FormatRedacted(f, "meadow.Membership", plain(m))
}

// String prints the membership.
func (m Membership) String() string { return fmt.Sprint(m) }

// GoString prints the membership.
func (m Membership) GoString() string { return fmt.Sprint(m) }

// Format prints the preferences.
func (p UserPreferences) Format(f fmt.State, _ rune) {
	type plain UserPreferences
	FormatRedacted(f, "meadow.UserPreferences", plain(p))
}

// String prints the preferences.
func (p UserPreferences) String() string { return fmt.Sprint(p) }

// GoString prints the preferences.
func (p UserPreferences) GoString() string { return fmt.Sprint(p) }

// Format prints the access request answer.
func (a AccessRequestReceived) Format(f fmt.State, _ rune) {
	type plain AccessRequestReceived
	FormatRedacted(f, "meadow.AccessRequestReceived", plain(a))
}

// String prints the access request answer.
func (a AccessRequestReceived) String() string { return fmt.Sprint(a) }

// GoString prints the access request answer.
func (a AccessRequestReceived) GoString() string { return fmt.Sprint(a) }

// Format prints the command as its JSON: a string for a shell command, a list
// for an argv. The union has no other fields.
func (c ExecRequest_Command) Format(f fmt.State, _ rune) {
	raw, err := c.MarshalJSON()
	if err != nil {
		raw = []byte("null")
	}
	_, _ = io.WriteString(f, "meadow.Command("+string(raw)+")")
}

// String prints the command as its JSON.
func (c ExecRequest_Command) String() string { return fmt.Sprint(c) }

// GoString prints the command as its JSON.
func (c ExecRequest_Command) GoString() string { return fmt.Sprint(c) }

// The types below came with snapshots, volumes, providers, agent sign-ins,
// the Modal environment check and the desktop.

// Format prints the agent sign-in write with the credential hidden.
func (p AgentCredentialPut) Format(f fmt.State, _ rune) {
	type plain AgentCredentialPut
	FormatRedacted(f, "meadow.AgentCredentialPut", plain(p), "credential")
}

// String prints the agent sign-in write with the credential hidden.
func (p AgentCredentialPut) String() string { return fmt.Sprint(p) }

// GoString prints the agent sign-in write with the credential hidden.
func (p AgentCredentialPut) GoString() string { return fmt.Sprint(p) }

// Format prints the Modal token check with the token hidden.
func (r ModalEnvironmentsRequest) Format(f fmt.State, _ rune) {
	type plain ModalEnvironmentsRequest
	FormatRedacted(f, "meadow.ModalEnvironmentsRequest", plain(r), "token_id", "token_secret")
}

// String prints the Modal token check with the token hidden.
func (r ModalEnvironmentsRequest) String() string { return fmt.Sprint(r) }

// GoString prints the Modal token check with the token hidden.
func (r ModalEnvironmentsRequest) GoString() string { return fmt.Sprint(r) }

// Format prints the desktop input with the length of its text in place
// of the text.
func (d DesktopInput) Format(f fmt.State, _ rune) {
	type plain DesktopInput
	FormatRedacted(f, "meadow.DesktopInput", plain(d), lengthPrefix+"text")
}

// String prints the desktop input with the length of its text.
func (d DesktopInput) String() string { return fmt.Sprint(d) }

// GoString prints the desktop input with the length of its text.
func (d DesktopInput) GoString() string { return fmt.Sprint(d) }

// Format prints the snapshot create.
func (c SnapshotCreate) Format(f fmt.State, _ rune) {
	type plain SnapshotCreate
	FormatRedacted(f, "meadow.SnapshotCreate", plain(c))
}

// String prints the snapshot create.
func (c SnapshotCreate) String() string { return fmt.Sprint(c) }

// GoString prints the snapshot create.
func (c SnapshotCreate) GoString() string { return fmt.Sprint(c) }

// Format prints the snapshot.
func (s Snapshot) Format(f fmt.State, _ rune) {
	type plain Snapshot
	FormatRedacted(f, "meadow.Snapshot", plain(s))
}

// String prints the snapshot.
func (s Snapshot) String() string { return fmt.Sprint(s) }

// GoString prints the snapshot.
func (s Snapshot) GoString() string { return fmt.Sprint(s) }

// Format prints the provider.
func (p Provider) Format(f fmt.State, _ rune) {
	type plain Provider
	FormatRedacted(f, "meadow.Provider", plain(p))
}

// String prints the provider.
func (p Provider) String() string { return fmt.Sprint(p) }

// GoString prints the provider.
func (p Provider) GoString() string { return fmt.Sprint(p) }

// Format prints the providers.
func (l ProviderList) Format(f fmt.State, _ rune) {
	type plain ProviderList
	FormatRedacted(f, "meadow.ProviderList", plain(l))
}

// String prints the providers.
func (l ProviderList) String() string { return fmt.Sprint(l) }

// GoString prints the providers.
func (l ProviderList) GoString() string { return fmt.Sprint(l) }

// Format prints the stored agent sign-in, which holds no secret.
func (a AgentCredential) Format(f fmt.State, _ rune) {
	type plain AgentCredential
	FormatRedacted(f, "meadow.AgentCredential", plain(a))
}

// String prints the stored agent sign-in.
func (a AgentCredential) String() string { return fmt.Sprint(a) }

// GoString prints the stored agent sign-in.
func (a AgentCredential) GoString() string { return fmt.Sprint(a) }

// Format prints the Modal environment.
func (m ModalEnvironment) Format(f fmt.State, _ rune) {
	type plain ModalEnvironment
	FormatRedacted(f, "meadow.ModalEnvironment", plain(m))
}

// String prints the Modal environment.
func (m ModalEnvironment) String() string { return fmt.Sprint(m) }

// GoString prints the Modal environment.
func (m ModalEnvironment) GoString() string { return fmt.Sprint(m) }

// Format prints the volume.
func (v Volume) Format(f fmt.State, _ rune) {
	type plain Volume
	FormatRedacted(f, "meadow.Volume", plain(v))
}

// String prints the volume.
func (v Volume) String() string { return fmt.Sprint(v) }

// GoString prints the volume.
func (v Volume) GoString() string { return fmt.Sprint(v) }

// Format prints the GPU request as its JSON.
func (g MachineCreateGPU) Format(f fmt.State, _ rune) {
	raw, err := g.MarshalJSON()
	if err != nil {
		raw = []byte("null")
	}
	_, _ = io.WriteString(f, "meadow.MachineCreateGPU("+string(raw)+")")
}

// String prints the GPU request as its JSON.
func (g MachineCreateGPU) String() string { return fmt.Sprint(g) }

// GoString prints the GPU request as its JSON.
func (g MachineCreateGPU) GoString() string { return fmt.Sprint(g) }

// Format prints the desktop link with url, websocket_url and ticket hidden:
// each is a bearer credential to the desktop.
func (d DesktopStream) Format(f fmt.State, _ rune) {
	type plain DesktopStream
	FormatRedacted(f, "meadow.DesktopStream", plain(d), "url", "websocket_url", "ticket")
}

// String prints the desktop link with its URLs and ticket hidden.
func (d DesktopStream) String() string { return fmt.Sprint(d) }

// GoString prints the desktop link with its URLs and ticket hidden.
func (d DesktopStream) GoString() string { return fmt.Sprint(d) }

// The types below came with the machine cutover: updates, egress secrets,
// logs, the code interpreter, networks, files and metrics.

// Format prints the machine update with the env values it sets hidden.
func (u MachineUpdate) Format(f fmt.State, _ rune) {
	type plain MachineUpdate
	FormatRedacted(f, "meadow.MachineUpdate", plain(u), "env.set")
}

// String prints the machine update with the env values it sets hidden.
func (u MachineUpdate) String() string { return fmt.Sprint(u) }

// GoString prints the machine update with the env values it sets hidden.
func (u MachineUpdate) GoString() string { return fmt.Sprint(u) }

// Format prints the egress secret write with the value hidden.
func (p EgressSecretPut) Format(f fmt.State, _ rune) {
	type plain EgressSecretPut
	FormatRedacted(f, "meadow.EgressSecretPut", plain(p), "value")
}

// String prints the egress secret write with the value hidden.
func (p EgressSecretPut) String() string { return fmt.Sprint(p) }

// GoString prints the egress secret write with the value hidden.
func (p EgressSecretPut) GoString() string { return fmt.Sprint(p) }

// Format prints the code result with the length of stdout and stderr in
// place of the output, and its results and error hidden.
func (r CodeRunResult) Format(f fmt.State, _ rune) {
	type plain CodeRunResult
	FormatRedacted(f, "meadow.CodeRunResult", plain(r), lengthPrefix+"stdout", lengthPrefix+"stderr", "results", "error")
}

// String prints the code result with its output and error hidden.
func (r CodeRunResult) String() string { return fmt.Sprint(r) }

// GoString prints the code result with its output and error hidden.
func (r CodeRunResult) GoString() string { return fmt.Sprint(r) }

// Format prints the code error with its name, value and traceback hidden:
// exception text raised by code can hold secrets.
func (e CodeError) Format(f fmt.State, _ rune) {
	type plain CodeError
	FormatRedacted(f, "meadow.CodeError", plain(e), "name", "value", "traceback")
}

// String prints the code error with its fields hidden.
func (e CodeError) String() string { return fmt.Sprint(e) }

// GoString prints the code error with its fields hidden.
func (e CodeError) GoString() string { return fmt.Sprint(e) }

// Format prints the code result item with its output payloads hidden.
func (r CodeResult) Format(f fmt.State, _ rune) {
	type plain CodeResult
	FormatRedacted(f, "meadow.CodeResult", plain(r),
		"text", "html", "markdown", "latex", "svg",
		"png", "jpeg", "json", "javascript", "chart",
	)
}

// String prints the code result item with its output payloads hidden.
func (r CodeResult) String() string { return fmt.Sprint(r) }

// GoString prints the code result item with its output payloads hidden.
func (r CodeResult) GoString() string { return fmt.Sprint(r) }

// Format prints the machine routing with Daytona proxy URLs and E2B MCP
// server credentials hidden.
func (r MachineRouting) Format(f fmt.State, _ rune) {
	type plain MachineRouting
	FormatRedacted(f, "meadow.MachineRouting", plain(r), "options.daytona.outbound_proxy_url", "options.e2b.mcp")
}

// String prints the machine routing with provider option credentials hidden.
func (r MachineRouting) String() string { return fmt.Sprint(r) }

// GoString prints the machine routing with provider option credentials
// hidden.
func (r MachineRouting) GoString() string { return fmt.Sprint(r) }

// Format prints the log line with the length of its message in place of the
// message, and its fields hidden: a line can hold a secret.
func (e MachineLogEntry) Format(f fmt.State, _ rune) {
	type plain MachineLogEntry
	FormatRedacted(f, "meadow.MachineLogEntry", plain(e), lengthPrefix+"message", "fields")
}

// String prints the log line with the length of its message.
func (e MachineLogEntry) String() string { return fmt.Sprint(e) }

// GoString prints the log line with the length of its message.
func (e MachineLogEntry) GoString() string { return fmt.Sprint(e) }

// Format prints the log page with each line as [MachineLogEntry.Format]
// prints it.
func (p MachineLogPage) Format(f fmt.State, _ rune) {
	type plain MachineLogPage
	FormatRedacted(f, "meadow.MachineLogPage", plain(p), lengthPrefix+"data.message", "data.fields")
}

// String prints the log page with the length of each message.
func (p MachineLogPage) String() string { return fmt.Sprint(p) }

// GoString prints the log page with the length of each message.
func (p MachineLogPage) GoString() string { return fmt.Sprint(p) }

// Format prints the network.
func (v MachineNetwork) Format(f fmt.State, _ rune) {
	type plain MachineNetwork
	FormatRedacted(f, "meadow.MachineNetwork", plain(v))
}

// String prints the network.
func (v MachineNetwork) String() string { return fmt.Sprint(v) }

// GoString prints the network.
func (v MachineNetwork) GoString() string { return fmt.Sprint(v) }

// Format prints the egress secret, which holds no value.
func (v EgressSecret) Format(f fmt.State, _ rune) {
	type plain EgressSecret
	FormatRedacted(f, "meadow.EgressSecret", plain(v))
}

// String prints the egress secret.
func (v EgressSecret) String() string { return fmt.Sprint(v) }

// GoString prints the egress secret.
func (v EgressSecret) GoString() string { return fmt.Sprint(v) }

// Format prints the file entry.
func (v FileEntry) Format(f fmt.State, _ rune) {
	type plain FileEntry
	FormatRedacted(f, "meadow.FileEntry", plain(v))
}

// String prints the file entry.
func (v FileEntry) String() string { return fmt.Sprint(v) }

// GoString prints the file entry.
func (v FileEntry) GoString() string { return fmt.Sprint(v) }

// Format prints the machine metrics.
func (v MachineMetrics) Format(f fmt.State, _ rune) {
	type plain MachineMetrics
	FormatRedacted(f, "meadow.MachineMetrics", plain(v))
}

// String prints the machine metrics.
func (v MachineMetrics) String() string { return fmt.Sprint(v) }

// GoString prints the machine metrics.
func (v MachineMetrics) GoString() string { return fmt.Sprint(v) }

// Format prints the desktop actions result.
func (v DesktopActionsResult) Format(f fmt.State, _ rune) {
	type plain DesktopActionsResult
	FormatRedacted(f, "meadow.DesktopActionsResult", plain(v))
}

// String prints the desktop actions result.
func (v DesktopActionsResult) String() string { return fmt.Sprint(v) }

// GoString prints the desktop actions result.
func (v DesktopActionsResult) GoString() string { return fmt.Sprint(v) }

// Format prints the machine secret write with the value hidden.
func (p MachineSecretPut) Format(f fmt.State, _ rune) {
	type plain MachineSecretPut
	FormatRedacted(f, "meadow.MachineSecretPut", plain(p), "value")
}

// String prints the machine secret write with the value hidden.
func (p MachineSecretPut) String() string { return fmt.Sprint(p) }

// GoString prints the machine secret write with the value hidden.
func (p MachineSecretPut) GoString() string { return fmt.Sprint(p) }

// Format prints the machine secret, which holds no value.
func (v MachineSecret) Format(f fmt.State, _ rune) {
	type plain MachineSecret
	FormatRedacted(f, "meadow.MachineSecret", plain(v))
}

// String prints the machine secret.
func (v MachineSecret) String() string { return fmt.Sprint(v) }

// GoString prints the machine secret.
func (v MachineSecret) GoString() string { return fmt.Sprint(v) }

// Format prints the machine status snapshot.
func (v MachineStatusSnapshot) Format(f fmt.State, _ rune) {
	type plain MachineStatusSnapshot
	FormatRedacted(f, "meadow.MachineStatusSnapshot", plain(v))
}

// String prints the machine status snapshot.
func (v MachineStatusSnapshot) String() string { return fmt.Sprint(v) }

// GoString prints the machine status snapshot.
func (v MachineStatusSnapshot) GoString() string { return fmt.Sprint(v) }

// Format prints the project alert preferences.
func (v ProjectAlertPreferences) Format(f fmt.State, _ rune) {
	type plain ProjectAlertPreferences
	FormatRedacted(f, "meadow.ProjectAlertPreferences", plain(v))
}

// String prints the project alert preferences.
func (v ProjectAlertPreferences) String() string { return fmt.Sprint(v) }

// GoString prints the project alert preferences.
func (v ProjectAlertPreferences) GoString() string { return fmt.Sprint(v) }

// Format prints BusChannel.
func (v BusChannel) Format(f fmt.State, _ rune) {
	type plain BusChannel
	FormatRedacted(f, "meadow.BusChannel", plain(v))
}

// Format prints BusMessage with sensitive fields hidden.
func (v BusMessage) Format(f fmt.State, _ rune) {
	type plain BusMessage
	FormatRedacted(f, "meadow.BusMessage", plain(v), "body")
}

// Format prints PostBusChannelMessageRequest with sensitive fields hidden.
func (v PostBusChannelMessageRequest) Format(f fmt.State, _ rune) {
	type plain PostBusChannelMessageRequest
	FormatRedacted(f, "meadow.PostBusChannelMessageRequest", plain(v), "body")
}

// Format prints MachineInboxMessage with sensitive fields hidden.
func (v MachineInboxMessage) Format(f fmt.State, _ rune) {
	type plain MachineInboxMessage
	FormatRedacted(f, "meadow.MachineInboxMessage", plain(v), "body")
}

// Format prints SendMachineInboxMessageRequest with sensitive fields hidden.
func (v SendMachineInboxMessageRequest) Format(f fmt.State, _ rune) {
	type plain SendMachineInboxMessageRequest
	FormatRedacted(f, "meadow.SendMachineInboxMessageRequest", plain(v), "body")
}

// Format prints MachineInboxMessageMetadata.
func (v MachineInboxMessageMetadata) Format(f fmt.State, _ rune) {
	type plain MachineInboxMessageMetadata
	FormatRedacted(f, "meadow.MachineInboxMessageMetadata", plain(v))
}

// Format prints MachineAgentSignInRotation.
func (v MachineAgentSignInRotation) Format(f fmt.State, _ rune) {
	type plain MachineAgentSignInRotation
	FormatRedacted(f, "meadow.MachineAgentSignInRotation", plain(v))
}

// Format prints AgentCredentialVerification.
func (v AgentCredentialVerification) Format(f fmt.State, _ rune) {
	type plain AgentCredentialVerification
	FormatRedacted(f, "meadow.AgentCredentialVerification", plain(v))
}

// Format prints AgentCredentialCopy.
func (v AgentCredentialCopy) Format(f fmt.State, _ rune) {
	type plain AgentCredentialCopy
	FormatRedacted(f, "meadow.AgentCredentialCopy", plain(v))
}

// Format prints ProjectAgentLogin with sensitive fields hidden.
func (v ProjectAgentLogin) Format(f fmt.State, _ rune) {
	type plain ProjectAgentLogin
	FormatRedacted(f, "meadow.ProjectAgentLogin", plain(v), "user_code", "verification_url")
}

// Format prints SubmitProjectAgentLoginCodeRequest with sensitive fields hidden.
func (v SubmitProjectAgentLoginCodeRequest) Format(f fmt.State, _ rune) {
	type plain SubmitProjectAgentLoginCodeRequest
	FormatRedacted(f, "meadow.SubmitProjectAgentLoginCodeRequest", plain(v), "code")
}

// Format prints CustomAPIKeyCredentials with sensitive fields hidden.
func (v CustomAPIKeyCredentials) Format(f fmt.State, _ rune) {
	type plain CustomAPIKeyCredentials
	FormatRedacted(f, "meadow.CustomAPIKeyCredentials", plain(v), "api_key")
}

// Format prints CustomRelayCredentials with sensitive fields hidden.
func (v CustomRelayCredentials) Format(f fmt.State, _ rune) {
	type plain CustomRelayCredentials
	FormatRedacted(f, "meadow.CustomRelayCredentials", plain(v), "signing_key")
}

// Format prints CustomEndpointCredentials with sensitive fields hidden.
func (v CustomEndpointCredentials) Format(f fmt.State, _ rune) {
	FormatRedacted(f, "meadow.CustomEndpointCredentials", v, "api_key", "signing_key")
}

// Format prints AgentCredentialPatch.
func (v AgentCredentialPatch) Format(f fmt.State, _ rune) {
	type plain AgentCredentialPatch
	FormatRedacted(f, "meadow.AgentCredentialPatch", plain(v))
}

// String prints AgentCredentialPatch.
func (v AgentCredentialPatch) String() string { return fmt.Sprint(v) }

// GoString prints AgentCredentialPatch.
func (v AgentCredentialPatch) GoString() string { return fmt.Sprint(v) }

// Format prints AgentHarnessConfig.
func (v AgentHarnessConfig) Format(f fmt.State, _ rune) {
	type plain AgentHarnessConfig
	FormatRedacted(f, "meadow.AgentHarnessConfig", plain(v))
}

// String prints AgentHarnessConfig.
func (v AgentHarnessConfig) String() string { return fmt.Sprint(v) }

// GoString prints AgentHarnessConfig.
func (v AgentHarnessConfig) GoString() string { return fmt.Sprint(v) }

// Format prints AgentProfile.
func (v AgentProfile) Format(f fmt.State, _ rune) {
	type plain AgentProfile
	FormatRedacted(f, "meadow.AgentProfile", plain(v))
}

// String prints AgentProfile.
func (v AgentProfile) String() string { return fmt.Sprint(v) }

// GoString prints AgentProfile.
func (v AgentProfile) GoString() string { return fmt.Sprint(v) }

// Format prints AgentProfileCreate.
func (v AgentProfileCreate) Format(f fmt.State, _ rune) {
	type plain AgentProfileCreate
	FormatRedacted(f, "meadow.AgentProfileCreate", plain(v))
}

// String prints AgentProfileCreate.
func (v AgentProfileCreate) String() string { return fmt.Sprint(v) }

// GoString prints AgentProfileCreate.
func (v AgentProfileCreate) GoString() string { return fmt.Sprint(v) }

// Format prints AgentProfilePatch.
func (v AgentProfilePatch) Format(f fmt.State, _ rune) {
	type plain AgentProfilePatch
	FormatRedacted(f, "meadow.AgentProfilePatch", plain(v))
}

// String prints AgentProfilePatch.
func (v AgentProfilePatch) String() string { return fmt.Sprint(v) }

// GoString prints AgentProfilePatch.
func (v AgentProfilePatch) GoString() string { return fmt.Sprint(v) }

// Format prints UserAPIKey.
func (v UserAPIKey) Format(f fmt.State, _ rune) {
	type plain UserAPIKey
	FormatRedacted(f, "meadow.UserAPIKey", plain(v))
}

// String prints UserAPIKey.
func (v UserAPIKey) String() string { return fmt.Sprint(v) }

// GoString prints UserAPIKey.
func (v UserAPIKey) GoString() string { return fmt.Sprint(v) }

// Format prints UserAPIKeyPut with credentials hidden.
func (v UserAPIKeyPut) Format(f fmt.State, _ rune) {
	type plain UserAPIKeyPut
	FormatRedacted(f, "meadow.UserAPIKeyPut", plain(v), "credentials")
}

// String prints UserAPIKeyPut with credentials hidden.
func (v UserAPIKeyPut) String() string { return fmt.Sprint(v) }

// GoString prints UserAPIKeyPut with credentials hidden.
func (v UserAPIKeyPut) GoString() string { return fmt.Sprint(v) }

// Format prints UserAPIKeyCredentials with every credential hidden.
func (v UserAPIKeyCredentials) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "meadow.UserAPIKeyCredentials("+Redacted+")")
}

// String prints UserAPIKeyCredentials with every credential hidden.
func (v UserAPIKeyCredentials) String() string { return fmt.Sprint(v) }

// GoString prints UserAPIKeyCredentials with every credential hidden.
func (v UserAPIKeyCredentials) GoString() string { return fmt.Sprint(v) }

// Format prints UserAPIKeyObject with every credential value hidden.
func (v UserAPIKeyObject) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "meadow.UserAPIKeyObject("+Redacted+")")
}

// String prints UserAPIKeyObject with every credential value hidden.
func (v UserAPIKeyObject) String() string { return fmt.Sprint(v) }

// GoString prints UserAPIKeyObject with every credential value hidden.
func (v UserAPIKeyObject) GoString() string { return fmt.Sprint(v) }
