package provider

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/polytomic/polytomic-go/v25"
	"github.com/polytomic/polytomic-go/v25/core"
	"github.com/polytomic/terraform-provider-polytomic/internal/providerclient"
)

var _ resource.ResourceWithImportState = &customReportResource{}
var _ resource.ResourceWithModifyPlan = &customReportResource{}

type customReportResource struct {
	provider *providerclient.Provider
}

type customReportModel struct {
	ID              types.String `tfsdk:"id"`
	Organization    types.String `tfsdk:"organization"`
	ConnectionID    types.String `tfsdk:"connection_id"`
	Name            types.String `tfsdk:"name"`
	Dataset         types.String `tfsdk:"dataset"`
	Fields          types.List   `tfsdk:"fields"`
	TimeField       types.String `tfsdk:"time_field"`
	TimeGranularity types.String `tfsdk:"time_granularity"`
	SchemaID        types.String `tfsdk:"schema_id"`
	Breakdowns      types.List   `tfsdk:"breakdowns"`
}

func (r *customReportResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_report"
}

func (r *customReportResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	// The API trims these values. Reject surrounding whitespace up front so the
	// server cannot return a different value from the Terraform plan.
	trimmed := stringvalidator.RegexMatches(regexp.MustCompile(`^[^\s\p{Z}\x{0085}\v](?:[\s\S]*[^\s\p{Z}\x{0085}\v])?$`), "must not be empty or have leading or trailing whitespace")
	resp.Schema = schema.Schema{
		MarkdownDescription: ":meta:subcategory:Schemas: Manages a stored custom report on a supported connection. Reference its `schema_id` in a bulk sync to sync the report's rows.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "UUID of the stored report.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization": schema.StringAttribute{
				MarkdownDescription: "Organization ID. Required for partner or deployment key authentication.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"connection_id": schema.StringAttribute{
				MarkdownDescription: "ID of the connection that owns the report. Changing it replaces the report.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Display name of the report. Renaming the report preserves its schema ID.",
				Required:            true,
				Validators:          []validator.String{trimmed},
			},
			"dataset": schema.StringAttribute{
				MarkdownDescription: "Dataset ID. If omitted, the API chooses the connection's default on create and keeps the dataset on update. Changing it replaces the report.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{trimmed},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"fields": schema.ListAttribute{
				MarkdownDescription: "Field IDs to include as report columns, in order. Do not include the time field here.",
				Required:            true,
				ElementType:         types.StringType,
				Validators:          []validator.List{listvalidator.SizeAtLeast(1), listvalidator.ValueStringsAre(trimmed)},
			},
			"time_field": schema.StringAttribute{
				MarkdownDescription: "Field used to window the report. Polytomic infers it if the dataset offers exactly one time field for the requested granularity. Omit both time settings for running totals where supported.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{trimmed},
			},
			"time_granularity": schema.StringAttribute{
				MarkdownDescription: "Grain of the time field, such as `day` or `hour`, where supported.",
				Optional:            true,
				Validators:          []validator.String{trimmed},
			},
			"schema_id": schema.StringAttribute{
				MarkdownDescription: "Stable schema ID to use in a bulk sync's `schemas` list. It can differ from the report name or UUID.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"breakdowns": schema.ListAttribute{
				MarkdownDescription: "Field IDs the API uses to group report rows.",
				Computed:            true,
				ElementType:         types.StringType,
			},
		},
	}
}

func (r *customReportResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.provider = providerclient.GetProvider(req.ProviderData, resp.Diagnostics)
}

func (r *customReportResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var field, granularity types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("time_field"), &field)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("time_granularity"), &granularity)...)
	if !resp.Diagnostics.HasError() && field.IsNull() && granularity.IsNull() {
		// Both omitted means no time breakdown. Do not keep an old inferred
		// or explicit field just because this attribute is also computed.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("time_field"), types.StringNull())...)
	}
}

func (r *customReportResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data customReportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	var timeField types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("time_field"), &timeField)...)
	var fields []string
	resp.Diagnostics.Append(data.Fields.ElementsAs(ctx, &fields, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.provider.Client(ctx, data.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error getting client", err.Error())
		return
	}
	conn := data.ConnectionID.ValueString()
	input := &polytomic.CreateCustomReportRequest{
		Name:            data.Name.ValueString(),
		Fields:          fields,
		TimeField:       timeField.ValueStringPointer(),
		TimeGranularity: data.TimeGranularity.ValueStringPointer(),
	}
	if !data.Dataset.IsUnknown() {
		input.Dataset = data.Dataset.ValueStringPointer()
	}
	// This conflict happens before the API writes the report. No other error
	// is safe to retry here since another POST can create a duplicate report.
	wait, cancel := context.WithTimeout(ctx, schemaCacheTimeout)
	defer cancel()
	for {
		result, err := client.Schemas.CreateCustomReport(wait, conn, input)
		if err == nil {
			data.Organization = types.StringValue(resourceOrganization(ctx, client, data.Organization, conn))
			data.readResult(ctx, result, &resp.Diagnostics)
			if !resp.Diagnostics.HasError() {
				resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			}
			return
		}
		var apiErr *core.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || !strings.Contains(apiErr.Error(), "this connection's schemas are still loading") {
			resp.Diagnostics.AddError("Error creating custom report", err.Error())
			return
		}
		select {
		case <-wait.Done():
			resp.Diagnostics.AddError("Error creating custom report", err.Error())
			return
		case <-time.After(schemaCacheInterval):
		}
	}
}

func (r *customReportResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data customReportModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.provider.Client(ctx, data.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error getting client", err.Error())
		return
	}
	result, err := client.Schemas.GetCustomReport(ctx, data.ConnectionID.ValueString(), data.ID.ValueString())
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading custom report", err.Error())
		return
	}
	data.readResult(ctx, result, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	}
}

func (r *customReportResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data customReportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	var timeField types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("time_field"), &timeField)...)
	var fields []string
	resp.Diagnostics.Append(data.Fields.ElementsAs(ctx, &fields, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.provider.Client(ctx, data.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error getting client", err.Error())
		return
	}
	result, err := client.Schemas.UpdateCustomReport(ctx, data.ConnectionID.ValueString(), data.ID.ValueString(), &polytomic.UpdateCustomReportRequest{
		Name:            data.Name.ValueString(),
		Fields:          fields,
		TimeField:       timeField.ValueStringPointer(),
		TimeGranularity: data.TimeGranularity.ValueStringPointer(),
		// Dataset is immutable and the API preserves it when omitted.
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating custom report", err.Error())
		return
	}
	data.readResult(ctx, result, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	}
}

func (r *customReportResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data customReportModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.provider.Client(ctx, data.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error getting client", err.Error())
		return
	}
	if err := client.Schemas.RemoveCustomReport(ctx, data.ConnectionID.ValueString(), data.ID.ValueString()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting custom report", err.Error())
	}
}

func (r *customReportResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 3 || (parts[0] != providerclient.DefaultOrganization && uuid.Validate(parts[0]) != nil) || uuid.Validate(parts[1]) != nil || uuid.Validate(parts[2]) != nil {
		resp.Diagnostics.AddError("Invalid import ID", "Expected organization/connection_id/report_id. Use the report UUID, not the schema ID.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("connection_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func (data *customReportModel) readResult(ctx context.Context, result *polytomic.CustomReportEnvelope, diagnostics *diag.Diagnostics) {
	report := result.GetData()
	if report.GetID() == nil || report.GetSchemaID() == nil {
		diagnostics.AddError("Invalid custom report response", "The API did not return a report UUID and schema ID.")
		return
	}
	data.ID = types.StringPointerValue(report.ID)
	data.SchemaID = types.StringPointerValue(report.SchemaID)
	data.Name = types.StringPointerValue(report.Name)
	data.Dataset = types.StringPointerValue(report.Dataset)
	data.TimeField = types.StringPointerValue(report.TimeField)
	data.TimeGranularity = types.StringPointerValue(report.TimeGranularity)
	var diags diag.Diagnostics
	data.Fields, diags = types.ListValueFrom(ctx, types.StringType, report.Fields)
	diagnostics.Append(diags...)
	// Decode an omitted breakdowns array as an empty list.
	data.Breakdowns, diags = types.ListValueFrom(ctx, types.StringType, append([]string{}, report.Breakdowns...))
	diagnostics.Append(diags...)
}
