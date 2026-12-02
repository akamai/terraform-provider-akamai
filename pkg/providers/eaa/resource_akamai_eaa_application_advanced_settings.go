package eaa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.MapTypable                    = advancedSettingsType{}
	_ basetypes.MapValuableWithSemanticEquals = advancedSettingsValue{}
)

// advancedSettingsKeyAliases maps the documented snake_case spelling of the three camelCase backend keys to their
// wire key.
var advancedSettingsKeyAliases = map[string]string{
	"remote_spark_map_clipboard": "remote_spark_mapClipboard",
	"remote_spark_map_disk":      "remote_spark_mapDisk",
	"remote_spark_map_printer":   "remote_spark_mapPrinter",
}

// jsonValuedAdvancedSettings holds the wire keys whose value is a JSON document in HCL (jsonencode(...)).
var jsonValuedAdvancedSettings = map[string]bool{
	"custom_headers":       true,
	"form_post_attributes": true,
	"jwt_claim_mapping":    true,
	"rdp_remote_apps":      true,
	"request_parameters":   true,
}

// unorderedJSONListAdvancedSettings holds the JSON-valued wire keys whose list order has no meaning, so the API may
// return their elements in another order.
var unorderedJSONListAdvancedSettings = map[string]bool{
	"custom_headers": true,
}

// cookieDomainKey is the advanced setting that holds a single domain or a JSON list of domains.
const cookieDomainKey = "cookie_domain"

// sessionStickyKey is the advanced setting whose "false" the backend stores as null.
const sessionStickyKey = "session_sticky"

// advancedSettingsKeys describes the JSON keys of eaa.AdvancedSettings.
type advancedSettingsKeys struct {
	// known holds every wire key.
	known map[string]bool
	// numeric holds the wire keys of eaa.NumericString fields.
	numeric map[string]bool
}

// advancedSettingsKeySet reads the keys from the eaa.AdvancedSettings struct tags once, so the provider follows the
// SDK automatically.
var advancedSettingsKeySet = sync.OnceValue(func() advancedSettingsKeys {
	keys := advancedSettingsKeys{known: map[string]bool{}, numeric: map[string]bool{}}
	numericType := reflect.TypeFor[eaa.NumericString]()
	settingsType := reflect.TypeFor[eaa.AdvancedSettings]()
	for i := range settingsType.NumField() {
		field := settingsType.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		keys.known[name] = true
		if field.Type == numericType || field.Type == reflect.PointerTo(numericType) {
			keys.numeric[name] = true
		}
	}
	return keys
})

// wireKey returns the eaa.AdvancedSettings JSON key of an HCL key.
func wireKey(key string) string {
	if wire, ok := advancedSettingsKeyAliases[key]; ok {
		return wire
	}
	return key
}

// aliasKey returns the documented HCL spelling of a wire key.
func aliasKey(wire string) string {
	for alias, w := range advancedSettingsKeyAliases {
		if w == wire {
			return alias
		}
	}
	return wire
}

// cookieDomainList reads a cookie_domain value, which is a single domain or a JSON list of domains. An empty value
// means no domain.
func cookieDomainList(value string) []string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var domains []string
		if err := json.Unmarshal([]byte(trimmed), &domains); err == nil {
			return domains
		}
	}
	return []string{value}
}

// jsonEqual reports whether two strings hold the same JSON document. Invalid JSON is never equal.
func jsonEqual(a, b string) bool {
	var va, vb any
	if json.Unmarshal([]byte(a), &va) != nil || json.Unmarshal([]byte(b), &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// jsonListEqualUnordered reports whether two strings hold JSON lists with the same elements, in any order. Invalid
// JSON or a value that isn't a list is never equal.
func jsonListEqualUnordered(a, b string) bool {
	var la, lb []any
	if json.Unmarshal([]byte(a), &la) != nil || json.Unmarshal([]byte(b), &lb) != nil || len(la) != len(lb) {
		return false
	}
	// Each element of a must match a distinct element of b, so duplicates count.
	matched := make([]bool, len(lb))
	for _, ea := range la {
		i := -1
		for j, eb := range lb {
			if !matched[j] && reflect.DeepEqual(ea, eb) {
				i = j
				break
			}
		}
		if i < 0 {
			return false
		}
		matched[i] = true
	}
	return true
}

// advancedSettingEqual reports whether two values of the same advanced setting mean the same thing: JSON-valued keys
// compare as parsed JSON (in any list order for unordered keys such as custom_headers), cookie_domain as a list of domains,
// session_sticky "" as "false", numeric keys as integers and the rest as strings.
func advancedSettingEqual(key, a, b string) bool {
	if a == b {
		return true
	}
	wire := wireKey(key)
	switch {
	case unorderedJSONListAdvancedSettings[wire]:
		return jsonListEqualUnordered(a, b)
	case jsonValuedAdvancedSettings[wire]:
		return jsonEqual(a, b)
	case wire == cookieDomainKey:
		return slices.Equal(cookieDomainList(a), cookieDomainList(b))
	case wire == sessionStickyKey:
		// The API is inconsistent: it accepts "false" but returns it as null (""), so both mean off.
		return (a == "" || a == "false") && (b == "" || b == "false")
	case advancedSettingsKeySet().numeric[wire]:
		na, errA := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
		nb, errB := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
		return errA == nil && errB == nil && na == nb
	}
	return false
}

// advancedSettingsType is the type of the advanced_settings attribute: a map of strings whose values are compared
// semantically.
type advancedSettingsType struct {
	basetypes.MapType
}

// newAdvancedSettingsType returns the advanced_settings type.
func newAdvancedSettingsType() advancedSettingsType {
	return advancedSettingsType{MapType: basetypes.MapType{ElemType: types.StringType}}
}

// Equal reports whether o is the advanced_settings type.
func (t advancedSettingsType) Equal(o attr.Type) bool {
	other, ok := o.(advancedSettingsType)
	if !ok {
		return false
	}
	return t.MapType.Equal(other.MapType)
}

// String returns a human-readable name of the type.
func (t advancedSettingsType) String() string {
	return "advancedSettingsType"
}

// ValueFromMap wraps a map value into an advanced_settings value.
func (t advancedSettingsType) ValueFromMap(_ context.Context, in basetypes.MapValue) (basetypes.MapValuable, diag.Diagnostics) {
	return advancedSettingsValue{MapValue: in}, nil
}

// ValueFromTerraform converts a Terraform value into an advanced_settings value.
func (t advancedSettingsType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.MapType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	mapValue, ok := attrValue.(basetypes.MapValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type of %T", attrValue)
	}
	return advancedSettingsValue{MapValue: mapValue}, nil
}

// ValueType returns the value type of the advanced_settings type.
func (t advancedSettingsType) ValueType(_ context.Context) attr.Value {
	return advancedSettingsValue{}
}

// advancedSettingsValue is the value of the advanced_settings attribute.
type advancedSettingsValue struct {
	basetypes.MapValue
}

// newAdvancedSettingsValue returns a known advanced_settings value holding settings.
func newAdvancedSettingsValue(settings map[string]string) advancedSettingsValue {
	elements := make(map[string]attr.Value, len(settings))
	for k, v := range settings {
		elements[k] = types.StringValue(v)
	}
	return advancedSettingsValue{MapValue: types.MapValueMust(types.StringType, elements)}
}

// newAdvancedSettingsNull returns a null advanced_settings value.
func newAdvancedSettingsNull() advancedSettingsValue {
	return advancedSettingsValue{MapValue: types.MapNull(types.StringType)}
}

// Equal reports whether o is an equal advanced_settings value.
func (v advancedSettingsValue) Equal(o attr.Value) bool {
	other, ok := o.(advancedSettingsValue)
	if !ok {
		return false
	}
	return v.MapValue.Equal(other.MapValue)
}

// Type returns the advanced_settings type.
func (v advancedSettingsValue) Type(_ context.Context) attr.Type {
	return newAdvancedSettingsType()
}

// MapSemanticEquals reports whether newValuable holds the same keys with equivalent values (see advancedSettingEqual).
func (v advancedSettingsValue) MapSemanticEquals(_ context.Context, newValuable basetypes.MapValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	newValue, ok := newValuable.(advancedSettingsValue)
	if !ok {
		diags.AddError("Semantic Equality Check Error",
			"An unexpected value type was received while performing semantic equality checks. "+
				"Please report this to the provider developers.\n\n"+
				"Expected Value Type: "+fmt.Sprintf("%T", v)+"\n"+
				"Got Value Type: "+fmt.Sprintf("%T", newValuable))
		return false, diags
	}

	oldElements, newElements := v.Elements(), newValue.Elements()
	if len(oldElements) != len(newElements) {
		return false, diags
	}
	for key, oldElement := range oldElements {
		newElement, ok := newElements[key]
		if !ok {
			return false, diags
		}
		oldString, okOld := oldElement.(types.String)
		newString, okNew := newElement.(types.String)
		if !okOld || !okNew || !tf.IsKnown(oldString) || !tf.IsKnown(newString) {
			return false, diags
		}
		if !advancedSettingEqual(key, oldString.ValueString(), newString.ValueString()) {
			return false, diags
		}
	}
	return true, diags
}

// knownElements returns the known elements of the map. It is empty when the map is null or unknown.
func (v advancedSettingsValue) knownElements() map[string]string {
	settings := map[string]string{}
	if !tf.IsKnown(v) {
		return settings
	}
	for key, element := range v.Elements() {
		if s, ok := element.(types.String); ok && tf.IsKnown(s) {
			settings[key] = s.ValueString()
		}
	}
	return settings
}

// isUnknown reports whether the value of the setting key is unknown: the map or the element is unknown.
func (v advancedSettingsValue) isUnknown(key string) bool {
	if v.IsUnknown() {
		return true
	}
	s, ok := v.Elements()[key].(types.String)
	return ok && s.IsUnknown()
}

// mayBeTrue reports whether the setting key is "true" or may become "true" once its value is known: the map or the
// element is unknown.
func (v advancedSettingsValue) mayBeTrue(key string) bool {
	if v.IsUnknown() {
		return true
	}
	if v.IsNull() {
		return false
	}
	s, ok := v.Elements()[key].(types.String)
	return ok && (s.IsUnknown() || s.ValueString() == "true")
}

// advancedSettingsGeneratedModel mirrors the server-generated advanced settings.
type advancedSettingsGeneratedModel struct {
	G2OKey        types.String `tfsdk:"g2o_key"`
	G2ONonce      types.String `tfsdk:"g2o_nonce"`
	EdgeCookieKey types.String `tfsdk:"edge_cookie_key"`
	SLAObjectURL  types.String `tfsdk:"sla_object_url"`
}

func (advancedSettingsGeneratedModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"g2o_key":         types.StringType,
		"g2o_nonce":       types.StringType,
		"edge_cookie_key": types.StringType,
		"sla_object_url":  types.StringType,
	}
}

// advancedSettingsGeneratedValue returns the advanced_settings_generated object of the given settings.
func advancedSettingsGeneratedValue(ctx context.Context, s eaa.AdvancedSettings) (types.Object, diag.Diagnostics) {
	return types.ObjectValueFrom(ctx, advancedSettingsGeneratedModel{}.attrTypes(), advancedSettingsGeneratedModel{
		G2OKey:        stringOrNull(s.G2OKey),
		G2ONonce:      stringOrNull(s.G2ONonce),
		EdgeCookieKey: stringOrNull(s.EdgeCookieKey),
		SLAObjectURL:  stringOrNull(s.SLAObjectURL),
	})
}

// authProtocol is the authentication protocol the configuration selects.
type authProtocol int

const (
	authNone authProtocol = iota
	authSAML
	authOIDC
	authWSFed
)

// appAuthWire returns the app_auth value the PUT sends: "none" when SAML or WS-Federation is selected,
// "oidc" when OpenID Connect is, otherwise the configured value.
func appAuthWire(value string, protocol authProtocol) string {
	switch protocol {
	case authSAML, authWSFed:
		return "none"
	case authOIDC:
		return "oidc"
	}
	return value
}

// healthCheckTypes are the health_check_type names, indexed by the id the API stores.
var healthCheckTypes = []string{"Default", "HTTP", "HTTPS", "TLS", "SSLv3", "TCP", "None"}

// healthCheckWire returns the id the API stores for a health_check_type name; a number passes through.
func healthCheckWire(value string) (string, error) {
	if id := slices.Index(healthCheckTypes, value); id >= 0 {
		return strconv.Itoa(id), nil
	}
	if _, err := strconv.Atoi(value); err == nil {
		return value, nil
	}
	return "", fmt.Errorf("unknown health check type %q; use one of %s, or its number", value, strings.Join(healthCheckTypes, ", "))
}

// healthCheckName returns the name of a health_check_type id, or the value itself when it has no name.
func healthCheckName(value string) string {
	if id, err := strconv.Atoi(value); err == nil && id >= 0 && id < len(healthCheckTypes) {
		return healthCheckTypes[id]
	}
	return value
}

// advancedSettingRaw returns the JSON value the API gets for one advanced_settings key.
func advancedSettingRaw(key, value string, protocol authProtocol) (json.RawMessage, error) {
	wire := wireKey(key)
	switch {
	case jsonValuedAdvancedSettings[wire]:
		if !json.Valid([]byte(value)) {
			return nil, errors.New("the value must be a JSON document; use jsonencode(...)")
		}
		return json.RawMessage(value), nil
	case wire == cookieDomainKey && strings.HasPrefix(strings.TrimSpace(value), "["):
		if !json.Valid([]byte(value)) {
			return nil, errors.New("the value must be a domain or a JSON list of domains")
		}
		return json.RawMessage(value), nil
	case wire == "health_check_type":
		id, err := healthCheckWire(value)
		if err != nil {
			return nil, err
		}
		return json.Marshal(id)
	case wire == "app_auth":
		return json.Marshal(appAuthWire(value, protocol))
	}
	return json.Marshal(value)
}

// overlayAdvancedSettings returns base with the configured settings applied. base must be the settings
// GetApplication returned: the PUT replaces all settings, so every key the configuration doesn't own keeps its
// current value. One marshal and one unmarshal do the conversion; eaa.AdvancedSettings decodes each value.
func overlayAdvancedSettings(base eaa.AdvancedSettings, settings map[string]string, protocol authProtocol) (eaa.AdvancedSettings, error) {
	if len(settings) == 0 {
		return base, nil
	}

	encoded, err := json.Marshal(base)
	if err != nil {
		return base, err
	}
	merged := map[string]json.RawMessage{}
	if err := json.Unmarshal(encoded, &merged); err != nil {
		return base, err
	}
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		raw, err := advancedSettingRaw(key, settings[key], protocol)
		if err != nil {
			return base, fmt.Errorf("advanced setting %q: %w", key, err)
		}
		merged[wireKey(key)] = raw
	}

	if encoded, err = json.Marshal(merged); err != nil {
		return base, err
	}
	var result eaa.AdvancedSettings
	if err := json.Unmarshal(encoded, &result); err != nil {
		return base, fmt.Errorf("advanced settings: %w", err)
	}
	return result, nil
}

// advancedSettingError is a problem with one advanced_settings key.
type advancedSettingError struct {
	key string
	err error
}

// validateAdvancedSettings checks the advanced_settings keys and values: every key must be an
// eaa.AdvancedSettings key or one of its aliases, an alias and its wire key can't both be set, and every value must
// decode into its field. Problems are returned in key order.
func validateAdvancedSettings(settings map[string]string) []advancedSettingError {
	var problems []advancedSettingError
	known := advancedSettingsKeySet().known
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		wire := wireKey(key)
		if !known[wire] {
			problems = append(problems, advancedSettingError{key, fmt.Errorf("unknown advanced setting %q", key)})
			continue
		}
		if _, both := settings[wire]; both && wire != key {
			problems = append(problems, advancedSettingError{key,
				fmt.Errorf("%q and %q set the same advanced setting; set only one of them", key, wire)})
			continue
		}
		raw, err := advancedSettingRaw(key, settings[key], authNone)
		if err == nil {
			err = decodeAdvancedSetting(wire, raw)
		}
		if err != nil {
			problems = append(problems, advancedSettingError{key, err})
		}
	}
	return problems
}

// decodeAdvancedSetting decodes one wire key and value into eaa.AdvancedSettings.
func decodeAdvancedSetting(wire string, raw json.RawMessage) error {
	encoded, err := json.Marshal(map[string]json.RawMessage{wire: raw})
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, &eaa.AdvancedSettings{})
}

// advancedSettingString returns the HCL value of one API setting: strings as they are, lists and objects as
// compact JSON, and a missing or null value as "". cookie_domain is its only domain, or a JSON list when there are
// several.
func advancedSettingString(wire string, raw json.RawMessage) string {
	if wire == cookieDomainKey {
		var domains []string
		if err := json.Unmarshal(raw, &domains); err != nil || len(domains) == 0 {
			return ""
		}
		if len(domains) == 1 {
			return domains[0]
		}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		return s
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, trimmed); err == nil {
		return compact.String()
	}
	return string(trimmed)
}

// extractAdvancedSettings returns the advanced_settings of the API settings. owned holds the keys the
// configuration manages, in their configured spelling, with their configured values. When importing, every key with
// a value is read instead, under its documented alias. A health_check_type or app_auth whose API value is what the
// configured value translates to keeps the configured spelling; protocol is the protocol the API flags select.
func extractAdvancedSettings(api eaa.AdvancedSettings, owned map[string]string, importing bool, protocol authProtocol) (map[string]string, error) {
	encoded, err := json.Marshal(api)
	if err != nil {
		return nil, err
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(encoded, &raw); err != nil {
		return nil, err
	}

	if importing {
		owned = map[string]string{}
		for wire, value := range raw {
			if s := advancedSettingString(wire, value); s != "" && s != "[]" && s != "{}" {
				owned[aliasKey(wire)] = ""
			}
		}
	}

	settings := make(map[string]string, len(owned))
	for key, configured := range owned {
		wire := wireKey(key)
		value := advancedSettingString(wire, raw[wire])
		switch wire {
		case "health_check_type":
			if id, err := healthCheckWire(configured); err == nil && id == value && !importing {
				value = configured
			} else {
				value = healthCheckName(value)
			}
		case "app_auth":
			if !importing && appAuthWire(configured, protocol) == value {
				value = configured
			}
		}
		settings[key] = value
	}
	return settings, nil
}

// updateApplicationSettings sends the PUT. When edge authentication is switched on, a PUT with it off goes first:
// the API rejects it until a PUT has generated the edge cookie key. When G2O is switched on, it's enabled after that
// and its key and nonce go in a final PUT. current is the settings before this apply. It returns the last PUT body
// with the server-generated settings.
func updateApplicationSettings(ctx context.Context, client eaa.EAA, appUUID string, body eaa.UpdateApplicationBody, current eaa.AdvancedSettings) (eaa.UpdateApplicationBody, diag.Diagnostics) {
	var diags diag.Diagnostics
	put := func(b eaa.UpdateApplicationBody) bool {
		var ok bool
		body, ok = putApplication(ctx, client, appUUID, body, b, &diags)
		return ok
	}

	if body.AdvancedSettings.EdgeAuthenticationEnabled == "true" && current.EdgeAuthenticationEnabled != "true" {
		edgeAuthOff := body
		edgeAuthOff.AdvancedSettings.EdgeAuthenticationEnabled = "false"
		if !put(edgeAuthOff) {
			return body, diags
		}
	}
	if !put(body) {
		return body, diags
	}

	if body.AdvancedSettings.G2OEnabled == "true" && current.G2OEnabled != "true" {
		g2o, err := client.UpdateG2O(ctx, eaa.UpdateG2ORequest{AppUUIDURL: appUUID})
		if err != nil {
			diags.AddError("Failed to Enable G2O", fmt.Sprintf("application %s: %s", appUUID, err))
			return body, diags
		}
		body.AdvancedSettings.G2OKey = ptr.To(g2o.G2OKey)
		body.AdvancedSettings.G2ONonce = ptr.To(g2o.G2ONonce)
		put(body)
	}
	return body, diags
}

// putApplication sends sent and returns next with the server-generated advanced settings of the PUT response
// applied. The backend generates them while it handles a PUT (a host change regenerates sla_object_url and, when it's
// empty, edge_cookie_key), so a later PUT sends them back instead of the values of the GET before this apply.
func putApplication(ctx context.Context, client eaa.EAA, appUUID string, next, sent eaa.UpdateApplicationBody, diags *diag.Diagnostics) (eaa.UpdateApplicationBody, bool) {
	resp, err := client.UpdateApplication(ctx, eaa.UpdateApplicationRequest{UUIDURL: appUUID, Body: sent})
	if err != nil {
		diags.AddError("Failed to Update Application", fmt.Sprintf("application %s: %s", appUUID, err))
		return next, false
	}
	generated := []struct{ dst, src **string }{
		{&next.AdvancedSettings.G2OKey, &resp.AdvancedSettings.G2OKey},
		{&next.AdvancedSettings.G2ONonce, &resp.AdvancedSettings.G2ONonce},
		{&next.AdvancedSettings.EdgeCookieKey, &resp.AdvancedSettings.EdgeCookieKey},
		{&next.AdvancedSettings.SLAObjectURL, &resp.AdvancedSettings.SLAObjectURL},
	}
	for _, g := range generated {
		if *g.src != nil {
			*g.dst = *g.src
		}
	}
	return next, true
}
