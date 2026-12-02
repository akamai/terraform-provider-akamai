package eaa

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplicationEnums(t *testing.T) {
	t.Parallel()

	id, ok := appProfileEnum.toID("smb")
	assert.True(t, ok)
	assert.Equal(t, int64(10), id)

	_, ok = appTypeEnum.toID("unknown")
	assert.False(t, ok)

	assert.Equal(t, "tunnel", clientAppModeEnum.toName(2))
	// Unknown ids fall back to the decimal string.
	assert.Equal(t, "42", appDomainEnum.toName(42))

	assert.Equal(t, []string{"enterprise", "saas", "bookmark", "tunnel"}, appTypeEnum.names())
}

func TestIsNotFound(t *testing.T) {
	t.Parallel()

	notFound := fmt.Errorf("%w: %w", eaa.ErrGetApplication, &eaa.Error{StatusCode: http.StatusNotFound, Title: "Not Found"})
	serverErr := fmt.Errorf("%w: %w", eaa.ErrGetApplication, &eaa.Error{StatusCode: http.StatusInternalServerError})

	assert.True(t, isNotFound(notFound))
	assert.False(t, isNotFound(serverErr))
	assert.False(t, isNotFound(errors.New("plain")))
	assert.False(t, isNotFound(nil))
}

func TestListAll(t *testing.T) {
	t.Parallel()

	t.Run("walks pages by the limit the api reports", func(t *testing.T) {
		t.Parallel()
		var offsets []int64
		got, err := listAll(func(offset int64) ([]string, eaa.PaginationMeta, error) {
			offsets = append(offsets, offset)
			switch offset {
			case 0:
				return []string{"a", "b"}, eaa.PaginationMeta{Limit: 2, Next: ptr.To("next")}, nil
			case 2:
				return []string{"c"}, eaa.PaginationMeta{Limit: 2}, nil
			}
			return nil, eaa.PaginationMeta{}, fmt.Errorf("unexpected offset %d", offset)
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b", "c"}, got)
		assert.Equal(t, []int64{0, 2}, offsets)
	})

	t.Run("stops on an empty page even when next is set", func(t *testing.T) {
		t.Parallel()
		calls := 0
		got, err := listAll(func(offset int64) ([]string, eaa.PaginationMeta, error) {
			calls++
			if offset == 0 {
				return []string{"a"}, eaa.PaginationMeta{Limit: 1, Next: ptr.To("next")}, nil
			}
			return []string{}, eaa.PaginationMeta{Limit: 1, Next: ptr.To("next")}, nil
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"a"}, got)
		assert.Equal(t, 2, calls)
	})

	t.Run("returns the error and no partial result", func(t *testing.T) {
		t.Parallel()
		got, err := listAll(func(offset int64) ([]string, eaa.PaginationMeta, error) {
			if offset == 0 {
				return []string{"a"}, eaa.PaginationMeta{Limit: 1, Next: ptr.To("next")}, nil
			}
			return nil, eaa.PaginationMeta{}, errors.New("boom")
		})
		assert.EqualError(t, err, "boom")
		assert.Nil(t, got)
	})
}

func TestOrderLike(t *testing.T) {
	t.Parallel()

	id := func(s string) string { return s }

	assert.Equal(t, []string{"b", "a", "c", "d"},
		orderLike([]string{"a", "b", "c", "d"}, []string{"b", "a"}, id), "prior items first, rest in api order")
	assert.Equal(t, []string{"a", "b"},
		orderLike([]string{"a", "b"}, nil, id), "no prior keeps api order")
	assert.Equal(t, []string{"c", "a"},
		orderLike([]string{"a", "c"}, []string{"x", "c"}, id), "prior keys missing from api are ignored")
}

func TestStringHelpers(t *testing.T) {
	t.Parallel()

	assert.True(t, stringOrNull(nil).IsNull())
	assert.True(t, stringOrNull(ptr.To("")).IsNull())
	assert.Equal(t, types.StringValue("x"), stringOrNull(ptr.To("x")))

	assert.True(t, knownOrNull(types.StringUnknown()).IsNull())
	assert.Equal(t, types.StringValue("x"), knownOrNull(types.StringValue("x")))
}

func TestDeployApplication(t *testing.T) {
	t.Parallel()

	t.Run("warns when application is not ready", func(t *testing.T) {
		t.Parallel()
		m := &eaa.Mock{}
		mockAppDeploy(m, "C-0N7RAC7", "")

		diags := deployApplication(context.Background(), m, "app-uuid-1", "C-0N7RAC7")

		require.Len(t, diags, 1)
		assert.True(t, diags.HasError() == false)
		assert.Equal(t, "Application Not Deployed", diags[0].Summary())
		assert.Equal(t, "Application was not deployed because it is not ready. Check the EAA portal for details.", diags[0].Detail())
		m.AssertExpectations(t)
	})

	t.Run("succeeds when application is ready", func(t *testing.T) {
		t.Parallel()
		m := &eaa.Mock{}
		mockAppDeploy(m, "C-0N7RAC7", "cmd_1")

		diags := deployApplication(context.Background(), m, "app-uuid-1", "C-0N7RAC7")

		assert.Empty(t, diags)
		m.AssertExpectations(t)
	})
}

func TestPlanRegeneratedIDP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	wsfed := func(selfSigned types.Bool, signCert, entityID types.String) types.List {
		idp, diags := listOf(ctx, wsfedIDPModel{}.attrTypes(), []samlIDPModel{{
			EntityID: entityID, SignAlgo: types.StringValue("SHA256"),
			SignCert: signCert, SignKey: types.StringNull(), SelfSigned: selfSigned,
		}})
		require.False(t, diags.HasError())
		empty := func(attrTypes map[string]attr.Type) types.List {
			return types.ListValueMust(types.ObjectType{AttrTypes: attrTypes}, []attr.Value{})
		}
		list, diags := listOf(ctx, wsfedSettingsModel{}.attrTypes(), []wsfedSettingsModel{{
			SP: empty(wsfedSPModel{}.attrTypes()), IDP: idp,
			Subject: empty(wsfedSubjectModel{}.attrTypes()), Attrmap: empty(wsfedAttrMapModel{}.attrTypes()),
		}})
		require.False(t, diags.HasError())
		return list
	}
	idpOf := func(m *wsfedSettingsModel) *types.List { return &m.IDP }
	idpIn := func(list types.List) samlIDPModel {
		settings, diags := elementsOf[wsfedSettingsModel](ctx, list)
		require.False(t, diags.HasError())
		idps, diags := elementsOf[samlIDPModel](ctx, settings[0].IDP)
		require.False(t, diags.HasError())
		return idps[0]
	}
	cert := types.StringValue("CERT")
	entityID := types.StringValue("https://idp-1.example.com/wsfed/idp/sso")
	null := types.StringNull()

	tests := map[string]struct {
		plan, state, config   types.List
		idpChanged            bool
		expectSignCertUnknown bool
		expectEntityIDUnknown bool
	}{
		"self_signed turns true": {
			plan:                  wsfed(types.BoolValue(true), cert, entityID),
			state:                 wsfed(types.BoolValue(false), cert, entityID),
			config:                wsfed(types.BoolValue(true), null, null),
			expectSignCertUnknown: true,
		},
		"self_signed turns true with sign_cert in the configuration": {
			plan:   wsfed(types.BoolValue(true), cert, entityID),
			state:  wsfed(types.BoolValue(false), cert, entityID),
			config: wsfed(types.BoolValue(true), cert, null),
		},
		"identity provider changes with an unknown self_signed": {
			plan:                  wsfed(types.BoolUnknown(), cert, entityID),
			state:                 wsfed(types.BoolValue(true), cert, entityID),
			config:                wsfed(types.BoolUnknown(), null, null),
			idpChanged:            true,
			expectSignCertUnknown: true,
			expectEntityIDUnknown: true,
		},
		"identity provider changes with an uploaded certificate": {
			plan:                  wsfed(types.BoolValue(false), cert, entityID),
			state:                 wsfed(types.BoolValue(false), cert, entityID),
			config:                wsfed(types.BoolValue(false), null, null),
			idpChanged:            true,
			expectEntityIDUnknown: true,
		},
		"identity provider changes with entity_id in the configuration": {
			plan:                  wsfed(types.BoolValue(true), cert, entityID),
			state:                 wsfed(types.BoolValue(true), cert, entityID),
			config:                wsfed(types.BoolValue(true), null, entityID),
			idpChanged:            true,
			expectSignCertUnknown: true,
		},
		"nothing changes": {
			plan:   wsfed(types.BoolValue(true), cert, entityID),
			state:  wsfed(types.BoolValue(true), cert, entityID),
			config: wsfed(types.BoolValue(true), null, null),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, diags := planRegeneratedIDP(ctx, tc.plan, tc.state, tc.config, wsfedSettingsModel{}.attrTypes(), idpOf, tc.idpChanged)
			require.False(t, diags.HasError())
			idp := idpIn(got)
			if tc.expectSignCertUnknown {
				assert.True(t, idp.SignCert.IsUnknown())
			} else {
				assert.Equal(t, cert, idp.SignCert)
			}
			if tc.expectEntityIDUnknown {
				assert.True(t, idp.EntityID.IsUnknown())
			} else {
				assert.Equal(t, entityID, idp.EntityID)
			}
		})
	}
}

func TestPlanRegeneratedOIDCEndpoints(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	oidc := func(endpoint types.String) types.List {
		m := oidcSettingsModel{OIDCClients: types.ListValueMust(types.ObjectType{AttrTypes: oidcClientModel{}.attrTypes()}, []attr.Value{})}
		for _, e := range m.endpoints() {
			*e = endpoint
		}
		list, diags := listOf(ctx, oidcSettingsModel{}.attrTypes(), []oidcSettingsModel{m})
		require.False(t, diags.HasError())
		return list
	}

	got, diags := planRegeneratedOIDCEndpoints(ctx, oidc(types.StringValue("https://idp-1.example.com")))
	require.False(t, diags.HasError())
	settings, diags := elementsOf[oidcSettingsModel](ctx, got)
	require.False(t, diags.HasError())
	for _, e := range settings[0].endpoints() {
		assert.True(t, e.IsUnknown())
	}
}

func TestIDPMayBeReassigned(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	app := func(authEnabled, appIDP types.String) applicationResourceModel {
		auths := []appAuthenticationModel{}
		if !appIDP.IsNull() {
			auths = append(auths, appAuthenticationModel{
				AppIDP:         appIDP,
				AppDirectories: types.ListValueMust(types.ObjectType{AttrTypes: appDirectoryModel{}.attrTypes()}, []attr.Value{}),
			})
		}
		list, diags := listOf(ctx, appAuthenticationModel{}.attrTypes(), auths)
		require.False(t, diags.HasError())
		return applicationResourceModel{AuthEnabled: authEnabled, AppAuthentication: list}
	}
	on, off := types.StringValue("true"), types.StringValue("false")
	idp1, idp2 := types.StringValue("IDP-1"), types.StringValue("IDP-2")
	withState := func(m applicationResourceModel) *applicationResourceModel { return &m }

	tests := map[string]struct {
		plan     applicationResourceModel
		state    *applicationResourceModel
		expected bool
	}{
		"create with an identity provider":  {plan: app(on, idp1), expected: true},
		"create with auth_enabled off":      {plan: app(off, idp1)},
		"create without app_authentication": {plan: app(on, types.StringNull())},
		"app_idp changes":                   {plan: app(on, idp2), state: withState(app(on, idp1)), expected: true},
		"auth_enabled turns on":             {plan: app(on, idp1), state: withState(app(off, idp1)), expected: true},
		"nothing changes":                   {plan: app(on, idp1), state: withState(app(on, idp1))},
		"auth_enabled turns off":            {plan: app(off, idp1), state: withState(app(on, idp1))},
		"app_authentication is removed":     {plan: app(on, types.StringNull()), state: withState(app(on, idp1))},
		"app_idp is unknown":                {plan: app(on, types.StringUnknown()), state: withState(app(on, idp1)), expected: true},
		"auth_enabled is unknown":           {plan: app(types.StringUnknown(), idp1), state: withState(app(on, idp1)), expected: true},
		"app_authentication list is unknown": {
			plan:     applicationResourceModel{AuthEnabled: on, AppAuthentication: types.ListUnknown(types.ObjectType{AttrTypes: appAuthenticationModel{}.attrTypes()})},
			state:    withState(app(on, idp1)),
			expected: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, diags := idpMayBeReassigned(ctx, tc.plan, tc.state)
			require.False(t, diags.HasError())
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestAuthNeedsReassign(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	group := func(name, enableMFA string) appGroupModel {
		return appGroupModel{Name: types.StringValue(name), EnableMFA: types.StringValue(enableMFA)}
	}
	directory := func(name, enableMFA string, groups ...appGroupModel) appDirectoryModel {
		list, diags := listOf(ctx, appGroupModel{}.attrTypes(), groups)
		require.False(t, diags.HasError())
		return appDirectoryModel{Name: types.StringValue(name), EnableMFA: types.StringValue(enableMFA), AppGroups: list}
	}
	auth := func(directories ...appDirectoryModel) appAuthenticationModel {
		list, diags := listOf(ctx, appDirectoryModel{}.attrTypes(), directories)
		require.False(t, diags.HasError())
		return appAuthenticationModel{AppIDP: types.StringValue("IDP-1"), AppDirectories: list}
	}
	g1, g2 := group("Group-1", "inherit"), group("Group-2", "inherit")

	tests := map[string]struct {
		plan, state appAuthenticationModel
		expected    bool
	}{
		"nothing changes":                       {plan: auth(directory("Dir-1", "inherit", g1)), state: auth(directory("Dir-1", "inherit", g1))},
		"a directory is added":                  {plan: auth(directory("Dir-1", "inherit", g1), directory("Dir-2", "inherit")), state: auth(directory("Dir-1", "inherit", g1))},
		"a group is added":                      {plan: auth(directory("Dir-1", "inherit", g1, g2)), state: auth(directory("Dir-1", "inherit", g1))},
		"the enable_mfa of a directory changes": {plan: auth(directory("Dir-1", "enable", g1)), state: auth(directory("Dir-1", "inherit", g1))},
		"a directory is removed":                {plan: auth(), state: auth(directory("Dir-1", "inherit", g1)), expected: true},
		"a group is removed":                    {plan: auth(directory("Dir-1", "inherit", g1)), state: auth(directory("Dir-1", "inherit", g1, g2)), expected: true},
		"the enable_mfa of a group changes": {
			plan: auth(directory("Dir-1", "inherit", group("Group-1", "enable"))), state: auth(directory("Dir-1", "inherit", g1)), expected: true,
		},
		"a directory with all its groups gets app_groups": {plan: auth(directory("Dir-1", "inherit", g1)), state: auth(directory("Dir-1", "inherit")), expected: true},
		"a directory with app_groups gets all its groups": {plan: auth(directory("Dir-1", "inherit")), state: auth(directory("Dir-1", "inherit", g1)), expected: true},
		"the directories are unknown": {
			plan:     appAuthenticationModel{AppIDP: types.StringValue("IDP-1"), AppDirectories: types.ListUnknown(types.ObjectType{AttrTypes: appDirectoryModel{}.attrTypes()})},
			state:    auth(directory("Dir-1", "inherit", g1)),
			expected: true,
		},
		"the groups of a directory are unknown": {
			plan: auth(appDirectoryModel{
				Name: types.StringValue("Dir-1"), EnableMFA: types.StringValue("inherit"),
				AppGroups: types.ListUnknown(types.ObjectType{AttrTypes: appGroupModel{}.attrTypes()}),
			}),
			state:    auth(directory("Dir-1", "inherit", g1)),
			expected: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, diags := authNeedsReassign(ctx, tc.plan, tc.state)
			require.False(t, diags.HasError())
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestAllGroupsAssigned(t *testing.T) {
	t.Parallel()

	directory := eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{
		{Name: "Group-1", UUIDURL: "group-uuid-1"}, {Name: "Group-2", UUIDURL: "group-uuid-2"},
	}}
	membership := func(groupUUID, enableMFA string) eaa.AppGroupMembership {
		return eaa.AppGroupMembership{Group: eaa.GroupMembership{GroupUUIDURL: groupUUID}, EnableMFA: enableMFA}
	}

	tests := map[string]struct {
		directory eaa.DirectoryData
		assigned  []eaa.AppGroupMembership
		expected  bool
	}{
		"every group with inherit": {
			directory: directory,
			assigned:  []eaa.AppGroupMembership{membership("group-uuid-1", "inherit"), membership("group-uuid-2", "")},
			expected:  true,
		},
		"directory without groups": {
			directory: eaa.DirectoryData{Name: "Dir-2", UUID: "dir-uuid-2"},
			expected:  true,
		},
		"some of the groups": {
			directory: directory,
			assigned:  []eaa.AppGroupMembership{membership("group-uuid-1", "inherit")},
		},
		"every group, one with its own MFA setting": {
			directory: directory,
			assigned:  []eaa.AppGroupMembership{membership("group-uuid-1", "inherit"), membership("group-uuid-2", "enable")},
		},
		"a group of another directory": {
			directory: directory,
			assigned:  []eaa.AppGroupMembership{membership("group-uuid-1", "inherit"), membership("group-uuid-9", "inherit")},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, allGroupsAssigned(tc.directory, tc.assigned))
		})
	}
}
