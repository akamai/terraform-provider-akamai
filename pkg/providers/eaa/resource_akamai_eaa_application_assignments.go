package eaa

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	appAuthenticationModel struct {
		AppIDP         types.String `tfsdk:"app_idp"`
		AppDirectories types.List   `tfsdk:"app_directories"`
	}

	appDirectoryModel struct {
		Name      types.String `tfsdk:"name"`
		EnableMFA types.String `tfsdk:"enable_mfa"`
		AppGroups types.List   `tfsdk:"app_groups"`
	}

	appGroupModel struct {
		Name      types.String `tfsdk:"name"`
		EnableMFA types.String `tfsdk:"enable_mfa"`
	}

	// resolvedAppAuthentication is an app_authentication block with every name resolved.
	resolvedAppAuthentication struct {
		idp         eaa.IDPData
		directories []resolvedDirectory
	}

	// resolvedDirectory is a directory of an app_authentication block with its group assignments.
	resolvedDirectory struct {
		directory eaa.DirectoryData
		enableMFA string
		groups    []eaa.AppGroupAssignment
	}
)

func (appAuthenticationModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"app_idp":         types.StringType,
		"app_directories": types.ListType{ElemType: types.ObjectType{AttrTypes: appDirectoryModel{}.attrTypes()}},
	}
}

func (appDirectoryModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":       types.StringType,
		"enable_mfa": types.StringType,
		"app_groups": types.ListType{ElemType: types.ObjectType{AttrTypes: appGroupModel{}.attrTypes()}},
	}
}

func (appGroupModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"name": types.StringType, "enable_mfa": types.StringType}
}

// listConnectors returns every connector of the account.
func listConnectors(ctx context.Context, client eaa.EAA, contractID string) ([]eaa.Connector, error) {
	return listAll(func(offset int64) ([]eaa.Connector, eaa.PaginationMeta, error) {
		resp, err := client.ListConnectors(ctx, eaa.ListConnectorsRequest{ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Connectors, resp.Meta, nil
	})
}

// listAppAgents returns the connectors assigned to the application.
func listAppAgents(ctx context.Context, client eaa.EAA, appUUID, contractID string) ([]eaa.AppAgent, error) {
	return listAll(func(offset int64) ([]eaa.AppAgent, eaa.PaginationMeta, error) {
		resp, err := client.ListAppAgents(ctx, eaa.ListAppAgentsRequest{AppUUIDURL: appUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		agents := make([]eaa.AppAgent, 0, len(resp.Agents))
		for _, object := range resp.Agents {
			agents = append(agents, object.Agent)
		}
		return agents, resp.Meta, nil
	})
}

// validateAgents returns an error when connector names differ only in case: the API matches names
// case-insensitively, so they would assign one connector and the set would never be read back as configured.
func validateAgents(ctx context.Context, agents types.Set) diag.Diagnostics {
	var diags diag.Diagnostics
	if !tf.IsKnown(agents) {
		return diags
	}
	var names []types.String
	diags.Append(agents.ElementsAs(ctx, &names, false)...)
	byName := map[string][]string{}
	for _, name := range names {
		if tf.IsKnown(name) {
			key := strings.ToLower(name.ValueString())
			byName[key] = append(byName[key], name.ValueString())
		}
	}
	for _, key := range slices.Sorted(maps.Keys(byName)) {
		if same := byName[key]; len(same) > 1 {
			slices.Sort(same)
			quoted := make([]string, 0, len(same))
			for _, name := range same {
				quoted = append(quoted, strconv.Quote(name))
			}
			diags.AddAttributeError(path.Root("agents"), "Duplicate Connector Names",
				fmt.Sprintf("connector names %s differ only in case and name the same connector; set it once", strings.Join(quoted, ", ")))
		}
	}
	return diags
}

// reconcileAgents assigns and unassigns connectors so the application has exactly the configured ones.
func reconcileAgents(ctx context.Context, client eaa.EAA, appUUID, contractID string, agents types.Set, create bool) diag.Diagnostics {
	names, diags := elementsOf[string](ctx, agents)
	if diags.HasError() {
		return diags
	}
	slices.Sort(names)

	var current []eaa.AppAgent
	if !create {
		var err error
		if current, err = listAppAgents(ctx, client, appUUID, contractID); err != nil {
			diags.AddError("Failed to Read Connectors", fmt.Sprintf("connectors of application %s: %s", appUUID, err))
			return diags
		}
	}

	wanted := map[string]bool{}
	var assign []eaa.AgentUUIDURL
	if len(names) > 0 {
		connectors, err := listConnectors(ctx, client, contractID)
		if err != nil {
			diags.AddError("Failed to List Connectors", fmt.Sprintf("application %s: %s", appUUID, err))
			return diags
		}
		for _, name := range names {
			i := slices.IndexFunc(connectors, func(c eaa.Connector) bool { return strings.EqualFold(c.Name, name) })
			if i < 0 {
				diags.AddError("Failed to Find Connector", fmt.Sprintf("connector %q not found", name))
				return diags
			}
			id := connectors[i].UUIDURL
			if wanted[id] {
				// Names that differ only in case match the same connector.
				continue
			}
			wanted[id] = true
			if !slices.ContainsFunc(current, func(a eaa.AppAgent) bool { return a.UUIDURL == id }) {
				assign = append(assign, eaa.AgentUUIDURL{UUIDURL: id})
			}
		}
	}
	var unassign []string
	for _, agent := range current {
		if !wanted[agent.UUIDURL] {
			unassign = append(unassign, agent.UUIDURL)
		}
	}

	if len(assign) > 0 {
		if _, err := client.AssignAgents(ctx, eaa.AssignAgentsRequest{AppUUIDURL: appUUID, ContractID: contractID, Body: eaa.AssignAgentsBody{Agents: assign}}); err != nil {
			diags.AddError("Failed to Assign Connectors", fmt.Sprintf("application %s: %s", appUUID, err))
			return diags
		}
	}
	if len(unassign) > 0 {
		if err := client.UnAssignAgents(ctx, eaa.UnAssignAgentsRequest{AppUUIDURL: appUUID, ContractID: contractID, Body: eaa.UnAssignAgentsBody{Agents: unassign}}); err != nil {
			diags.AddError("Failed to Unassign Connectors", fmt.Sprintf("application %s: %s", appUUID, err))
		}
	}
	return diags
}

// readAgents returns the names of the assigned connectors.
func readAgents(ctx context.Context, client eaa.EAA, appUUID, contractID string, prior types.Set) (types.Set, diag.Diagnostics) {
	priorNames, diags := elementsOf[string](ctx, prior)
	agents, err := listAppAgents(ctx, client, appUUID, contractID)
	if err != nil {
		diags.AddError("Failed to Read Connectors", fmt.Sprintf("connectors of application %s: %s", appUUID, err))
		return prior, diags
	}
	if len(agents) == 0 && prior.IsNull() {
		return types.SetNull(types.StringType), diags
	}

	names := make([]attr.Value, 0, len(agents))
	for _, agent := range agents {
		name := agent.Name
		if i := slices.IndexFunc(priorNames, func(p string) bool { return strings.EqualFold(p, agent.Name) }); i >= 0 {
			name = priorNames[i]
		}
		names = append(names, types.StringValue(name))
	}
	set, d := types.SetValue(types.StringType, names)
	diags.Append(d...)
	return set, diags
}

// listAppIDPMemberships returns the identity provider memberships of the application.
func listAppIDPMemberships(ctx context.Context, client eaa.EAA, appUUID, contractID string) ([]eaa.AppIDPMembership, error) {
	return listAll(func(offset int64) ([]eaa.AppIDPMembership, eaa.PaginationMeta, error) {
		resp, err := client.ListAppIDPMembership(ctx, eaa.ListAppIDPMembershipRequest{
			AppUUIDURL: appUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset,
		})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.AppIDPMemberships, resp.Meta, nil
	})
}

// reconcileAppAuthentication assigns the configured identity provider, directories and groups.
func reconcileAppAuthentication(ctx context.Context, client eaa.EAA, plan applicationResourceModel, state *applicationResourceModel) (idpAssigned bool, diags diag.Diagnostics) {
	appUUID, contractID := plan.UUIDURL.ValueString(), plan.ContractID.ValueString()

	if state != nil {
		if plan.AuthEnabled.Equal(state.AuthEnabled) && plan.AppAuthentication.Equal(state.AppAuthentication) {
			return false, diags
		}
		if len(plan.AppAuthentication.Elements()) == 0 && len(state.AppAuthentication.Elements()) == 0 {
			return false, diags
		}
	}

	var target *resolvedAppAuthentication
	if plan.AuthEnabled.ValueString() == "true" {
		auths, d := elementsOf[appAuthenticationModel](ctx, plan.AppAuthentication)
		diags.Append(d...)
		if diags.HasError() {
			return false, diags
		}
		if len(auths) > 0 {
			target, d = resolveAppAuthentication(ctx, client, appUUID, contractID, auths[0])
			diags.Append(d...)
			if diags.HasError() {
				return false, diags
			}
		}
	}
	if state == nil && target == nil {
		return false, diags
	}

	memberships, err := listAppIDPMemberships(ctx, client, appUUID, contractID)
	if err != nil {
		diags.AddError("Failed to Read Identity Providers", fmt.Sprintf("identity providers of application %s: %s", appUUID, err))
		return false, diags
	}

	if target != nil && len(memberships) == 1 && memberships[0].IDP.IDPUUIDURL == target.idp.UUIDURL {
		reassign := false
		if state != nil {
			var d diag.Diagnostics
			reassign, d = idpMayBeReassigned(ctx, plan, state)
			diags.Append(d...)
			if diags.HasError() {
				return false, diags
			}
		}
		if !reassign {
			diags.Append(assignDirectories(ctx, client, appUUID, contractID, target)...)
			return false, diags
		}
	}

	if len(memberships) > 0 {
		ids := make([]string, 0, len(memberships))
		for _, membership := range memberships {
			ids = append(ids, membership.UUIDURL)
		}
		if err := client.BulkUnAssignAppIDP(ctx, eaa.BulkUnAssignAppIDPRequest{ContractID: contractID, Body: eaa.BulkUnAssignAppIDPBody{AppIDPUUIDURLs: ids}}); err != nil {
			diags.AddError("Failed to Unassign Identity Providers", fmt.Sprintf("application %s: %s", appUUID, err))
			return false, diags
		}
	}
	if target == nil {
		return false, diags
	}

	if _, err := client.AssignAppIDP(ctx, eaa.AssignAppIDPRequest{ContractID: contractID, Body: eaa.AssignAppIDPBody{App: appUUID, IDP: target.idp.UUIDURL}}); err != nil {
		diags.AddError("Failed to Assign Identity Provider", fmt.Sprintf("IDP %q to application %s: %s", target.idp.Name, appUUID, err))
		return false, diags
	}
	diags.Append(assignDirectories(ctx, client, appUUID, contractID, target)...)
	return true, diags
}

// resolveAppAuthentication finds the identity provider, directories and groups of an app_authentication block. As in
// the previous standalone EAA provider, a directory without app_groups gets all its groups, with enable_mfa inherit.
func resolveAppAuthentication(ctx context.Context, client eaa.EAA, appUUID, contractID string, auth appAuthenticationModel) (*resolvedAppAuthentication, diag.Diagnostics) {
	directories, diags := elementsOf[appDirectoryModel](ctx, auth.AppDirectories)
	if diags.HasError() {
		return nil, diags
	}
	idpName := auth.AppIDP.ValueString()
	if idpName == "" {
		if len(directories) > 0 {
			diags.AddError("Failed to Assign Identity Provider", "app_authentication.app_idp is required to assign directories")
		}
		return nil, diags
	}

	idps, err := listAll(func(offset int64) ([]eaa.IDPData, eaa.PaginationMeta, error) {
		resp, err := client.ListIDPs(ctx, eaa.ListIDPsRequest{ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.IDPs, resp.Meta, nil
	})
	if err != nil {
		diags.AddError("Failed to Find Identity Provider", fmt.Sprintf("IDP %q for application %s: %s", idpName, appUUID, err))
		return nil, diags
	}
	i := slices.IndexFunc(idps, func(idp eaa.IDPData) bool { return idp.Name == idpName })
	if i < 0 {
		diags.AddError("Failed to Find Identity Provider", fmt.Sprintf("IDP %q not found", idpName))
		return nil, diags
	}
	resolved := &resolvedAppAuthentication{idp: idps[i]}
	if len(directories) == 0 {
		return resolved, diags
	}

	idpDirectories, err := listIDPDirectories(ctx, client, resolved.idp.UUIDURL, contractID)
	if err != nil {
		diags.AddError("Failed to Find Directory", fmt.Sprintf("directories of IDP %q for application %s: %s", idpName, appUUID, err))
		return nil, diags
	}
	for _, directory := range directories {
		j := slices.IndexFunc(idpDirectories, func(d eaa.DirectoryData) bool { return d.Name == directory.Name.ValueString() })
		if j < 0 {
			diags.AddError("Failed to Find Directory", fmt.Sprintf("directory %q not found in IDP %q", directory.Name.ValueString(), idpName))
			return nil, diags
		}
		found := idpDirectories[j]

		groups, d := elementsOf[appGroupModel](ctx, directory.AppGroups)
		diags.Append(d...)
		if diags.HasError() {
			return nil, diags
		}
		assignments := make([]eaa.AppGroupAssignment, 0, max(len(groups), len(found.Groups)))
		if len(groups) == 0 {
			for _, g := range found.Groups {
				assignments = append(assignments, eaa.AppGroupAssignment{UUIDURL: g.UUIDURL, EnableMFA: enableMFAInherit})
			}
		}
		for _, group := range groups {
			k := slices.IndexFunc(found.Groups, func(g eaa.GroupData) bool { return g.Name == group.Name.ValueString() })
			if k < 0 {
				diags.AddError("Failed to Find Group", fmt.Sprintf("group %q not found in directory %q", group.Name.ValueString(), found.Name))
				return nil, diags
			}
			assignments = append(assignments, eaa.AppGroupAssignment{UUIDURL: found.Groups[k].UUIDURL, EnableMFA: group.EnableMFA.ValueString()})
		}
		resolved.directories = append(resolved.directories, resolvedDirectory{directory: found, enableMFA: directory.EnableMFA.ValueString(), groups: assignments})
	}
	return resolved, diags
}

// assignDirectories assigns each resolved directory and its groups. The API keeps a directory or group that is
// already assigned, and updates the enable_mfa of a directory.
func assignDirectories(ctx context.Context, client eaa.EAA, appUUID, contractID string, auth *resolvedAppAuthentication) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, directory := range auth.directories {
		if _, err := client.AssignIDPDirectory(ctx, eaa.AssignIDPDirectoryRequest{ContractID: contractID, Body: eaa.AssignIDPDirectoryBody{Data: []eaa.AssignIDPDirectoryBodyItem{{
			Apps:        []string{appUUID},
			Directories: []eaa.DirectoryAssignment{{UUIDURL: directory.directory.UUID, EnableMFA: directory.enableMFA}},
		}}}}); err != nil {
			diags.AddError("Failed to Assign Directory", fmt.Sprintf("directory %q to application %s: %s", directory.directory.Name, appUUID, err))
			return diags
		}
		if len(directory.groups) == 0 {
			continue
		}
		if _, err := client.AssignIDPDirectoryGroups(ctx, eaa.AssignIDPDirectoryGroupsRequest{ContractID: contractID, Body: eaa.AssignIDPDirectoryGroupsBody{Data: []eaa.AssignIDPDirectoryGroupsBodyItem{{
			Apps:   []string{appUUID},
			Groups: directory.groups,
		}}}}); err != nil {
			diags.AddError("Failed to Assign Groups", fmt.Sprintf("groups of directory %q to application %s: %s", directory.directory.Name, appUUID, err))
			return diags
		}
	}
	return diags
}

// authNeedsReassign reports whether going from the state to the plan app_authentication removes a directory or a
// group, or changes the enable_mfa of a group.
func authNeedsReassign(ctx context.Context, plan, state appAuthenticationModel) (bool, diag.Diagnostics) {
	if plan.AppDirectories.IsUnknown() {
		return true, nil
	}
	planDirectories, diags := elementsOf[appDirectoryModel](ctx, plan.AppDirectories)
	stateDirectories, d := elementsOf[appDirectoryModel](ctx, state.AppDirectories)
	diags.Append(d...)
	if diags.HasError() {
		return true, diags
	}
	for _, s := range stateDirectories {
		i := slices.IndexFunc(planDirectories, func(p appDirectoryModel) bool { return p.Name.Equal(s.Name) })
		if i < 0 || planDirectories[i].AppGroups.IsUnknown() {
			return true, diags
		}
		planGroups, d := elementsOf[appGroupModel](ctx, planDirectories[i].AppGroups)
		diags.Append(d...)
		stateGroups, d := elementsOf[appGroupModel](ctx, s.AppGroups)
		diags.Append(d...)
		if diags.HasError() {
			return true, diags
		}
		if (len(planGroups) == 0) != (len(stateGroups) == 0) {
			return true, diags
		}
		for _, sg := range stateGroups {
			if !slices.ContainsFunc(planGroups, func(pg appGroupModel) bool { return pg.Name.Equal(sg.Name) && pg.EnableMFA.Equal(sg.EnableMFA) }) {
				return true, diags
			}
		}
	}
	return false, diags
}

// readAppAuthentication reads the identity provider, directory and group memberships.
func readAppAuthentication(ctx context.Context, client eaa.EAA, appUUID, contractID, authEnabled string, prior types.List, importing bool) (types.List, diag.Diagnostics) {
	priorAuths, diags := elementsOf[appAuthenticationModel](ctx, prior)
	if authEnabled != "true" || (!importing && len(priorAuths) == 0) {
		if !tf.IsKnown(prior) {
			return listOf(ctx, appAuthenticationModel{}.attrTypes(), []appAuthenticationModel{})
		}
		return prior, diags
	}

	idps, err := listAppIDPMemberships(ctx, client, appUUID, contractID)
	if err != nil {
		diags.AddError("Failed to Read Identity Providers", fmt.Sprintf("identity providers of application %s: %s", appUUID, err))
		return prior, diags
	}
	directories, err := listAll(func(offset int64) ([]eaa.AppDirectoryMembership, eaa.PaginationMeta, error) {
		resp, err := client.ListAppDirectoryMembership(ctx, eaa.ListAppDirectoryMembershipRequest{
			AppUUIDURL: appUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset,
		})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.AppDirectoryMemberships, resp.Meta, nil
	})
	if err != nil {
		diags.AddError("Failed to Read Directories", fmt.Sprintf("directories of application %s: %s", appUUID, err))
		return prior, diags
	}
	groups, err := listAll(func(offset int64) ([]eaa.AppGroupMembership, eaa.PaginationMeta, error) {
		resp, err := client.ListAppGroupMembership(ctx, eaa.ListAppGroupMembershipRequest{
			AppUUIDURL: appUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset,
		})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.AppGroupMemberships, resp.Meta, nil
	})
	if err != nil {
		diags.AddError("Failed to Read Groups", fmt.Sprintf("groups of application %s: %s", appUUID, err))
		return prior, diags
	}
	if importing && len(idps) == 0 {
		return listOf(ctx, appAuthenticationModel{}.attrTypes(), []appAuthenticationModel{})
	}
	var idpDirectories []eaa.DirectoryData
	if importing {
		if idpDirectories, err = listIDPDirectories(ctx, client, idps[0].IDP.IDPUUIDURL, contractID); err != nil {
			diags.AddError("Failed to Read Directories", fmt.Sprintf("directories of IDP %q for application %s: %s", idps[0].IDP.Name, appUUID, err))
			return prior, diags
		}
	}

	var priorAuth appAuthenticationModel
	if len(priorAuths) > 0 {
		priorAuth = priorAuths[0]
	}
	directoryList, d := buildAppDirectories(ctx, directories, groups, idpDirectories, priorAuth.AppDirectories)
	diags.Append(d...)

	idp := types.StringNull()
	if len(idps) > 0 {
		idp = types.StringValue(idps[0].IDP.Name)
	}
	list, d := listOf(ctx, appAuthenticationModel{}.attrTypes(), []appAuthenticationModel{{AppIDP: idp, AppDirectories: directoryList}})
	diags.Append(d...)
	return list, diags
}

// buildAppDirectories builds app_directories from the directory and group memberships, in the order of the prior
// directories and groups. A directory gets no app_groups when the prior one had none or, on import, when it has all
// the groups of its IDP directory.
func buildAppDirectories(ctx context.Context, directories []eaa.AppDirectoryMembership, groups []eaa.AppGroupMembership,
	idpDirectories []eaa.DirectoryData, prior types.List) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	priorDirectories, d := elementsOf[appDirectoryModel](ctx, prior)
	diags.Append(d...)
	priorNames := make([]string, 0, len(priorDirectories))
	for _, p := range priorDirectories {
		priorNames = append(priorNames, p.Name.ValueString())
	}

	directoryModels := make([]appDirectoryModel, 0, len(directories))
	for _, directory := range orderLike(directories, priorNames, func(m eaa.AppDirectoryMembership) string { return m.Directory.Name }) {
		var directoryGroups []eaa.AppGroupMembership
		for _, g := range groups {
			if g.Group.DirUUIDURL == directory.Directory.DirectoryUUIDURL {
				directoryGroups = append(directoryGroups, g)
			}
		}
		var priorGroupNames []string
		allGroups := false
		if i := slices.IndexFunc(priorDirectories, func(p appDirectoryModel) bool { return p.Name.ValueString() == directory.Directory.Name }); i >= 0 {
			priorGroups, d := elementsOf[appGroupModel](ctx, priorDirectories[i].AppGroups)
			diags.Append(d...)
			for _, g := range priorGroups {
				priorGroupNames = append(priorGroupNames, g.Name.ValueString())
			}
			allGroups = len(priorGroups) == 0
		} else if k := slices.IndexFunc(idpDirectories, func(d eaa.DirectoryData) bool { return d.UUID == directory.Directory.DirectoryUUIDURL }); k >= 0 {
			allGroups = allGroupsAssigned(idpDirectories[k], directoryGroups)
		}
		groupModels := make([]appGroupModel, 0, len(directoryGroups))
		if !allGroups {
			for _, g := range orderLike(directoryGroups, priorGroupNames, func(g eaa.AppGroupMembership) string { return g.Group.GroupName }) {
				groupModels = append(groupModels, appGroupModel{Name: types.StringValue(g.Group.GroupName), EnableMFA: enableMFAValue(g.EnableMFA)})
			}
		}
		groupList, d := listOf(ctx, appGroupModel{}.attrTypes(), groupModels)
		diags.Append(d...)
		directoryModels = append(directoryModels, appDirectoryModel{
			Name:      types.StringValue(directory.Directory.Name),
			EnableMFA: enableMFAValue(directory.EnableMFA),
			AppGroups: groupList,
		})
	}
	directoryList, d := listOf(ctx, appDirectoryModel{}.attrTypes(), directoryModels)
	diags.Append(d...)
	return directoryList, diags
}

// enableMFAValue returns the enable_mfa of a membership; the API leaves it empty for the default.
func enableMFAValue(value string) types.String {
	if value == "" {
		return types.StringValue(enableMFAInherit)
	}
	return types.StringValue(value)
}

// listIDPDirectories returns the directories of an identity provider, with their groups.
func listIDPDirectories(ctx context.Context, client eaa.EAA, idpUUID, contractID string) ([]eaa.DirectoryData, error) {
	return listAll(func(offset int64) ([]eaa.DirectoryData, eaa.PaginationMeta, error) {
		resp, err := client.ListIDPDirectories(ctx, eaa.ListIDPDirectoriesRequest{IDPUUID: idpUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Directories, resp.Meta, nil
	})
}

// allGroupsAssigned reports whether the assigned groups are exactly the groups of the directory, each with
// enable_mfa inherit: what a directory without app_groups gets.
func allGroupsAssigned(directory eaa.DirectoryData, assigned []eaa.AppGroupMembership) bool {
	if len(assigned) != len(directory.Groups) {
		return false
	}
	for _, g := range assigned {
		if enableMFAValue(g.EnableMFA).ValueString() != enableMFAInherit ||
			!slices.ContainsFunc(directory.Groups, func(d eaa.GroupData) bool { return d.UUIDURL == g.Group.GroupUUIDURL }) {
			return false
		}
	}
	return true
}
