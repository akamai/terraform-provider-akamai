package eaa

import (
	"context"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdvancedSettingsKeySet(t *testing.T) {
	t.Parallel()

	keys := advancedSettingsKeySet()
	for _, k := range []string{"login_url", "cookie_domain", "remote_spark_mapDisk", "jwt_claim_mapping", "x_wapp_pool_size"} {
		assert.True(t, keys.known[k], k)
	}
	assert.False(t, keys.known["remote_spark_map_disk"], "aliases are not wire keys")

	for _, k := range []string{"x_wapp_pool_size", "x_wapp_pool_timeout", "x_wapp_read_timeout", "app_server_read_timeout",
		"health_check_timeout", "idle_close_time_seconds", "keepalive_timeout", "login_timeout"} {
		assert.True(t, keys.numeric[k], k)
	}
	assert.False(t, keys.numeric["cors_max_age"], "string fields are not numeric")
	// The API stores the IdP expiry values as the strings sent, so they compare as strings.
	assert.False(t, keys.numeric["idp_idle_expiry"], "idp_idle_expiry is a string field")
	assert.False(t, keys.numeric["idp_max_expiry"], "idp_max_expiry is a string field")
}

func TestAdvancedSettingsKeyAliases(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "remote_spark_mapClipboard", wireKey("remote_spark_map_clipboard"))
	assert.Equal(t, "remote_spark_mapDisk", wireKey("remote_spark_mapDisk"))
	assert.Equal(t, "login_url", wireKey("login_url"))
	assert.Equal(t, "remote_spark_map_printer", aliasKey("remote_spark_mapPrinter"))
	assert.Equal(t, "login_url", aliasKey("login_url"))
}

func TestAdvancedSettingEqual(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		key, a, b string
		equal     bool
	}{
		"identical":                        {"login_url", "x", "x", true},
		"plain strings differ":             {"login_url", "x", "y", false},
		"json reformatted":                 {"custom_headers", `[{"header":"h","attribute":"a"}]`, `[ { "attribute" : "a", "header" : "h" } ]`, true},
		"json differs":                     {"custom_headers", `[{"header":"h"}]`, `[{"header":"i"}]`, false},
		"invalid json is never equal":      {"custom_headers", `[`, `[ `, false},
		"custom headers reordered":         {"custom_headers", `[{"header":"a","attribute":"1"},{"header":"b","attribute":"2"}]`, `[{"header":"b","attribute":"2"},{"header":"a","attribute":"1"}]`, true},
		"custom headers duplicates differ": {"custom_headers", `[{"header":"a"},{"header":"a"},{"header":"b"}]`, `[{"header":"a"},{"header":"b"},{"header":"b"}]`, false},
		"custom headers count differs":     {"custom_headers", `[{"header":"a"}]`, `[{"header":"a"},{"header":"a"}]`, false},
		"other json lists keep order":      {"form_post_attributes", `["a","b"]`, `["b","a"]`, false},
		"cookie domain string equals list": {"cookie_domain", "a.com", `["a.com"]`, true},
		"cookie domain empty equals []":    {"cookie_domain", "", "[]", true},
		"cookie domain lists differ":       {"cookie_domain", `["a.com","b.com"]`, `["b.com","a.com"]`, false},
		"numeric leading zero":             {"x_wapp_pool_size", "020", "20", true},
		"numeric differs":                  {"x_wapp_pool_size", "20", "21", false},
		"numeric non-number":               {"x_wapp_pool_size", "abc", "20", false},
		"string key with leading zero":     {"cors_max_age", "020", "20", false},
		"session sticky false equals null": {"session_sticky", "false", "", true},
		"session sticky null equals false": {"session_sticky", "", "false", true},
		"session sticky true differs":      {"session_sticky", "true", "", false},
		"session sticky true vs false":     {"session_sticky", "true", "false", false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.equal, advancedSettingEqual(tc.key, tc.a, tc.b))
		})
	}
}

func TestAdvancedSettingsSemanticEquals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	old := newAdvancedSettingsValue(map[string]string{"cookie_domain": "a.com", "x_wapp_pool_size": "020", "login_url": "u"})

	equal, diags := old.MapSemanticEquals(ctx, newAdvancedSettingsValue(map[string]string{"cookie_domain": `["a.com"]`, "x_wapp_pool_size": "20", "login_url": "u"}))
	require.False(t, diags.HasError())
	assert.True(t, equal)

	equal, _ = old.MapSemanticEquals(ctx, newAdvancedSettingsValue(map[string]string{"cookie_domain": "a.com", "x_wapp_pool_size": "20"}))
	assert.False(t, equal, "a missing key is a difference")

	equal, _ = old.MapSemanticEquals(ctx, newAdvancedSettingsNull())
	assert.False(t, equal, "null is never semantically equal")

	_, diags = old.MapSemanticEquals(ctx, types.MapValueMust(types.StringType, map[string]attr.Value{}))
	assert.True(t, diags.HasError(), "a foreign value type is reported")
}

func TestAdvancedSettingsTypeRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	typ := newAdvancedSettingsType()
	assert.True(t, typ.Equal(newAdvancedSettingsType()))
	assert.False(t, typ.Equal(types.MapType{ElemType: types.StringType}))

	raw := tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{
		"login_url": tftypes.NewValue(tftypes.String, "u"),
	})
	value, err := typ.ValueFromTerraform(ctx, raw)
	require.NoError(t, err)
	assert.Equal(t, newAdvancedSettingsValue(map[string]string{"login_url": "u"}), value)

	assert.Equal(t, map[string]string{}, newAdvancedSettingsNull().knownElements())
	withUnknown := advancedSettingsValue{MapValue: types.MapValueMust(types.StringType, map[string]attr.Value{
		"login_url": types.StringValue("u"),
		"user_name": types.StringUnknown(),
	})}
	assert.Equal(t, map[string]string{"login_url": "u"}, withUnknown.knownElements())
}

func TestAdvancedSettingsMayBeTrue(t *testing.T) {
	t.Parallel()

	settings := advancedSettingsValue{MapValue: types.MapValueMust(types.StringType, map[string]attr.Value{
		"g2o_enabled":                 types.StringValue("true"),
		"edge_authentication_enabled": types.StringUnknown(),
		"sticky_agent":                types.StringValue("false"),
	})}
	assert.True(t, settings.mayBeTrue("g2o_enabled"))
	assert.True(t, settings.mayBeTrue("edge_authentication_enabled"))
	assert.False(t, settings.mayBeTrue("sticky_agent"))
	assert.False(t, settings.mayBeTrue("login_url"))
	assert.True(t, advancedSettingsValue{MapValue: types.MapUnknown(types.StringType)}.mayBeTrue("g2o_enabled"))
	assert.False(t, newAdvancedSettingsNull().mayBeTrue("g2o_enabled"))
}

func TestAppAuthWire(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "none", appAuthWire("SAML2.0", authSAML))
	assert.Equal(t, "none", appAuthWire("wsfed", authWSFed))
	assert.Equal(t, "oidc", appAuthWire("OpenID Connect 1.0", authOIDC))
	assert.Equal(t, "kerberos", appAuthWire("kerberos", authNone))
}

func TestHealthCheckTranslation(t *testing.T) {
	t.Parallel()

	wire, err := healthCheckWire("TCP")
	require.NoError(t, err)
	assert.Equal(t, "5", wire)

	wire, err = healthCheckWire("3")
	require.NoError(t, err)
	assert.Equal(t, "3", wire)

	_, err = healthCheckWire("PING")
	assert.EqualError(t, err, `unknown health check type "PING"; use one of Default, HTTP, HTTPS, TLS, SSLv3, TCP, None, or its number`)

	assert.Equal(t, "HTTPS", healthCheckName("2"))
	assert.Equal(t, "42", healthCheckName("42"))
}

func TestOverlayAdvancedSettings(t *testing.T) {
	t.Parallel()

	base := eaa.AdvancedSettings{
		AppAuth:      "none",
		LoginURL:     ptr.To("https://login.example.com"),
		CookieDomain: eaa.CookieDomains{"a.example.com"},
		HostKey:      nil,
	}

	t.Run("no settings returns the base unchanged", func(t *testing.T) {
		t.Parallel()
		got, err := overlayAdvancedSettings(base, map[string]string{}, authNone)
		require.NoError(t, err)
		assert.Equal(t, base, got)
	})

	t.Run("applies every kind of key and keeps the rest of the base", func(t *testing.T) {
		t.Parallel()
		got, err := overlayAdvancedSettings(base, map[string]string{
			"logout_url":                 "https://logout.example.com",
			"x_wapp_pool_size":           "020",
			"custom_headers":             `[{"attribute":"","attribute_type":"user","header":"X-User"}]`,
			"remote_spark_map_clipboard": "true",
			"remote_spark_mapDisk":       "false",
			"health_check_type":          "TCP",
			"app_auth":                   "SAML2.0",
			"request_parameters":         `{"a":"b"}`,
		}, authSAML)
		require.NoError(t, err)

		want := base
		want.LogoutURL = ptr.To("https://logout.example.com")
		want.XWappPoolSize = 20
		want.CustomHeaders = []eaa.CustomHeader{{AttributeType: "user", Header: "X-User"}}
		want.RemoteSparkMapClipboard = "true"
		want.RemoteSparkMapDisk = "false"
		want.HealthCheckType = "5"
		want.AppAuth = "none"
		want.RequestParameters = map[string]any{"a": "b"}
		assert.Equal(t, want, got)
	})

	t.Run("cookie_domain takes a domain, a list, or [] to clear", func(t *testing.T) {
		t.Parallel()
		got, err := overlayAdvancedSettings(base, map[string]string{"cookie_domain": "b.example.com"}, authNone)
		require.NoError(t, err)
		assert.Equal(t, eaa.CookieDomains{"b.example.com"}, got.CookieDomain)

		got, err = overlayAdvancedSettings(base, map[string]string{"cookie_domain": `["b.example.com","c.example.com"]`}, authNone)
		require.NoError(t, err)
		assert.Equal(t, eaa.CookieDomains{"b.example.com", "c.example.com"}, got.CookieDomain)

		got, err = overlayAdvancedSettings(base, map[string]string{"cookie_domain": "[]"}, authNone)
		require.NoError(t, err)
		assert.Equal(t, eaa.CookieDomains{}, got.CookieDomain)

		got, err = overlayAdvancedSettings(base, map[string]string{"cookie_domain": ""}, authNone)
		require.NoError(t, err)
		assert.Nil(t, got.CookieDomain, `"" is sent as null, which leaves the domains unchanged`)
	})

	t.Run("an invalid value is an error naming the key", func(t *testing.T) {
		t.Parallel()
		_, err := overlayAdvancedSettings(base, map[string]string{"custom_headers": "nope"}, authNone)
		assert.EqualError(t, err, `advanced setting "custom_headers": the value must be a JSON document; use jsonencode(...)`)
	})
}

func TestValidateAdvancedSettings(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		settings map[string]string
		expected []string // "key: message"
	}{
		"valid keys and values": {
			settings: map[string]string{"login_url": "u", "remote_spark_map_disk": "true", "x_wapp_pool_size": "10", "cookie_domain": `["a.com"]`},
		},
		"unknown key": {
			settings: map[string]string{"not_a_setting": "x"},
			expected: []string{`not_a_setting: unknown advanced setting "not_a_setting"`},
		},
		"alias and wire key both set": {
			settings: map[string]string{"remote_spark_map_disk": "true", "remote_spark_mapDisk": "true"},
			expected: []string{`remote_spark_map_disk: "remote_spark_map_disk" and "remote_spark_mapDisk" set the same advanced setting; set only one of them`},
		},
		"invalid json": {
			settings: map[string]string{"custom_headers": "nope"},
			expected: []string{`custom_headers: the value must be a JSON document; use jsonencode(...)`},
		},
		"json of the wrong shape": {
			settings: map[string]string{"custom_headers": `{"header":"h"}`},
			expected: []string{`custom_headers: json: cannot unmarshal object into Go struct field AdvancedSettings.custom_headers of type []eaa.CustomHeader`},
		},
		"non-numeric numeric key": {
			settings: map[string]string{"x_wapp_pool_size": "many"},
			expected: []string{`x_wapp_pool_size: parse numeric string "many": strconv.ParseInt: parsing "many": invalid syntax`},
		},
		"cookie_domain list of non-strings": {
			settings: map[string]string{"cookie_domain": "[1]"},
			expected: []string{`cookie_domain: cookie_domain: expected a string or a list of strings: json: cannot unmarshal number into Go value of type string`},
		},
		"unknown health check type": {
			settings: map[string]string{"health_check_type": "PING"},
			expected: []string{`health_check_type: unknown health check type "PING"; use one of Default, HTTP, HTTPS, TLS, SSLv3, TCP, None, or its number`},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, problem := range validateAdvancedSettings(tc.settings) {
				got = append(got, problem.key+": "+problem.err.Error())
			}
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestExtractAdvancedSettings(t *testing.T) {
	t.Parallel()

	api := eaa.AdvancedSettings{
		AppAuth:                 "none",
		LoginURL:                ptr.To("https://login.example.com"),
		XWappPoolSize:           20,
		CookieDomain:            eaa.CookieDomains{"a.example.com"},
		CustomHeaders:           []eaa.CustomHeader{{AttributeType: "user", Header: "X-User"}},
		RemoteSparkMapClipboard: "true",
		HealthCheckType:         "5",
		G2OKey:                  ptr.To("g2o-key"),
	}

	t.Run("reads only the owned keys, in their configured spelling", func(t *testing.T) {
		t.Parallel()
		got, err := extractAdvancedSettings(api, map[string]string{
			"login_url":                  "old",
			"x_wapp_pool_size":           "020",
			"cookie_domain":              `["a.example.com"]`,
			"custom_headers":             `[]`,
			"remote_spark_map_clipboard": "false",
			"health_check_type":          "TCP",
			"app_auth":                   "SAML2.0",
			"logout_url":                 "x",
		}, false, authSAML)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"login_url":                  "https://login.example.com",
			"x_wapp_pool_size":           "20",
			"cookie_domain":              "a.example.com",
			"custom_headers":             `[{"attribute_type":"user","header":"X-User","attribute":""}]`,
			"remote_spark_map_clipboard": "true",
			"health_check_type":          "TCP",
			"app_auth":                   "SAML2.0",
			"logout_url":                 "",
		}, got)
	})

	t.Run("a different api value replaces the configured spelling", func(t *testing.T) {
		t.Parallel()
		got, err := extractAdvancedSettings(api, map[string]string{"health_check_type": "HTTP", "app_auth": "SAML2.0"}, false, authNone)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"health_check_type": "TCP", "app_auth": "none"}, got)
	})

	t.Run("cookie_domain with several domains is a JSON list, none is empty", func(t *testing.T) {
		t.Parallel()
		several := eaa.AdvancedSettings{CookieDomain: eaa.CookieDomains{"a.com", "b.com"}}
		got, err := extractAdvancedSettings(several, map[string]string{"cookie_domain": ""}, false, authNone)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"cookie_domain": `["a.com","b.com"]`}, got)

		got, err = extractAdvancedSettings(eaa.AdvancedSettings{}, map[string]string{"cookie_domain": "a.com"}, false, authNone)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"cookie_domain": ""}, got)
	})

	t.Run("import reads every key with a value under its alias", func(t *testing.T) {
		t.Parallel()
		got, err := extractAdvancedSettings(api, nil, true, authNone)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"app_auth":                   "none",
			"login_url":                  "https://login.example.com",
			"x_wapp_pool_size":           "20",
			"cookie_domain":              "a.example.com",
			"custom_headers":             `[{"attribute_type":"user","header":"X-User","attribute":""}]`,
			"remote_spark_map_clipboard": "true",
			"health_check_type":          "TCP",
			"g2o_key":                    "g2o-key",
		}, got)
	})
}
