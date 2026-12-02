package appsec

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/framework/modifiers"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf/validators"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &behavioralDDoSActionResource{}
	_ resource.ResourceWithConfigure   = &behavioralDDoSActionResource{}
	_ resource.ResourceWithImportState = &behavioralDDoSActionResource{}
)

type behavioralDDoSActionResource struct {
	meta.Resource
}

type behavioralDDoSActionResourceModel struct {
	ConfigID                types.Int64  `tfsdk:"config_id"`
	SecurityPolicyID        types.String `tfsdk:"security_policy_id"`
	BehavioralDDoSProfileID types.Int64  `tfsdk:"behavioral_ddos_profile_id"`
	Action                  types.String `tfsdk:"action"`
	ProfileName             types.String `tfsdk:"profile_name"`
	Sensitivity             types.String `tfsdk:"sensitivity"`
	HostnameCount           types.Int64  `tfsdk:"hostname_count"`
}

// NewBehavioralDDoSActionResource returns a new BehavioralDDoS action resource.
func NewBehavioralDDoSActionResource() resource.Resource { return &behavioralDDoSActionResource{} }

func (r *behavioralDDoSActionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_action"
}

func (r *behavioralDDoSActionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS Action resource.",
		Attributes: map[string]schema.Attribute{
			"config_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the security configuration.",
				PlanModifiers: []planmodifier.Int64{
					modifiers.PreventInt64Update(),
				},
			},
			"security_policy_id": schema.StringAttribute{
				Required:    true,
				Description: "Unique identifier of the security policy.",
				Validators: []validator.String{
					validators.NotEmptyString(),
				},
				PlanModifiers: []planmodifier.String{
					modifiers.PreventStringUpdate(),
				},
			},
			"behavioral_ddos_profile_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the Behavioral DDoS profile.",
				PlanModifiers: []planmodifier.Int64{
					modifiers.PreventInt64Update(),
				},
			},
			"action": schema.StringAttribute{
				Required:    true,
				Description: "Action to apply when the Behavioral DDoS profile is triggered (alert, deny, none).",
				Validators: []validator.String{
					stringvalidator.OneOf("alert", "deny", "none"),
				},
			},
			"profile_name": schema.StringAttribute{
				Computed:    true,
				Description: "Name of the Behavioral DDoS profile.",
			},
			"sensitivity": schema.StringAttribute{
				Computed:    true,
				Description: "Sensitivity level of the Behavioral DDoS profile (CONSERVATIVE, MODERATE, STRICT).",
			},
			"hostname_count": schema.Int64Attribute{
				Computed:    true,
				Description: "Number of hostnames the Behavioral DDoS profile applies to.",
			},
		},
	}
}

func (r *behavioralDDoSActionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "creating behavioral DDoS action")

	var data behavioralDDoSActionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := data.ConfigID.ValueInt64()
	version, err := getModifiableConfigVersion(ctx, configID, "behavioralDDoSAction", r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	client := r.Client.GetAPPSEC()
	putResp, err := client.UpdateBehavioralDDoSAction(ctx, appsec.UpdateBehavioralDDoSActionRequest{
		ConfigID:  configID,
		Version:   version,
		PolicyID:  data.SecurityPolicyID.ValueString(),
		ProfileID: data.BehavioralDDoSProfileID.ValueInt64(),
		Body:      appsec.UpdateBehavioralDDoSActionBody{Action: data.Action.ValueString()},
	})
	if err != nil {
		resp.Diagnostics.AddError("creating behavioral DDoS action", err.Error())
		return
	}

	if putResp == nil {
		resp.Diagnostics.AddError("creating behavioral DDoS action", "received empty response from API")
		return
	}
	data.Action = types.StringValue(putResp.Action)
	data.ProfileName = types.StringValue(putResp.Name)
	data.Sensitivity = types.StringValue(putResp.Sensitivity)
	data.HostnameCount = types.Int64Value(putResp.HostnameCount)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *behavioralDDoSActionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS action")

	var data behavioralDDoSActionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := data.ConfigID.ValueInt64()
	version, err := getLatestConfigVersion(ctx, configID, r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	client := r.Client.GetAPPSEC()
	profileID := data.BehavioralDDoSProfileID.ValueInt64()

	actionResp, err := client.GetBehavioralDDoSAction(ctx, appsec.GetBehavioralDDoSActionRequest{
		ConfigID:  configID,
		Version:   version,
		PolicyID:  data.SecurityPolicyID.ValueString(),
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS action", err.Error())
		return
	}

	if actionResp == nil {
		tflog.Warn(ctx, "behavioral DDoS action not found, removing from state", map[string]any{
			"config_id":                  data.ConfigID.ValueInt64(),
			"security_policy_id":         data.SecurityPolicyID.ValueString(),
			"behavioral_ddos_profile_id": data.BehavioralDDoSProfileID.ValueInt64(),
		})
		resp.State.RemoveResource(ctx)
		return
	}

	data.Action = types.StringValue(actionResp.Action)

	profileResp, err := client.GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile", err.Error())
		return
	}
	if profileResp == nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile", "profile not found")
		return
	}

	data.ProfileName = types.StringValue(profileResp.Name)
	data.Sensitivity = types.StringValue(profileResp.Sensitivity)
	data.HostnameCount = types.Int64Value(int64(len(profileResp.Hostnames)))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *behavioralDDoSActionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "updating behavioral DDoS action")

	var data behavioralDDoSActionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := data.ConfigID.ValueInt64()
	version, err := getModifiableConfigVersion(ctx, configID, "behavioralDDoSAction", r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	client := r.Client.GetAPPSEC()
	putResp, err := client.UpdateBehavioralDDoSAction(ctx, appsec.UpdateBehavioralDDoSActionRequest{
		ConfigID:  configID,
		Version:   version,
		PolicyID:  data.SecurityPolicyID.ValueString(),
		ProfileID: data.BehavioralDDoSProfileID.ValueInt64(),
		Body:      appsec.UpdateBehavioralDDoSActionBody{Action: data.Action.ValueString()},
	})
	if err != nil {
		resp.Diagnostics.AddError("updating behavioral DDoS action", err.Error())
		return
	}

	if putResp == nil {
		resp.Diagnostics.AddError("updating behavioral DDoS action", "received empty response from API")
		return
	}
	data.Action = types.StringValue(putResp.Action)
	data.ProfileName = types.StringValue(putResp.Name)
	data.Sensitivity = types.StringValue(putResp.Sensitivity)
	data.HostnameCount = types.Int64Value(putResp.HostnameCount)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *behavioralDDoSActionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "deleting behavioral DDoS action")

	var data behavioralDDoSActionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := data.ConfigID.ValueInt64()
	version, err := getModifiableConfigVersion(ctx, configID, "behavioralDDoSAction", r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	_, err = r.Client.GetAPPSEC().UpdateBehavioralDDoSAction(ctx, appsec.UpdateBehavioralDDoSActionRequest{
		ConfigID:  configID,
		Version:   version,
		PolicyID:  data.SecurityPolicyID.ValueString(),
		ProfileID: data.BehavioralDDoSProfileID.ValueInt64(),
		Body:      appsec.UpdateBehavioralDDoSActionBody{Action: "none"},
	})
	if err != nil {
		resp.Diagnostics.AddError("deleting behavioral DDoS action", err.Error())
	}
}

func (r *behavioralDDoSActionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "importing behavioral DDoS action")

	parts := strings.Split(req.ID, ":")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			fmt.Sprintf("invalid import ID %q: should be 'CONFIG_ID:SECURITY_POLICY_ID:BEHAVIORAL_DDOS_PROFILE_ID'", req.ID),
			"",
		)
		return
	}

	configID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("invalid configuration id '%v'", parts[0]), "")
		return
	}

	securityPolicyID := parts[1]
	if securityPolicyID == "" {
		resp.Diagnostics.AddError(fmt.Sprintf("invalid security policy id '%v'", parts[1]), "")
		return
	}

	profileID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("invalid behavioral DDoS profile id '%v'", parts[2]), "")
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("config_id"), configID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("security_policy_id"), securityPolicyID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("behavioral_ddos_profile_id"), profileID)...)
}
