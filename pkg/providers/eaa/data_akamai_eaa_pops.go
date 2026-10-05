package eaa

import (
	"context"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/date"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &popsDataSource{}
	_ datasource.DataSourceWithConfigure = &popsDataSource{}
)

type popsDataSource struct {
	meta.DataSource
}

type popsDataSourceModel struct {
	Pops []popModel `tfsdk:"pops"`
}

type popModel struct {
	CreatedAt           types.String `tfsdk:"created_at"`
	ModifiedAt          types.String `tfsdk:"modified_at"`
	Region              types.String `tfsdk:"region"`
	Description         types.String `tfsdk:"description"`
	Facility            types.String `tfsdk:"facility"`
	Name                types.String `tfsdk:"name"`
	PopCategory         types.List   `tfsdk:"pop_category"`
	PopType             types.String `tfsdk:"pop_type"`
	RelatedFailoverPop  types.String `tfsdk:"related_failover_pop"`
	RelatedFailoverName types.String `tfsdk:"related_failover_name"`
	UUIDURL             types.String `tfsdk:"uuid_url"`
}

// NewPopsDataSource returns a new pops data source.
func NewPopsDataSource() datasource.DataSource {
	return &popsDataSource{}
}

func (d *popsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_pops"
}

func (d *popsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of EAA points of presence (POPs).",
		Attributes: map[string]schema.Attribute{
			"pops": schema.ListNestedAttribute{
				Description: "List of POPs.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"created_at": schema.StringAttribute{
							Description: "The time the POP was created.",
							Computed:    true,
						},
						"modified_at": schema.StringAttribute{
							Description: "The time the POP was last modified.",
							Computed:    true,
						},
						"region": schema.StringAttribute{
							Description: "The region of the POP.",
							Computed:    true,
						},
						"description": schema.StringAttribute{
							Description: "The description of the POP.",
							Computed:    true,
						},
						"facility": schema.StringAttribute{
							Description: "The facility of the POP.",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "The name of the POP.",
							Computed:    true,
						},
						"pop_category": schema.ListAttribute{
							Description: "List of POP categories.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"pop_type": schema.StringAttribute{
							Description: "The type of the POP.",
							Computed:    true,
						},
						"related_failover_pop": schema.StringAttribute{
							Description: "The related failover POP.",
							Computed:    true,
						},
						"related_failover_name": schema.StringAttribute{
							Description: "The name of the related failover POP.",
							Computed:    true,
						},
						"uuid_url": schema.StringAttribute{
							Description: "The UUID URL of the POP.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *popsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA Pops DataSource Read")

	client := d.Client.GetEAA()

	var allPops []eaa.Pop
	var offset int64
	const pageSize int64 = 1000

	for {
		// `shared` is required and returns all POPs available to the user.
		popsResp, err := client.ListPops(ctx, eaa.ListPopsRequest{
			Shared: "true",
			Limit:  pageSize,
			Offset: offset,
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to list POPs", err.Error())
			return
		}

		allPops = append(allPops, popsResp.Pops...)

		if popsResp.Meta.Next == nil || len(popsResp.Pops) == 0 {
			break
		}

		offset += popsResp.Meta.Limit
	}

	state, diags := mapPopsResponseToModel(ctx, allPops)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func mapPopsResponseToModel(ctx context.Context, pops []eaa.Pop) (popsDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	model := popsDataSourceModel{Pops: []popModel{}}
	for _, p := range pops {
		popCategoryList, d := types.ListValueFrom(ctx, types.StringType, p.PopCategory)
		diags.Append(d...)
		if diags.HasError() {
			return model, diags
		}

		model.Pops = append(model.Pops, popModel{
			CreatedAt:           tf.StringValueOrNullIfEmpty(date.FormatRFC3339Nano(p.CreatedAt.Time)),
			ModifiedAt:          tf.StringValueOrNullIfEmpty(date.FormatRFC3339Nano(p.ModifiedAt.Time)),
			Region:              tf.StringValueOrNullIfEmpty(p.Region),
			Description:         tf.StringValueOrNullIfEmpty(types.StringPointerValue(p.Description).ValueString()),
			Facility:            tf.StringValueOrNullIfEmpty(p.Facility),
			Name:                tf.StringValueOrNullIfEmpty(p.Name),
			PopCategory:         popCategoryList,
			PopType:             tf.StringValueOrNullIfEmpty(p.PopType),
			RelatedFailoverPop:  tf.StringValueOrNullIfEmpty(p.RelatedFailoverPop),
			RelatedFailoverName: tf.StringValueOrNullIfEmpty(p.RelatedFailoverName),
			UUIDURL:             tf.StringValueOrNullIfEmpty(p.UUIDURL),
		})
	}

	return model, diags
}
