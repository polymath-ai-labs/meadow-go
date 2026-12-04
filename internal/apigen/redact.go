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
// field of a nested object. A field that is an object keeps its keys, and
// each value becomes [redacted]. A path that starts with "len:" prints a
// string as "[N bytes]".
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
			// A path through a list applies to each object in it.
			for _, item := range inner {
				if obj, ok := item.(map[string]any); ok {
					hidePath(obj, rest, length)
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
// some vendors the username is the credential.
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

// Format prints the image create with the registry password hidden.
func (c ImageCreate) Format(f fmt.State, _ rune) {
	type plain ImageCreate
	FormatRedacted(f, "meadow.ImageCreate", plain(c), "registry_auth.password")
}

// String prints the image create with the registry password hidden.
func (c ImageCreate) String() string { return fmt.Sprint(c) }

// GoString prints the image create with the registry password hidden.
func (c ImageCreate) GoString() string { return fmt.Sprint(c) }

// Format prints the sandbox create with the env values and the registry
// password hidden.
func (c SandboxCreate) Format(f fmt.State, _ rune) {
	type plain SandboxCreate
	FormatRedacted(f, "meadow.SandboxCreate", plain(c), "env", "registry_auth.password")
}

// String prints the sandbox create with the env values and the registry
// password hidden.
func (c SandboxCreate) String() string { return fmt.Sprint(c) }

// GoString prints the sandbox create with the env values and the registry
// password hidden.
func (c SandboxCreate) GoString() string { return fmt.Sprint(c) }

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

// Format prints the sandbox.
func (s Sandbox) Format(f fmt.State, _ rune) {
	type plain Sandbox
	FormatRedacted(f, "meadow.SandboxObject", plain(s))
}

// String prints the sandbox.
func (s Sandbox) String() string { return fmt.Sprint(s) }

// GoString prints the sandbox.
func (s Sandbox) GoString() string { return fmt.Sprint(s) }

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

// Format prints the sandbox route.
func (s SandboxRoute) Format(f fmt.State, _ rune) {
	type plain SandboxRoute
	FormatRedacted(f, "meadow.SandboxRoute", plain(s))
}

// String prints the sandbox route.
func (s SandboxRoute) String() string { return fmt.Sprint(s) }

// GoString prints the sandbox route.
func (s SandboxRoute) GoString() string { return fmt.Sprint(s) }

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
func (g SandboxCreateGPU) Format(f fmt.State, _ rune) {
	raw, err := g.MarshalJSON()
	if err != nil {
		raw = []byte("null")
	}
	_, _ = io.WriteString(f, "meadow.SandboxCreateGPU("+string(raw)+")")
}

// String prints the GPU request as its JSON.
func (g SandboxCreateGPU) String() string { return fmt.Sprint(g) }

// GoString prints the GPU request as its JSON.
func (g SandboxCreateGPU) GoString() string { return fmt.Sprint(g) }

// Format prints the desktop link with url and websocket_url hidden: each
// is a bearer credential to the desktop.
func (d DesktopStream) Format(f fmt.State, _ rune) {
	type plain DesktopStream
	FormatRedacted(f, "meadow.DesktopStream", plain(d), "url", "websocket_url")
}

// String prints the desktop link with its URLs hidden.
func (d DesktopStream) String() string { return fmt.Sprint(d) }

// GoString prints the desktop link with its URLs hidden.
func (d DesktopStream) GoString() string { return fmt.Sprint(d) }

// Format prints the file entry.
func (e FileEntry) Format(f fmt.State, _ rune) {
	type plain FileEntry
	FormatRedacted(f, "meadow.FileEntry", plain(e))
}

// String prints the file entry.
func (e FileEntry) String() string { return fmt.Sprint(e) }

// GoString prints the file entry.
func (e FileEntry) GoString() string { return fmt.Sprint(e) }

// Format prints the search result.
func (r FileContentSearchResult) Format(f fmt.State, _ rune) {
	type plain FileContentSearchResult
	FormatRedacted(f, "meadow.FileContentSearchResult", plain(r))
}

// String prints the search result.
func (r FileContentSearchResult) String() string { return fmt.Sprint(r) }

// GoString prints the search result.
func (r FileContentSearchResult) GoString() string { return fmt.Sprint(r) }

// Format prints the search result.
func (r FileSearchResult) Format(f fmt.State, _ rune) {
	type plain FileSearchResult
	FormatRedacted(f, "meadow.FileSearchResult", plain(r))
}

// String prints the search result.
func (r FileSearchResult) String() string { return fmt.Sprint(r) }

// GoString prints the search result.
func (r FileSearchResult) GoString() string { return fmt.Sprint(r) }

// Format prints the matches with the length of each line and its context in
// place of the file text.
func (r FileFindResult) Format(f fmt.State, _ rune) {
	type plain FileFindResult
	FormatRedacted(f, "meadow.FileFindResult", plain(r), "len:data.text", "len:data.context")
}

// String prints the matches with the file text as its length.
func (r FileFindResult) String() string { return fmt.Sprint(r) }

// GoString prints the matches with the file text as its length.
func (r FileFindResult) GoString() string { return fmt.Sprint(r) }

// Format prints the replace outcome.
func (r FileReplaceResult) Format(f fmt.State, _ rune) {
	type plain FileReplaceResult
	FormatRedacted(f, "meadow.FileReplaceResult", plain(r))
}

// String prints the replace outcome.
func (r FileReplaceResult) String() string { return fmt.Sprint(r) }

// GoString prints the replace outcome.
func (r FileReplaceResult) GoString() string { return fmt.Sprint(r) }

// Format prints the files read with the length of each content in place of
// the content.
func (r FileBulkReadResponse) Format(f fmt.State, _ rune) {
	type plain FileBulkReadResponse
	FormatRedacted(f, "meadow.FileBulkReadResponse", plain(r), "len:data.content", "len:data.content_base64")
}

// String prints the files read with each content as its length.
func (r FileBulkReadResponse) String() string { return fmt.Sprint(r) }

// GoString prints the files read with each content as its length.
func (r FileBulkReadResponse) GoString() string { return fmt.Sprint(r) }

// Format prints the write outcome.
func (r FileBulkWriteResponse) Format(f fmt.State, _ rune) {
	type plain FileBulkWriteResponse
	FormatRedacted(f, "meadow.FileBulkWriteResponse", plain(r))
}

// String prints the write outcome.
func (r FileBulkWriteResponse) String() string { return fmt.Sprint(r) }

// GoString prints the write outcome.
func (r FileBulkWriteResponse) GoString() string { return fmt.Sprint(r) }

// Format prints the files to write with the length of each content in place
// of the content.
func (r FileBulkWriteRequest) Format(f fmt.State, _ rune) {
	type plain FileBulkWriteRequest
	FormatRedacted(f, "meadow.FileBulkWriteRequest", plain(r), "len:files.content", "len:files.content_base64")
}

// String prints the files to write with each content as its length.
func (r FileBulkWriteRequest) String() string { return fmt.Sprint(r) }

// GoString prints the files to write with each content as its length.
func (r FileBulkWriteRequest) GoString() string { return fmt.Sprint(r) }

// Format prints the file link with url, ticket and header hidden: each
// grants access to the file.
func (l FileLink) Format(f fmt.State, _ rune) {
	type plain FileLink
	FormatRedacted(f, "meadow.FileLink", plain(l), "url", "ticket", "header")
}

// String prints the file link with its credentials hidden.
func (l FileLink) String() string { return fmt.Sprint(l) }

// GoString prints the file link with its credentials hidden.
func (l FileLink) GoString() string { return fmt.Sprint(l) }

// Format prints the revocation.
func (r FileLinkRevocation) Format(f fmt.State, _ rune) {
	type plain FileLinkRevocation
	FormatRedacted(f, "meadow.FileLinkRevocation", plain(r))
}

// String prints the revocation.
func (r FileLinkRevocation) String() string { return fmt.Sprint(r) }

// GoString prints the revocation.
func (r FileLinkRevocation) GoString() string { return fmt.Sprint(r) }

// Format prints the model.
func (m Model) Format(f fmt.State, _ rune) {
	type plain Model
	FormatRedacted(f, "meadow.Model", plain(m))
}

// String prints the model.
func (m Model) String() string { return fmt.Sprint(m) }

// GoString prints the model.
func (m Model) GoString() string { return fmt.Sprint(m) }

// Format prints the model list.
func (l ModelList) Format(f fmt.State, _ rune) {
	type plain ModelList
	FormatRedacted(f, "meadow.ModelList", plain(l))
}

// String prints the model list.
func (l ModelList) String() string { return fmt.Sprint(l) }

// GoString prints the model list.
func (l ModelList) GoString() string { return fmt.Sprint(l) }

// Format prints the model.
func (m GeminiModel) Format(f fmt.State, _ rune) {
	type plain GeminiModel
	FormatRedacted(f, "meadow.GeminiModel", plain(m))
}

// String prints the model.
func (m GeminiModel) String() string { return fmt.Sprint(m) }

// GoString prints the model.
func (m GeminiModel) GoString() string { return fmt.Sprint(m) }

// Format prints the model list.
func (l GeminiModelList) Format(f fmt.State, _ rune) {
	type plain GeminiModelList
	FormatRedacted(f, "meadow.GeminiModelList", plain(l))
}

// String prints the model list.
func (l GeminiModelList) String() string { return fmt.Sprint(l) }

// GoString prints the model list.
func (l GeminiModelList) GoString() string { return fmt.Sprint(l) }

// Format prints the ports of the command.
func (l ExecPortList) Format(f fmt.State, _ rune) {
	type plain ExecPortList
	FormatRedacted(f, "meadow.ExecPortList", plain(l))
}

// String prints the ports of the command.
func (l ExecPortList) String() string { return fmt.Sprint(l) }

// GoString prints the ports of the command.
func (l ExecPortList) GoString() string { return fmt.Sprint(l) }

// The types below came with the second round of operations: sidecars,
// code runs, recordings, networks, secrets and the rest.

// Format prints the attach ticket with ticket and websocket_url hidden: the
// ticket opens the terminal.
func (e ExecAttach) Format(f fmt.State, _ rune) {
	type plain ExecAttach
	FormatRedacted(f, "meadow.ExecAttach", plain(e), "ticket", "websocket_url")
}

// String prints the attach ticket with its secrets hidden.
func (e ExecAttach) String() string { return fmt.Sprint(e) }

// GoString prints the attach ticket with its secrets hidden.
func (e ExecAttach) GoString() string { return fmt.Sprint(e) }

// Format prints the code run with the length of each output in place of the
// output.
func (c CodeRunResult) Format(f fmt.State, _ rune) {
	type plain CodeRunResult
	FormatRedacted(f, "meadow.CodeRunResult", plain(c),
		"len:stdout", "len:stderr", "len:error.value", "len:error.traceback",
		"len:results.text", "len:results.html", "len:results.markdown", "len:results.svg",
		"len:results.png", "len:results.jpeg", "len:results.latex", "len:results.javascript",
		"results.json", "results.chart")
}

// String prints the code run with its secrets hidden.
func (c CodeRunResult) String() string { return fmt.Sprint(c) }

// GoString prints the code run with its secrets hidden.
func (c CodeRunResult) GoString() string { return fmt.Sprint(c) }

// Format prints the code context.
func (c CodeContext) Format(f fmt.State, _ rune) {
	type plain CodeContext
	FormatRedacted(f, "meadow.CodeContext", plain(c))
}

// String prints the code context.
func (c CodeContext) String() string { return fmt.Sprint(c) }

// GoString prints the code context.
func (c CodeContext) GoString() string { return fmt.Sprint(c) }

// Format prints the desktop's displays and cursor.
func (d DesktopInfo) Format(f fmt.State, _ rune) {
	type plain DesktopInfo
	FormatRedacted(f, "meadow.DesktopInfo", plain(d))
}

// String prints the desktop's displays and cursor.
func (d DesktopInfo) String() string { return fmt.Sprint(d) }

// GoString prints the desktop's displays and cursor.
func (d DesktopInfo) GoString() string { return fmt.Sprint(d) }

// Format prints the window list.
func (d DesktopWindowList) Format(f fmt.State, _ rune) {
	type plain DesktopWindowList
	FormatRedacted(f, "meadow.DesktopWindowList", plain(d))
}

// String prints the window list.
func (d DesktopWindowList) String() string { return fmt.Sprint(d) }

// GoString prints the window list.
func (d DesktopWindowList) GoString() string { return fmt.Sprint(d) }

// Format prints the accessibility tree.
func (d DesktopA11YTree) Format(f fmt.State, _ rune) {
	type plain DesktopA11YTree
	FormatRedacted(f, "meadow.DesktopA11YTree", plain(d))
}

// String prints the accessibility tree.
func (d DesktopA11YTree) String() string { return fmt.Sprint(d) }

// GoString prints the accessibility tree.
func (d DesktopA11YTree) GoString() string { return fmt.Sprint(d) }

// Format prints the accessibility nodes found.
func (d DesktopA11YFindResult) Format(f fmt.State, _ rune) {
	type plain DesktopA11YFindResult
	FormatRedacted(f, "meadow.DesktopA11YFindResult", plain(d))
}

// String prints the accessibility nodes found.
func (d DesktopA11YFindResult) String() string { return fmt.Sprint(d) }

// GoString prints the accessibility nodes found.
func (d DesktopA11YFindResult) GoString() string { return fmt.Sprint(d) }

// Format prints the MCP gateway with token and url hidden: together they
// reach the sandbox's MCP servers.
func (m MCPGatewayToken) Format(f fmt.State, _ rune) {
	type plain MCPGatewayToken
	FormatRedacted(f, "meadow.MCPGatewayToken", plain(m), "token", "url")
}

// String prints the MCP gateway with its secrets hidden.
func (m MCPGatewayToken) String() string { return fmt.Sprint(m) }

// GoString prints the MCP gateway with its secrets hidden.
func (m MCPGatewayToken) GoString() string { return fmt.Sprint(m) }

// Format prints the recording.
func (d DesktopRecording) Format(f fmt.State, _ rune) {
	type plain DesktopRecording
	FormatRedacted(f, "meadow.DesktopRecording", plain(d))
}

// String prints the recording.
func (d DesktopRecording) String() string { return fmt.Sprint(d) }

// GoString prints the recording.
func (d DesktopRecording) GoString() string { return fmt.Sprint(d) }

// Format prints the metrics sample.
func (s SandboxMetrics) Format(f fmt.State, _ rune) {
	type plain SandboxMetrics
	FormatRedacted(f, "meadow.SandboxMetrics", plain(s))
}

// String prints the metrics sample.
func (s SandboxMetrics) String() string { return fmt.Sprint(s) }

// GoString prints the metrics sample.
func (s SandboxMetrics) GoString() string { return fmt.Sprint(s) }

// Format prints the log line with the length of the message in place of its
// text, and the values of fields hidden: a log line can hold secrets.
func (s SandboxLogEntry) Format(f fmt.State, _ rune) {
	type plain SandboxLogEntry
	FormatRedacted(f, "meadow.SandboxLogEntry", plain(s), "len:message", "fields")
}

// String prints the log line with its secrets hidden.
func (s SandboxLogEntry) String() string { return fmt.Sprint(s) }

// GoString prints the log line with its secrets hidden.
func (s SandboxLogEntry) GoString() string { return fmt.Sprint(s) }

// Format prints the sidecars.
func (s SandboxSidecarList) Format(f fmt.State, _ rune) {
	type plain SandboxSidecarList
	FormatRedacted(f, "meadow.SandboxSidecarList", plain(s))
}

// String prints the sidecars.
func (s SandboxSidecarList) String() string { return fmt.Sprint(s) }

// GoString prints the sidecars.
func (s SandboxSidecarList) GoString() string { return fmt.Sprint(s) }

// Format prints the sidecar.
func (s SandboxSidecar) Format(f fmt.State, _ rune) {
	type plain SandboxSidecar
	FormatRedacted(f, "meadow.SandboxSidecar", plain(s))
}

// String prints the sidecar.
func (s SandboxSidecar) String() string { return fmt.Sprint(s) }

// GoString prints the sidecar.
func (s SandboxSidecar) GoString() string { return fmt.Sprint(s) }

// Format prints the sidecar command's result with the length of stdout and
// stderr in place of the output.
func (s SandboxSidecarExecResult) Format(f fmt.State, _ rune) {
	type plain SandboxSidecarExecResult
	FormatRedacted(f, "meadow.SandboxSidecarExecResult", plain(s), "len:stdout", "len:stderr")
}

// String prints the sidecar command's result with output as its length.
func (s SandboxSidecarExecResult) String() string { return fmt.Sprint(s) }

// GoString prints the sidecar command's result with output as its length.
func (s SandboxSidecarExecResult) GoString() string { return fmt.Sprint(s) }

// Format prints the provider account facts.
func (p ProviderAccountFacts) Format(f fmt.State, _ rune) {
	type plain ProviderAccountFacts
	FormatRedacted(f, "meadow.ProviderAccountFacts", plain(p))
}

// String prints the provider account facts.
func (p ProviderAccountFacts) String() string { return fmt.Sprint(p) }

// GoString prints the provider account facts.
func (p ProviderAccountFacts) GoString() string { return fmt.Sprint(p) }

// Format prints the template list.
func (p ProviderTemplateList) Format(f fmt.State, _ rune) {
	type plain ProviderTemplateList
	FormatRedacted(f, "meadow.ProviderTemplateList", plain(p))
}

// String prints the template list.
func (p ProviderTemplateList) String() string { return fmt.Sprint(p) }

// GoString prints the template list.
func (p ProviderTemplateList) GoString() string { return fmt.Sprint(p) }

// Format prints the cleanup outcome.
func (p ProviderTemplateCleanupResult) Format(f fmt.State, _ rune) {
	type plain ProviderTemplateCleanupResult
	FormatRedacted(f, "meadow.ProviderTemplateCleanupResult", plain(p))
}

// String prints the cleanup outcome.
func (p ProviderTemplateCleanupResult) String() string { return fmt.Sprint(p) }

// GoString prints the cleanup outcome.
func (p ProviderTemplateCleanupResult) GoString() string { return fmt.Sprint(p) }

// Format prints the tag list.
func (p ProviderTemplateTagList) Format(f fmt.State, _ rune) {
	type plain ProviderTemplateTagList
	FormatRedacted(f, "meadow.ProviderTemplateTagList", plain(p))
}

// String prints the tag list.
func (p ProviderTemplateTagList) String() string { return fmt.Sprint(p) }

// GoString prints the tag list.
func (p ProviderTemplateTagList) GoString() string { return fmt.Sprint(p) }

// Format prints the tags assigned.
func (p ProviderTemplateTagsAssignResult) Format(f fmt.State, _ rune) {
	type plain ProviderTemplateTagsAssignResult
	FormatRedacted(f, "meadow.ProviderTemplateTagsAssignResult", plain(p))
}

// String prints the tags assigned.
func (p ProviderTemplateTagsAssignResult) String() string { return fmt.Sprint(p) }

// GoString prints the tags assigned.
func (p ProviderTemplateTagsAssignResult) GoString() string { return fmt.Sprint(p) }

// Format prints the build log with the length of each message in place of
// its text: a build log can hold secrets.
func (i ImageBuildLogList) Format(f fmt.State, _ rune) {
	type plain ImageBuildLogList
	FormatRedacted(f, "meadow.ImageBuildLogList", plain(i), "len:data.message")
}

// String prints the build log with output as its length.
func (i ImageBuildLogList) String() string { return fmt.Sprint(i) }

// GoString prints the build log with output as its length.
func (i ImageBuildLogList) GoString() string { return fmt.Sprint(i) }

// Format prints the network.
func (s SandboxNetwork) Format(f fmt.State, _ rune) {
	type plain SandboxNetwork
	FormatRedacted(f, "meadow.SandboxNetwork", plain(s))
}

// String prints the network.
func (s SandboxNetwork) String() string { return fmt.Sprint(s) }

// GoString prints the network.
func (s SandboxNetwork) GoString() string { return fmt.Sprint(s) }

// Format prints the egress secret, which holds no value.
func (e EgressSecret) Format(f fmt.State, _ rune) {
	type plain EgressSecret
	FormatRedacted(f, "meadow.EgressSecret", plain(e))
}

// String prints the egress secret, which holds no value.
func (e EgressSecret) String() string { return fmt.Sprint(e) }

// GoString prints the egress secret, which holds no value.
func (e EgressSecret) GoString() string { return fmt.Sprint(e) }

// Format prints the egress secret write with value hidden.
func (e EgressSecretPut) Format(f fmt.State, _ rune) {
	type plain EgressSecretPut
	FormatRedacted(f, "meadow.EgressSecretPut", plain(e), "value")
}

// String prints the egress secret write with its secrets hidden.
func (e EgressSecretPut) String() string { return fmt.Sprint(e) }

// GoString prints the egress secret write with its secrets hidden.
func (e EgressSecretPut) GoString() string { return fmt.Sprint(e) }

// Format prints the MCP secret, which holds no value.
func (m MCPSecret) Format(f fmt.State, _ rune) {
	type plain MCPSecret
	FormatRedacted(f, "meadow.MCPSecret", plain(m))
}

// String prints the MCP secret, which holds no value.
func (m MCPSecret) String() string { return fmt.Sprint(m) }

// GoString prints the MCP secret, which holds no value.
func (m MCPSecret) GoString() string { return fmt.Sprint(m) }

// Format prints the MCP secret write with value hidden.
func (m MCPSecretPut) Format(f fmt.State, _ rune) {
	type plain MCPSecretPut
	FormatRedacted(f, "meadow.MCPSecretPut", plain(m), "value")
}

// String prints the MCP secret write with its secrets hidden.
func (m MCPSecretPut) String() string { return fmt.Sprint(m) }

// GoString prints the MCP secret write with its secrets hidden.
func (m MCPSecretPut) GoString() string { return fmt.Sprint(m) }

// Format prints the webhook receiver.
func (p ProviderWebhook) Format(f fmt.State, _ rune) {
	type plain ProviderWebhook
	FormatRedacted(f, "meadow.ProviderWebhook", plain(p))
}

// String prints the webhook receiver.
func (p ProviderWebhook) String() string { return fmt.Sprint(p) }

// GoString prints the webhook receiver.
func (p ProviderWebhook) GoString() string { return fmt.Sprint(p) }

// Format prints the new webhook receiver with secret hidden: it signs
// deliveries.
func (p ProviderWebhookCreated) Format(f fmt.State, _ rune) {
	type plain ProviderWebhookCreated
	FormatRedacted(f, "meadow.ProviderWebhookCreated", plain(p), "secret")
}

// String prints the new webhook receiver with its secrets hidden.
func (p ProviderWebhookCreated) String() string { return fmt.Sprint(p) }

// GoString prints the new webhook receiver with its secrets hidden.
func (p ProviderWebhookCreated) GoString() string { return fmt.Sprint(p) }
