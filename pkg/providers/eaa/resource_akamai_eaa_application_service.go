package eaa

import (
	"context"
	"fmt"
	"slices"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	serviceModel struct {
		ServiceType types.String `tfsdk:"service_type"`
		Status      types.String `tfsdk:"status"`
		AccessRules types.List   `tfsdk:"access_rule"`
	}

	accessRuleModel struct {
		Name   types.String `tfsdk:"name"`
		Status types.String `tfsdk:"status"`
		Rules  types.List   `tfsdk:"rule"`
	}

	ruleModel struct {
		Operator types.String `tfsdk:"operator"`
		Type     types.String `tfsdk:"type"`
		Value    types.String `tfsdk:"value"`
	}
)

func (serviceModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"service_type": types.StringType,
		"status":       types.StringType,
		"access_rule":  types.ListType{ElemType: types.ObjectType{AttrTypes: accessRuleModel{}.attrTypes()}},
	}
}

func (accessRuleModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":   types.StringType,
		"status": types.StringType,
		"rule":   types.ListType{ElemType: types.ObjectType{AttrTypes: ruleModel{}.attrTypes()}},
	}
}

func (ruleModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"operator": types.StringType, "type": types.StringType, "value": types.StringType}
}

// findAccessService returns the access control service of the application.
func findAccessService(ctx context.Context, client eaa.EAA, appUUID, contractID string) (eaa.AppService, error) {
	objects, err := listAll(func(offset int64) ([]eaa.GetACLServiceObject, eaa.PaginationMeta, error) {
		resp, err := client.GetACLService(ctx, eaa.GetACLServiceRequest{AppUUIDURL: appUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Objects, resp.Meta, nil
	})
	if err != nil {
		return eaa.AppService{}, err
	}
	for _, object := range objects {
		if object.Service.ServiceType == eaa.ServiceTypeAccessCtrlInt {
			return object.Service, nil
		}
	}
	return eaa.AppService{}, fmt.Errorf("application %s has no access control service", appUUID)
}

// listAccessRules returns the access control rules of the service.
func listAccessRules(ctx context.Context, client eaa.EAA, serviceUUID, contractID string) ([]eaa.AccessRule, error) {
	return listAll(func(offset int64) ([]eaa.AccessRule, eaa.PaginationMeta, error) {
		resp, err := client.ListAccessControlRules(ctx, eaa.ListAccessControlRulesRequest{
			ServiceUUIDURL: serviceUUID, ContractID: contractID, Limit: maxPageSize, Offset: offset,
		})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.ACLRules, resp.Meta, nil
	})
}

// serviceStatusOn reports whether a service status reported by the API means on. The services endpoint reports the
// nested service's status as "on"/"off"; "enabled" is accepted too, as the SDK allows it.
func serviceStatusOn(status string) bool {
	return status == eaa.RuleOn || status == "enabled"
}

// statusID returns the id the API uses for an on/off status.
func statusID(status string) int64 {
	if status == eaa.RuleOn {
		return 1
	}
	return 0
}

// statusName returns the on/off status of an API status id.
func statusName(id int64) string {
	if id == 1 {
		return eaa.RuleOn
	}
	return eaa.RuleOff
}

// accessRuleBody returns the body the API gets for an access rule.
func accessRuleBody(ctx context.Context, rule accessRuleModel) (eaa.RuleBody, diag.Diagnostics) {
	conditions, diags := elementsOf[ruleModel](ctx, rule.Rules)
	settings := make([]eaa.ACLSetting, 0, len(conditions))
	for _, c := range conditions {
		settings = append(settings, eaa.ACLSetting{Operator: c.Operator.ValueString(), Type: c.Type.ValueString(), Value: c.Value.ValueString()})
	}
	return eaa.RuleBody{
		Name:        rule.Name.ValueString(),
		Status:      statusID(rule.Status.ValueString()),
		Action:      1,
		RuleType:    1,
		MergeGlobal: true,
		Settings:    settings,
	}, diags
}

// reconcileService applies the configured status and access rules to the access control service. Rules are
// matched by name. Without a service block the server's service and rules are left alone.
func reconcileService(ctx context.Context, client eaa.EAA, plan applicationResourceModel, state *applicationResourceModel) diag.Diagnostics {
	services, diags := elementsOf[serviceModel](ctx, plan.Service)
	if diags.HasError() || len(services) == 0 || (state != nil && plan.Service.Equal(state.Service)) {
		return diags
	}
	appUUID, contractID := plan.UUIDURL.ValueString(), plan.ContractID.ValueString()
	configured := services[0]

	service, err := findAccessService(ctx, client, appUUID, contractID)
	if err != nil {
		diags.AddError("Failed to Read Access Control Service", err.Error())
		return diags
	}
	if serviceStatusOn(service.Status) != (configured.Status.ValueString() == eaa.RuleOn) {
		// The services endpoint takes the status as "on" or "off"; sending the current name keeps it.
		if _, err := client.ModifyRule(ctx, eaa.ModifyRuleRequest{
			ServiceUUIDURL: service.UUIDURL,
			ContractID:     contractID,
			Body:           eaa.ServiceBody{Name: service.Name, Status: configured.Status.ValueString()},
		}); err != nil {
			diags.AddError("Failed to Update Access Control Service", fmt.Sprintf("application %s: %s", appUUID, err))
			return diags
		}
	}

	rules, d := elementsOf[accessRuleModel](ctx, configured.AccessRules)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	var current []eaa.AccessRule
	if state != nil {
		if current, err = listAccessRules(ctx, client, service.UUIDURL, contractID); err != nil {
			diags.AddError("Failed to Read Access Rules", fmt.Sprintf("application %s: %s", appUUID, err))
			return diags
		}
	}

	kept := map[string]bool{}
	for _, rule := range rules {
		body, d := accessRuleBody(ctx, rule)
		diags.Append(d...)
		if diags.HasError() {
			return diags
		}
		kept[body.Name] = true
		i := slices.IndexFunc(current, func(r eaa.AccessRule) bool { return r.Name == body.Name })
		switch {
		case i < 0:
			_, err = client.CreateAccessRule(ctx, eaa.CreateAccessRuleRequest{ServiceUUIDURL: service.UUIDURL, ContractID: contractID, Body: body})
		case current[i].Status != body.Status || !slices.Equal(current[i].Settings, body.Settings):
			_, err = client.ModifyAccessRule(ctx, eaa.ModifyAccessRuleRequest{
				ServiceUUIDURL: service.UUIDURL, RuleUUIDURL: current[i].UUIDURL, ContractID: contractID, Body: body,
			})
		}
		if err != nil {
			diags.AddError("Failed to Update Access Rule", fmt.Sprintf("rule %q of application %s: %s", body.Name, appUUID, err))
			return diags
		}
	}
	for _, rule := range current {
		if kept[rule.Name] {
			continue
		}
		if err := client.DeleteAccessRule(ctx, eaa.DeleteAccessRuleRequest{
			ServiceUUIDURL: service.UUIDURL, RuleUUIDURL: rule.UUIDURL, ContractID: contractID,
		}); err != nil {
			diags.AddError("Failed to Delete Access Rule", fmt.Sprintf("rule %q of application %s: %s", rule.Name, appUUID, err))
			return diags
		}
	}
	return diags
}

// readService reads the access control service and its rules when the prior has the block, or on import, where
// a service that is off and has no rules isn't imported. Rules and their conditions keep the prior order.
// The status comes from the nested service's status, which is what ModifyRule changes; the status of the services
// list object is that of the application-service link.
func readService(ctx context.Context, client eaa.EAA, appUUID, contractID string, prior types.List, importing bool) (types.List, diag.Diagnostics) {
	empty := func() (types.List, diag.Diagnostics) {
		return listOf(ctx, serviceModel{}.attrTypes(), []serviceModel{})
	}
	priorServices, diags := elementsOf[serviceModel](ctx, prior)
	if !importing && len(priorServices) == 0 {
		return empty()
	}

	service, err := findAccessService(ctx, client, appUUID, contractID)
	if err != nil {
		diags.AddError("Failed to Read Access Control Service", err.Error())
		return prior, diags
	}
	rules, err := listAccessRules(ctx, client, service.UUIDURL, contractID)
	if err != nil {
		diags.AddError("Failed to Read Access Rules", fmt.Sprintf("application %s: %s", appUUID, err))
		return prior, diags
	}
	if importing && !serviceStatusOn(service.Status) && len(rules) == 0 {
		return empty()
	}

	var priorRules []accessRuleModel
	if len(priorServices) > 0 {
		var d diag.Diagnostics
		priorRules, d = elementsOf[accessRuleModel](ctx, priorServices[0].AccessRules)
		diags.Append(d...)
	}
	priorNames := make([]string, 0, len(priorRules))
	for _, r := range priorRules {
		priorNames = append(priorNames, r.Name.ValueString())
	}

	settingKey := func(operator, typ, value string) string { return typ + "|" + operator + "|" + value }
	ruleModels := make([]accessRuleModel, 0, len(rules))
	for _, rule := range orderLike(rules, priorNames, func(r eaa.AccessRule) string { return r.Name }) {
		var priorKeys []string
		if i := slices.IndexFunc(priorRules, func(p accessRuleModel) bool { return p.Name.ValueString() == rule.Name }); i >= 0 {
			conditions, d := elementsOf[ruleModel](ctx, priorRules[i].Rules)
			diags.Append(d...)
			for _, c := range conditions {
				priorKeys = append(priorKeys, settingKey(c.Operator.ValueString(), c.Type.ValueString(), c.Value.ValueString()))
			}
		}
		conditions := make([]ruleModel, 0, len(rule.Settings))
		for _, s := range orderLike(rule.Settings, priorKeys, func(s eaa.ACLSetting) string { return settingKey(s.Operator, s.Type, s.Value) }) {
			conditions = append(conditions, ruleModel{Operator: types.StringValue(s.Operator), Type: types.StringValue(s.Type), Value: types.StringValue(s.Value)})
		}
		conditionList, d := listOf(ctx, ruleModel{}.attrTypes(), conditions)
		diags.Append(d...)
		ruleModels = append(ruleModels, accessRuleModel{Name: types.StringValue(rule.Name), Status: types.StringValue(statusName(rule.Status)), Rules: conditionList})
	}
	ruleList, d := listOf(ctx, accessRuleModel{}.attrTypes(), ruleModels)
	diags.Append(d...)

	status := eaa.RuleOff
	if serviceStatusOn(service.Status) {
		status = eaa.RuleOn
	}
	list, d := listOf(ctx, serviceModel{}.attrTypes(), []serviceModel{{ServiceType: types.StringValue("access"), Status: types.StringValue(status), AccessRules: ruleList}})
	diags.Append(d...)
	return list, diags
}
