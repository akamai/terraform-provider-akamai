package appsec

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/framework/modifiers"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &behavioralDDoSProfileResource{}
	_ resource.ResourceWithConfigure   = &behavioralDDoSProfileResource{}
	_ resource.ResourceWithImportState = &behavioralDDoSProfileResource{}
)

type behavioralDDoSProfileResource struct {
	meta.Resource
}

type behavioralDDoSProfileResourceModel struct {
	ConfigID                types.Int64  `tfsdk:"config_id"`
	BehavioralDDoSProfileID types.Int64  `tfsdk:"behavioral_ddos_profile_id"`
	Name                    types.String `tfsdk:"name"`
	Description             types.String `tfsdk:"description"`
	Sensitivity             types.String `tfsdk:"sensitivity"`
	Hostnames               types.List   `tfsdk:"hostnames"`
	BypassConditions        types.List   `tfsdk:"bypass_conditions"`
	Exceptions              types.List   `tfsdk:"exceptions"`
	SensitivityOverrides    types.List   `tfsdk:"sensitivity_overrides"`
	Suspend                 types.Object `tfsdk:"suspend"`
	Used                    types.Bool   `tfsdk:"used"`
	CreateDate              types.String `tfsdk:"create_date"`
	CreatedBy               types.String `tfsdk:"created_by"`
	UpdateDate              types.String `tfsdk:"update_date"`
	UpdatedBy               types.String `tfsdk:"updated_by"`
}

const behavioralDDoSProfileResourceName = "behavioralDDoSProfile"

// NewBehavioralDDoSProfileResource returns a new BehavioralDDoS profile resource.
func NewBehavioralDDoSProfileResource() resource.Resource { return &behavioralDDoSProfileResource{} }

func (r *behavioralDDoSProfileResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_profile"
}

func (r *behavioralDDoSProfileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS Profile resource.",
		Attributes: map[string]schema.Attribute{
			"config_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the security configuration.",
				PlanModifiers: []planmodifier.Int64{
					modifiers.PreventInt64Update(),
				},
			},
			"behavioral_ddos_profile_id": schema.Int64Attribute{
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Description: "Unique identifier of the Behavioral DDoS profile.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the Behavioral DDoS profile.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the Behavioral DDoS profile.",
			},
			"sensitivity": schema.StringAttribute{
				Required:    true,
				Description: "Sensitivity level of the Behavioral DDoS profile (CONSERVATIVE, MODERATE, STRICT).",
				Validators: []validator.String{
					stringvalidator.OneOf("CONSERVATIVE", "MODERATE", "STRICT"),
				},
			},
			"hostnames": schema.ListAttribute{
				ElementType: types.StringType,
				Required:    true,
				Description: "List of hostnames the Behavioral DDoS profile applies to.",
			},
			"bypass_conditions": schema.ListNestedAttribute{
				Optional:    true,
				Description: "List of bypass conditions for the Behavioral DDoS profile.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Required:    true,
							Description: "Type of condition (e.g., RequestHeaderCondition, NetworkListCondition).",
						},
						"names": schema.ListAttribute{
							ElementType: types.StringType,
							Optional:    true,
							Description: "List of names to match (e.g., header names).",
						},
						"name_wildcard": schema.BoolAttribute{
							Optional:    true,
							Description: "Whether to use wildcard matching for names.",
						},
						"values": schema.ListAttribute{
							ElementType: types.StringType,
							Optional:    true,
							Description: "List of values to match.",
						},
						"value_case_sensitive": schema.BoolAttribute{
							Optional:    true,
							Description: "Whether value matching is case sensitive.",
						},
						"value_wildcard": schema.BoolAttribute{
							Optional:    true,
							Description: "Whether to use wildcard matching for values.",
						},
						"check_ips": schema.StringAttribute{
							Optional:    true,
							Description: "Which IP to check for NetworkListCondition (e.g., connecting, xff).",
						},
						"positive_match": schema.BoolAttribute{
							Optional:    true,
							Description: "Whether this is a positive match (true) or negative match (false).",
						},
						"index": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Description: "Position of this condition in the list.",
						},
					},
				},
			},
			"exceptions": schema.ListNestedAttribute{
				Optional:    true,
				Description: "List of host/path exceptions that bypass the Behavioral DDoS profile.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"hosts": schema.ListAttribute{
							ElementType: types.StringType,
							Optional:    true,
							Description: "List of hostnames to exclude.",
						},
						"paths": schema.ListAttribute{
							ElementType: types.StringType,
							Optional:    true,
							Description: "List of paths to exclude.",
						},
					},
				},
			},
			"sensitivity_overrides": schema.ListNestedAttribute{
				Optional:    true,
				Description: "List of per-host sensitivity overrides.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"host": schema.StringAttribute{
							Required:    true,
							Description: "Hostname for the sensitivity override.",
						},
						"path": schema.StringAttribute{
							Optional:    true,
							Description: "Path for the sensitivity override.",
						},
						"sensitivity": schema.StringAttribute{
							Required:    true,
							Description: "Sensitivity level override (CONSERVATIVE, MODERATE, STRICT).",
							Validators: []validator.String{
								stringvalidator.OneOf("CONSERVATIVE", "MODERATE", "STRICT"),
							},
						},
					},
				},
			},
			"suspend": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "Scheduled suspension window for the Behavioral DDoS profile.",
				Attributes: map[string]schema.Attribute{
					"hostnames": schema.ListAttribute{
						ElementType: types.StringType,
						Required:    true,
						Description: "List of hostnames to suspend.",
					},
					"from_date": schema.StringAttribute{
						Required:    true,
						Description: "Start of the suspension window (ISO-8601 string, e.g. 2026-09-07T01:01:15Z).",
					},
					"to_date": schema.StringAttribute{
						Required:    true,
						Description: "End of the suspension window (ISO-8601 string, e.g. 2026-10-21T01:01:15Z).",
					},
				},
			},
			"used": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the profile is currently in use by a security policy.",
			},
			"create_date": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "Timestamp when the profile was created.",
			},
			"created_by": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "User who created the profile.",
			},
			"update_date": schema.StringAttribute{
				Computed:    true,
				Description: "Timestamp when the profile was last updated.",
			},
			"updated_by": schema.StringAttribute{
				Computed:    true,
				Description: "User who last updated the profile.",
			},
		},
	}
}

func (r *behavioralDDoSProfileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "creating behavioral DDoS profile")

	var plan behavioralDDoSProfileResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := plan.ConfigID.ValueInt64()
	version, err := getModifiableConfigVersion(ctx, configID, behavioralDDoSProfileResourceName, r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	profileDetails, buildDiags := buildBehavioralDDoSProfileDetails(ctx, &plan)
	resp.Diagnostics.Append(buildDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := r.Client.GetAPPSEC()
	out, err := client.CreateBehavioralDDoSProfile(ctx, appsec.CreateBehavioralDDoSProfileRequest{
		ConfigID: configID,
		Version:  version,
		Body:     profileDetails,
	})
	if err != nil {
		resp.Diagnostics.AddError("creating behavioral DDoS profile", err.Error())
		return
	}

	fullResponse, err := client.GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: out.ProfileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile after creation", err.Error())
		return
	}

	apiModel, modelDiags := createBehavioralDDoSProfileModel(ctx, configID, fullResponse)
	resp.Diagnostics.Append(modelDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state := plan
	state.BehavioralDDoSProfileID = types.Int64Value(out.ProfileID)
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		state.Description = plan.Description
	} else {
		state.Description = apiModel.Description
	}
	state.Hostnames = plan.Hostnames
	if !plan.BypassConditions.IsNull() && !plan.BypassConditions.IsUnknown() {
		state.BypassConditions = plan.BypassConditions
	} else {
		state.BypassConditions = apiModel.BypassConditions
	}
	if !plan.Exceptions.IsNull() && !plan.Exceptions.IsUnknown() {
		state.Exceptions = plan.Exceptions
	} else {
		state.Exceptions = apiModel.Exceptions
	}
	if !plan.SensitivityOverrides.IsNull() && !plan.SensitivityOverrides.IsUnknown() {
		state.SensitivityOverrides = plan.SensitivityOverrides
	} else {
		state.SensitivityOverrides = apiModel.SensitivityOverrides
	}
	if !plan.Suspend.IsNull() && !plan.Suspend.IsUnknown() {
		state.Suspend = plan.Suspend
	} else if apiModel.Suspend != nil {
		suspendObj, d := suspendModelToObject(ctx, apiModel.Suspend)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		state.Suspend = suspendObj
	} else {
		state.Suspend = types.ObjectNull(bdeSuspendAttrTypes)
	}
	applyBehavioralDDoSProfileComputedFields(&state, fullResponse)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *behavioralDDoSProfileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS profile")

	var state behavioralDDoSProfileResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := state.ConfigID.ValueInt64()
	profileID := state.BehavioralDDoSProfileID.ValueInt64()

	version, err := getLatestConfigVersion(ctx, configID, r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	out, err := r.Client.GetAPPSEC().GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile", err.Error())
		return
	}

	apiModel, diags := createBehavioralDDoSProfileModel(ctx, configID, out)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState := state
	newState.Name = apiModel.Name
	newState.Description = apiModel.Description
	newState.Sensitivity = apiModel.Sensitivity
	newState.Used = apiModel.Used
	if apiModel.CreateDate.ValueString() != "" {
		newState.CreateDate = apiModel.CreateDate
		newState.CreatedBy = apiModel.CreatedBy
	}
	newState.UpdateDate = apiModel.UpdateDate
	newState.UpdatedBy = apiModel.UpdatedBy
	newState.Hostnames = apiModel.Hostnames
	newState.BypassConditions = apiModel.BypassConditions
	newState.Exceptions = apiModel.Exceptions
	newState.SensitivityOverrides = apiModel.SensitivityOverrides
	if apiModel.Suspend != nil {
		suspendObj, d := suspendModelToObject(ctx, apiModel.Suspend)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		newState.Suspend = suspendObj
	} else {
		newState.Suspend = types.ObjectNull(bdeSuspendAttrTypes)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *behavioralDDoSProfileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "updating behavioral DDoS profile")

	var plan behavioralDDoSProfileResourceModel
	var state behavioralDDoSProfileResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := plan.ConfigID.ValueInt64()
	profileID := state.BehavioralDDoSProfileID.ValueInt64()

	version, err := getModifiableConfigVersion(ctx, configID, behavioralDDoSProfileResourceName, r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	profileDetails, buildDiags := buildBehavioralDDoSProfileDetails(ctx, &plan)
	resp.Diagnostics.Append(buildDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := r.Client.GetAPPSEC()
	_, err = client.UpdateBehavioralDDoSProfile(ctx, appsec.UpdateBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
		Body:      profileDetails,
	})
	if err != nil {
		resp.Diagnostics.AddError("updating behavioral DDoS profile", err.Error())
		return
	}

	fullResponse, err := client.GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile after update", err.Error())
		return
	}

	apiModel, modelDiags := createBehavioralDDoSProfileModel(ctx, configID, fullResponse)
	resp.Diagnostics.Append(modelDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState := plan
	newState.BehavioralDDoSProfileID = types.Int64Value(profileID)
	// Preserve plan values for optional nested attributes (same rationale as Create).
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		newState.Description = plan.Description
	} else {
		newState.Description = apiModel.Description
	}
	newState.Hostnames = plan.Hostnames
	if !plan.BypassConditions.IsNull() && !plan.BypassConditions.IsUnknown() {
		newState.BypassConditions = plan.BypassConditions
	} else {
		newState.BypassConditions = apiModel.BypassConditions
	}
	if !plan.Exceptions.IsNull() && !plan.Exceptions.IsUnknown() {
		newState.Exceptions = plan.Exceptions
	} else {
		newState.Exceptions = apiModel.Exceptions
	}
	if !plan.SensitivityOverrides.IsNull() && !plan.SensitivityOverrides.IsUnknown() {
		newState.SensitivityOverrides = plan.SensitivityOverrides
	} else {
		newState.SensitivityOverrides = apiModel.SensitivityOverrides
	}
	if !plan.Suspend.IsNull() && !plan.Suspend.IsUnknown() {
		newState.Suspend = plan.Suspend
	} else if apiModel.Suspend != nil {
		suspendObj, d := suspendModelToObject(ctx, apiModel.Suspend)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		newState.Suspend = suspendObj
	} else {
		newState.Suspend = types.ObjectNull(bdeSuspendAttrTypes)
	}
	applyBehavioralDDoSProfileComputedFields(&newState, fullResponse)

	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *behavioralDDoSProfileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "deleting behavioral DDoS profile")

	var state behavioralDDoSProfileResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configID := state.ConfigID.ValueInt64()
	profileID := state.BehavioralDDoSProfileID.ValueInt64()

	version, err := getModifiableConfigVersion(ctx, configID, behavioralDDoSProfileResourceName, r.Client.GetAPPSEC(), r.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting modifiable config version", err.Error())
		return
	}

	if err := r.Client.GetAPPSEC().DeleteBehavioralDDoSProfile(ctx, appsec.DeleteBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	}); err != nil {
		resp.Diagnostics.AddError("deleting behavioral DDoS profile", err.Error())
	}
}

func (r *behavioralDDoSProfileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "importing behavioral DDoS profile")

	parts := strings.Split(req.ID, ":")
	if len(parts) != 2 {
		resp.Diagnostics.AddError("invalid import ID", "import ID must be in the form '<config_id>:<behavioral_ddos_profile_id>'")
		return
	}

	configID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("invalid config ID", fmt.Sprintf("%q is not a valid int64", parts[0]))
		return
	}

	profileID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("invalid profile ID", fmt.Sprintf("%q is not a valid int64", parts[1]))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("config_id"), configID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("behavioral_ddos_profile_id"), profileID)...)
}

// buildBehavioralDDoSProfileDetails converts plan model to API request body.
func buildBehavioralDDoSProfileDetails(ctx context.Context, plan *behavioralDDoSProfileResourceModel) (appsec.BehavioralDDoSProfileDetails, diag.Diagnostics) {
	var diags diag.Diagnostics
	details := appsec.BehavioralDDoSProfileDetails{
		Name:        plan.Name.ValueString(),
		Sensitivity: plan.Sensitivity.ValueString(),
	}

	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		details.Description = plan.Description.ValueString()
	}

	var hostnames []string
	diags.Append(plan.Hostnames.ElementsAs(ctx, &hostnames, false)...)
	if diags.HasError() {
		return details, diags
	}
	details.Hostnames = hostnames

	if !plan.BypassConditions.IsNull() && !plan.BypassConditions.IsUnknown() {
		var conditions []bdeBypassConditionModel
		diags.Append(plan.BypassConditions.ElementsAs(ctx, &conditions, false)...)
		if diags.HasError() {
			return details, diags
		}
		raw, d := buildBDEBypassConditions(ctx, conditions)
		diags.Append(d...)
		if diags.HasError() {
			return details, diags
		}
		details.BypassCondition = raw
	}

	if !plan.Exceptions.IsNull() && !plan.Exceptions.IsUnknown() {
		var exceptions []bdeExceptionModel
		diags.Append(plan.Exceptions.ElementsAs(ctx, &exceptions, false)...)
		if diags.HasError() {
			return details, diags
		}
		apiExceptions, d := buildBDEExceptions(ctx, exceptions)
		diags.Append(d...)
		if diags.HasError() {
			return details, diags
		}
		details.Exceptions = apiExceptions
	}

	if !plan.SensitivityOverrides.IsNull() && !plan.SensitivityOverrides.IsUnknown() {
		var overrides []bdeSensitivityOverrideModel
		diags.Append(plan.SensitivityOverrides.ElementsAs(ctx, &overrides, false)...)
		if diags.HasError() {
			return details, diags
		}
		apiOverrides := make([]appsec.BehavioralDDoSSensitivityOverride, 0, len(overrides))
		for _, o := range overrides {
			apiOverrides = append(apiOverrides, appsec.BehavioralDDoSSensitivityOverride{
				Host:        o.Host.ValueString(),
				Path:        o.Path.ValueString(),
				Sensitivity: o.Sensitivity.ValueString(),
			})
		}
		details.SensitivityOverrides = apiOverrides
	}

	if !plan.Suspend.IsNull() && !plan.Suspend.IsUnknown() {
		var s bdeSuspendModel
		diags.Append(plan.Suspend.As(ctx, &s, bdeObjectAsOptions)...)
		if diags.HasError() {
			return details, diags
		}
		apiSuspend, d := buildBDESuspend(ctx, &s)
		diags.Append(d...)
		if diags.HasError() {
			return details, diags
		}
		details.Suspend = apiSuspend
	}

	return details, diags
}

// buildBDEBypassConditions marshals bypass condition models into the JSON raw message expected by the API.
func buildBDEBypassConditions(ctx context.Context, conditions []bdeBypassConditionModel) (json.RawMessage, diag.Diagnostics) {
	var diags diag.Diagnostics
	atomic := make([]appsec.BDEAtomicCondition, 0, len(conditions))
	for _, cond := range conditions {
		ac := appsec.BDEAtomicCondition{Type: cond.Type.ValueString()}
		if !cond.CheckIPs.IsNull() && !cond.CheckIPs.IsUnknown() {
			v := cond.CheckIPs.ValueString()
			ac.CheckIPs = &v
		}
		if !cond.Index.IsNull() && !cond.Index.IsUnknown() {
			v := cond.Index.ValueInt64()
			ac.Index = &v
		}
		if !cond.NameWildcard.IsNull() && !cond.NameWildcard.IsUnknown() {
			v := cond.NameWildcard.ValueBool()
			ac.NameWildcard = &v
		}
		if !cond.PositiveMatch.IsNull() && !cond.PositiveMatch.IsUnknown() {
			v := cond.PositiveMatch.ValueBool()
			ac.PositiveMatch = &v
		}
		if !cond.ValueCaseSensitive.IsNull() && !cond.ValueCaseSensitive.IsUnknown() {
			v := cond.ValueCaseSensitive.ValueBool()
			ac.ValueCase = &v
		}
		if !cond.ValueWildcard.IsNull() && !cond.ValueWildcard.IsUnknown() {
			v := cond.ValueWildcard.ValueBool()
			ac.ValueWildcard = &v
		}
		if !cond.Names.IsNull() && !cond.Names.IsUnknown() {
			var names []string
			diags.Append(cond.Names.ElementsAs(ctx, &names, false)...)
			if diags.HasError() {
				return nil, diags
			}
			ac.Names = names
		}
		if !cond.Values.IsNull() && !cond.Values.IsUnknown() {
			var values []string
			diags.Append(cond.Values.ElementsAs(ctx, &values, false)...)
			if diags.HasError() {
				return nil, diags
			}
			ac.Values = values
		}
		atomic = append(atomic, ac)
	}
	b, err := json.Marshal(appsec.BDEBypassCondition{AtomicConditions: atomic})
	if err != nil {
		diags.AddError("Failed to marshal bypass_conditions", err.Error())
		return nil, diags
	}
	return json.RawMessage(b), diags
}

// buildBDEExceptions converts exception models to the API slice.
func buildBDEExceptions(ctx context.Context, exceptions []bdeExceptionModel) ([]appsec.BehavioralDDoSException, diag.Diagnostics) {
	var diags diag.Diagnostics
	apiExceptions := make([]appsec.BehavioralDDoSException, 0, len(exceptions))
	for _, e := range exceptions {
		exc := appsec.BehavioralDDoSException{}
		if !e.Hosts.IsNull() && !e.Hosts.IsUnknown() {
			var hosts []string
			diags.Append(e.Hosts.ElementsAs(ctx, &hosts, false)...)
			if diags.HasError() {
				return nil, diags
			}
			exc.Hosts = hosts
		}
		if !e.Paths.IsNull() && !e.Paths.IsUnknown() {
			var paths []string
			diags.Append(e.Paths.ElementsAs(ctx, &paths, false)...)
			if diags.HasError() {
				return nil, diags
			}
			exc.Paths = paths
		}
		apiExceptions = append(apiExceptions, exc)
	}
	return apiExceptions, diags
}

// buildBDESuspend converts a suspend model to the API struct.
func buildBDESuspend(ctx context.Context, s *bdeSuspendModel) (*appsec.BehavioralDDoSSuspend, diag.Diagnostics) {
	var diags diag.Diagnostics
	apiSuspend := &appsec.BehavioralDDoSSuspend{
		FromDate: s.FromDate.ValueString(),
		ToDate:   s.ToDate.ValueString(),
	}
	if !s.Hostnames.IsNull() && !s.Hostnames.IsUnknown() {
		var hostnames []string
		diags.Append(s.Hostnames.ElementsAs(ctx, &hostnames, false)...)
		if diags.HasError() {
			return nil, diags
		}
		apiSuspend.Hostnames = hostnames
	}
	return apiSuspend, diags
}

// applyBehavioralDDoSProfileComputedFields updates computed-only fields from API response.
func applyBehavioralDDoSProfileComputedFields(state *behavioralDDoSProfileResourceModel, out *appsec.BehavioralDDoSProfileDetails) {
	if out.Used != nil {
		state.Used = types.BoolValue(*out.Used)
	} else {
		state.Used = types.BoolValue(false)
	}
	state.CreateDate = types.StringValue(out.CreateDate)
	state.CreatedBy = types.StringValue(out.CreatedBy)
	state.UpdateDate = types.StringValue(out.UpdateDate)
	state.UpdatedBy = types.StringValue(out.UpdatedBy)
}

// suspendModelToObject converts a *bdeSuspendModel into a types.Object for the resource state.
func suspendModelToObject(ctx context.Context, s *bdeSuspendModel) (types.Object, diag.Diagnostics) {
	if s == nil {
		return types.ObjectNull(bdeSuspendAttrTypes), nil
	}
	return types.ObjectValueFrom(ctx, bdeSuspendAttrTypes, s)
}
