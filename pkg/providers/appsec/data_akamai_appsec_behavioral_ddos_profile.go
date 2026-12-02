package appsec

import (
	"context"
	"encoding/json"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type (
	behavioralDDoSProfileDataSource struct {
		meta.DataSource
	}

	// behavioralDDoSProfileDSModel is the data source model for a single BDE profile.
	behavioralDDoSProfileDSModel struct {
		ConfigID                types.Int64      `tfsdk:"config_id"`
		BehavioralDDoSProfileID types.Int64      `tfsdk:"behavioral_ddos_profile_id"`
		Name                    types.String     `tfsdk:"name"`
		Description             types.String     `tfsdk:"description"`
		Sensitivity             types.String     `tfsdk:"sensitivity"`
		Hostnames               types.List       `tfsdk:"hostnames"`
		BypassConditions        types.List       `tfsdk:"bypass_conditions"`
		Exceptions              types.List       `tfsdk:"exceptions"`
		SensitivityOverrides    types.List       `tfsdk:"sensitivity_overrides"`
		Suspend                 *bdeSuspendModel `tfsdk:"suspend"`
		Used                    types.Bool       `tfsdk:"used"`
		CreateDate              types.String     `tfsdk:"create_date"`
		CreatedBy               types.String     `tfsdk:"created_by"`
		UpdateDate              types.String     `tfsdk:"update_date"`
		UpdatedBy               types.String     `tfsdk:"updated_by"`
	}

	bdeExceptionModel struct {
		Hosts types.List `tfsdk:"hosts"`
		Paths types.List `tfsdk:"paths"`
	}

	bdeSensitivityOverrideModel struct {
		Host        types.String `tfsdk:"host"`
		Path        types.String `tfsdk:"path"`
		Sensitivity types.String `tfsdk:"sensitivity"`
	}

	bdeSuspendModel struct {
		Hostnames types.List   `tfsdk:"hostnames"`
		FromDate  types.String `tfsdk:"from_date"`
		ToDate    types.String `tfsdk:"to_date"`
	}

	// bdeBypassConditionModel is the BDE-specific bypass condition model (separate from URL Protection).
	bdeBypassConditionModel struct {
		Type               types.String `tfsdk:"type"`
		Names              types.List   `tfsdk:"names"`
		NameWildcard       types.Bool   `tfsdk:"name_wildcard"`
		Values             types.List   `tfsdk:"values"`
		ValueCaseSensitive types.Bool   `tfsdk:"value_case_sensitive"`
		ValueWildcard      types.Bool   `tfsdk:"value_wildcard"`
		CheckIPs           types.String `tfsdk:"check_ips"`
		PositiveMatch      types.Bool   `tfsdk:"positive_match"`
		Index              types.Int64  `tfsdk:"index"`
	}
)

var bdeObjectAsOptions = basetypes.ObjectAsOptions{}

var bdeBypassCondAttrTypes = map[string]attr.Type{
	"type":                 types.StringType,
	"names":                types.ListType{ElemType: types.StringType},
	"name_wildcard":        types.BoolType,
	"values":               types.ListType{ElemType: types.StringType},
	"value_case_sensitive": types.BoolType,
	"value_wildcard":       types.BoolType,
	"check_ips":            types.StringType,
	"positive_match":       types.BoolType,
	"index":                types.Int64Type,
}

var bdeExceptionAttrTypes = map[string]attr.Type{
	"hosts": types.ListType{ElemType: types.StringType},
	"paths": types.ListType{ElemType: types.StringType},
}

var bdeSensitivityOverrideAttrTypes = map[string]attr.Type{
	"host":        types.StringType,
	"path":        types.StringType,
	"sensitivity": types.StringType,
}

var bdeSuspendAttrTypes = map[string]attr.Type{
	"hostnames": types.ListType{ElemType: types.StringType},
	"from_date": types.StringType,
	"to_date":   types.StringType,
}

var (
	_ datasource.DataSource              = &behavioralDDoSProfileDataSource{}
	_ datasource.DataSourceWithConfigure = &behavioralDDoSProfileDataSource{}
)

// NewBehavioralDDoSProfileDataSource returns a new single Behavioral DDoS profile data source.
func NewBehavioralDDoSProfileDataSource() datasource.DataSource {
	return &behavioralDDoSProfileDataSource{}
}

func (d *behavioralDDoSProfileDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_profile"
}

func (d *behavioralDDoSProfileDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS Profile data source.",
		Attributes:          behavioralDDoSProfileDSAttributes(true),
	}
}

// behavioralDDoSProfileDSAttributes returns the schema attributes for the profile.
// When required=true config_id and profile_id are Required; otherwise all Computed (for list DS).
func behavioralDDoSProfileDSAttributes(withRequired bool) map[string]schema.Attribute {
	configIDAttr := schema.Int64Attribute{Description: "Unique identifier of the security configuration."}
	profileIDAttr := schema.Int64Attribute{Description: "Unique identifier of the Behavioral DDoS profile."}
	if withRequired {
		configIDAttr.Required = true
		profileIDAttr.Required = true
	} else {
		configIDAttr.Computed = true
		profileIDAttr.Computed = true
	}

	return map[string]schema.Attribute{
		"config_id":                  configIDAttr,
		"behavioral_ddos_profile_id": profileIDAttr,
		"name": schema.StringAttribute{
			Computed:    true,
			Description: "Name of the Behavioral DDoS profile.",
		},
		"description": schema.StringAttribute{
			Computed:    true,
			Description: "Description of the Behavioral DDoS profile.",
		},
		"sensitivity": schema.StringAttribute{
			Computed:    true,
			Description: "Sensitivity level of the Behavioral DDoS profile.",
		},
		"hostnames": schema.ListAttribute{
			ElementType: types.StringType,
			Computed:    true,
			Description: "List of hostnames the profile applies to.",
		},
		"bypass_conditions": schema.ListNestedAttribute{
			Computed:    true,
			Description: "List of bypass conditions for the profile.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Computed:    true,
						Description: "Type of condition (e.g., RequestHeaderCondition, NetworkListCondition).",
					},
					"names": schema.ListAttribute{
						ElementType: types.StringType,
						Computed:    true,
						Description: "List of names to match.",
					},
					"name_wildcard": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether to use wildcard matching for names.",
					},
					"values": schema.ListAttribute{
						ElementType: types.StringType,
						Computed:    true,
						Description: "List of values to match.",
					},
					"value_case_sensitive": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether value matching is case sensitive.",
					},
					"value_wildcard": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether to use wildcard matching for values.",
					},
					"check_ips": schema.StringAttribute{
						Computed:    true,
						Description: "Which IP to check for NetworkListCondition (e.g., connecting, xff).",
					},
					"positive_match": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether this is a positive match (true) or negative match (false).",
					},
					"index": schema.Int64Attribute{
						Computed:    true,
						Description: "Position of this condition in the list.",
					},
				},
			},
		},
		"exceptions": schema.ListNestedAttribute{
			Computed:    true,
			Description: "List of host/path exceptions.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"hosts": schema.ListAttribute{
						ElementType: types.StringType,
						Computed:    true,
						Description: "List of hostnames to exclude.",
					},
					"paths": schema.ListAttribute{
						ElementType: types.StringType,
						Computed:    true,
						Description: "List of paths to exclude.",
					},
				},
			},
		},
		"sensitivity_overrides": schema.ListNestedAttribute{
			Computed:    true,
			Description: "List of per-host sensitivity overrides.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"host": schema.StringAttribute{
						Computed:    true,
						Description: "Hostname for the sensitivity override.",
					},
					"path": schema.StringAttribute{
						Computed:    true,
						Description: "Path for the sensitivity override.",
					},
					"sensitivity": schema.StringAttribute{
						Computed:    true,
						Description: "Sensitivity level override.",
					},
				},
			},
		},
		"suspend": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "Scheduled suspension window.",
			Attributes: map[string]schema.Attribute{
				"hostnames": schema.ListAttribute{
					ElementType: types.StringType,
					Computed:    true,
					Description: "Hostnames to suspend.",
				},
				"from_date": schema.StringAttribute{
					Computed:    true,
					Description: "Start of the suspension window (ISO-8601 string).",
				},
				"to_date": schema.StringAttribute{
					Computed:    true,
					Description: "End of the suspension window (ISO-8601 string).",
				},
			},
		},
		"used": schema.BoolAttribute{
			Computed:    true,
			Description: "Whether the profile is in use.",
		},
		"create_date": schema.StringAttribute{
			Computed:    true,
			Description: "Timestamp when the profile was created.",
		},
		"created_by": schema.StringAttribute{
			Computed:    true,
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
	}
}

func (d *behavioralDDoSProfileDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS profile")

	var data behavioralDDoSProfileDSModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetAPPSEC()
	configID := data.ConfigID.ValueInt64()
	profileID := data.BehavioralDDoSProfileID.ValueInt64()

	version, err := getLatestConfigVersion(ctx, configID, client, d.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	out, err := client.GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile", err.Error())
		return
	}

	model, diags := createBehavioralDDoSProfileModel(ctx, configID, out)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

// createBehavioralDDoSProfileModel maps API response to the data source model.
// Shared between single-profile DS, list DS, and resource read helpers.
func createBehavioralDDoSProfileModel(ctx context.Context, configID int64, p *appsec.BehavioralDDoSProfileDetails) (behavioralDDoSProfileDSModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	var model behavioralDDoSProfileDSModel

	model.ConfigID = types.Int64Value(configID)
	model.BehavioralDDoSProfileID = types.Int64Value(p.ProfileID)
	model.Name = types.StringValue(p.Name)
	if p.Description != "" {
		model.Description = types.StringValue(p.Description)
	} else {
		model.Description = types.StringNull()
	}
	model.Sensitivity = types.StringValue(p.Sensitivity)
	if p.Used != nil {
		model.Used = types.BoolValue(*p.Used)
	} else {
		model.Used = types.BoolValue(false)
	}
	model.CreateDate = types.StringValue(p.CreateDate)
	model.CreatedBy = types.StringValue(p.CreatedBy)
	model.UpdateDate = types.StringValue(p.UpdateDate)
	model.UpdatedBy = types.StringValue(p.UpdatedBy)

	// Hostnames
	if len(p.Hostnames) > 0 {
		hl, d := types.ListValueFrom(ctx, types.StringType, p.Hostnames)
		diags.Append(d...)
		model.Hostnames = hl
	} else {
		model.Hostnames = types.ListNull(types.StringType)
	}

	// BypassConditions
	if len(p.BypassCondition) > 0 {
		var bypassResp appsec.BDEBypassConditionResp
		if err := json.Unmarshal(p.BypassCondition, &bypassResp); err == nil && len(bypassResp.AtomicConditions) > 0 {
			conditions := make([]bdeBypassConditionModel, 0, len(bypassResp.AtomicConditions))
			for _, ac := range bypassResp.AtomicConditions {
				cond := bdeBypassConditionModel{
					Type:          types.StringValue(ac.Type),
					PositiveMatch: types.BoolValue(ac.PositiveMatch),
					Index:         types.Int64Value(ac.Index),
				}
				if ac.CheckIPs != nil {
					cond.CheckIPs = types.StringValue(*ac.CheckIPs)
				} else {
					cond.CheckIPs = types.StringNull()
				}
				if ac.NameWildcard != nil {
					cond.NameWildcard = types.BoolValue(*ac.NameWildcard)
				} else {
					cond.NameWildcard = types.BoolNull()
				}
				if ac.ValueCase != nil {
					cond.ValueCaseSensitive = types.BoolValue(*ac.ValueCase)
				} else {
					cond.ValueCaseSensitive = types.BoolNull()
				}
				if ac.ValueWildcard != nil {
					cond.ValueWildcard = types.BoolValue(*ac.ValueWildcard)
				} else {
					cond.ValueWildcard = types.BoolNull()
				}
				if ac.Names != nil {
					nl, d := types.ListValueFrom(ctx, types.StringType, ac.Names)
					diags.Append(d...)
					cond.Names = nl
				} else {
					cond.Names = types.ListNull(types.StringType)
				}
				if ac.Values != nil {
					vl, d := types.ListValueFrom(ctx, types.StringType, ac.Values)
					diags.Append(d...)
					cond.Values = vl
				} else {
					cond.Values = types.ListNull(types.StringType)
				}
				conditions = append(conditions, cond)
			}
			bl, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: bdeBypassCondAttrTypes}, conditions)
			diags.Append(d...)
			model.BypassConditions = bl
		} else {
			model.BypassConditions = types.ListNull(types.ObjectType{AttrTypes: bdeBypassCondAttrTypes})
		}
	} else {
		model.BypassConditions = types.ListNull(types.ObjectType{AttrTypes: bdeBypassCondAttrTypes})
	}

	// Exceptions
	if len(p.Exceptions) > 0 {
		exceptions := make([]bdeExceptionModel, 0, len(p.Exceptions))
		for _, e := range p.Exceptions {
			exc := bdeExceptionModel{}
			if len(e.Hosts) > 0 {
				hl, d := types.ListValueFrom(ctx, types.StringType, e.Hosts)
				diags.Append(d...)
				exc.Hosts = hl
			} else {
				exc.Hosts = types.ListNull(types.StringType)
			}
			if len(e.Paths) > 0 {
				pl, d := types.ListValueFrom(ctx, types.StringType, e.Paths)
				diags.Append(d...)
				exc.Paths = pl
			} else {
				exc.Paths = types.ListNull(types.StringType)
			}
			exceptions = append(exceptions, exc)
		}
		el, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: bdeExceptionAttrTypes}, exceptions)
		diags.Append(d...)
		model.Exceptions = el
	} else {
		model.Exceptions = types.ListNull(types.ObjectType{AttrTypes: bdeExceptionAttrTypes})
	}

	// SensitivityOverrides
	if len(p.SensitivityOverrides) > 0 {
		overrides := make([]bdeSensitivityOverrideModel, 0, len(p.SensitivityOverrides))
		for _, o := range p.SensitivityOverrides {
			overrides = append(overrides, bdeSensitivityOverrideModel{
				Host:        types.StringValue(o.Host),
				Path:        types.StringValue(o.Path),
				Sensitivity: types.StringValue(o.Sensitivity),
			})
		}
		ol, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: bdeSensitivityOverrideAttrTypes}, overrides)
		diags.Append(d...)
		model.SensitivityOverrides = ol
	} else {
		model.SensitivityOverrides = types.ListNull(types.ObjectType{AttrTypes: bdeSensitivityOverrideAttrTypes})
	}

	// Suspend — fromDate/toDate are ISO-8601 strings returned by the API.
	if p.Suspend != nil {
		s := &bdeSuspendModel{
			FromDate: types.StringValue(p.Suspend.FromDate),
			ToDate:   types.StringValue(p.Suspend.ToDate),
		}
		if len(p.Suspend.Hostnames) > 0 {
			hl, d := types.ListValueFrom(ctx, types.StringType, p.Suspend.Hostnames)
			diags.Append(d...)
			s.Hostnames = hl
		} else {
			s.Hostnames = types.ListNull(types.StringType)
		}
		model.Suspend = s
	} else {
		model.Suspend = nil
	}

	return model, diags
}
