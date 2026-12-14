package provider

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/AlekSi/pointer"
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
				Validators:          []validator.String{customReportIDValidator{allowDefault: true}},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"connection_id": schema.StringAttribute{
				MarkdownDescription: "ID of the connection that owns the report. Changing it replaces the report.",
				Required:            true,
				Validators:          []validator.String{customReportIDValidator{}},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Display name of the report. Renaming the report preserves its schema ID.",
				Required:            true,
				Validators:          []validator.String{trimmed},
			},
			"dataset": schema.StringAttribute{
				MarkdownDescription: "Dataset ID. Required on create unless the connection advertises a default dataset. Omitting it on update keeps the current dataset. Changing it replaces the report.",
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
			"time_granularity": schema.StringAttribute{
				MarkdownDescription: "Time breakdown, such as `day` or `hour`. Polytomic selects the corresponding time field. Omit for Google Cloud Monitoring's sync interval, or for running totals where supported.",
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
	if req.Plan.Raw.IsNull() || r.provider == nil {
		return
	}
	organization := path.Root("organization")
	if req.State.Raw.IsNull() {
		r.checkCreatePlan(ctx, req, resp)
		return
	}
	var state, plan types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, organization, &state)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, organization, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.IsUnknown() {
		resp.Diagnostics.AddAttributeError(organization, "Custom report organization must be known at plan time",
			"Terraform cannot tell whether the existing report needs replacement. Set organization to a UUID or an expression that resolves during planning.")
		return
	}
	before, after := state.ValueString(), plan.ValueString()
	if before != after && (before == providerclient.DefaultOrganization || after == providerclient.DefaultOrganization) {
		id, err := r.defaultOrganizationID(ctx)
		if err != nil {
			resp.Diagnostics.AddAttributeError(organization, "Error resolving default organization", err.Error())
			return
		}
		if before == providerclient.DefaultOrganization {
			before = id.String()
		}
		if after == providerclient.DefaultOrganization {
			after = id.String()
		}
	}
	beforeID, beforeErr := uuid.Parse(before)
	afterID, afterErr := uuid.Parse(after)
	organizationChanged := before != after && (beforeErr != nil || afterErr != nil || beforeID != afterID)

	// Verify the target before allowing Terraform to delete the existing report.
	connection := path.Root("connection_id")
	var current, target types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, connection, &current)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, connection, &target)...)
	if resp.Diagnostics.HasError() || (!organizationChanged && current.Equal(target)) {
		return
	}
	if target.IsUnknown() {
		resp.Diagnostics.AddAttributeError(connection, "Target connection must be known at plan time",
			"Resolve connection_id before moving an existing custom report.")
		return
	}
	client, err := r.provider.Client(ctx, plan.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(organization, "Cannot access target organization", err.Error())
		return
	}
	conn, err := client.Connections.Get(ctx, target.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(connection, "Cannot verify target connection", err.Error())
		return
	}
	if pointer.GetString(conn.GetData().GetParentConnectionID()) != "" {
		resp.Diagnostics.AddAttributeError(connection, "Cannot move custom report to a shared connection",
			"Use the owning connection. Polytomic does not allow creating custom reports on shared connections.")
		return
	}
	if organizationChanged && pointer.GetString(conn.GetData().GetOrganizationID()) != afterID.String() {
		resp.Diagnostics.AddAttributeError(connection, "Target organization does not own the connection",
			"Use a connection owned by the target organization. Access through a shared connection does not allow creating a custom report there.")
		return
	}
	if organizationChanged {
		resp.RequiresReplace = append(resp.RequiresReplace, organization)
	}
}

func (r *customReportResource) checkCreatePlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// The create half of a replacement cannot use the old organization or dataset from state.
	organization, dataset := path.Root("organization"), path.Root("dataset")
	var org, configuredDataset, connection types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, organization, &org)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, dataset, &configuredDataset)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("connection_id"), &connection)...)
	if resp.Diagnostics.HasError() || org.IsUnknown() {
		return
	}
	checkDefault := configuredDataset.IsNull() && !connection.IsUnknown()
	if !checkDefault && !org.IsNull() && org.ValueString() != providerclient.DefaultOrganization {
		return
	}
	client, err := r.provider.Client(ctx, org.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(organization, "Cannot access target organization", err.Error())
		return
	}
	if !checkDefault {
		return
	}
	datasets, err := client.Schemas.ListCustomReportDatasets(ctx, connection.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(dataset, "Cannot check the target connection's default dataset", err.Error())
		return
	}
	for _, candidate := range datasets.GetData() {
		if pointer.Get(candidate.GetDefault()) {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(dataset, "Target connection has no default dataset",
		"Set dataset explicitly before creating or replacing the custom report on this connection.")
}

func (r *customReportResource) defaultOrganizationID(ctx context.Context) (uuid.UUID, error) {
	client, err := r.provider.Client(ctx, providerclient.DefaultOrganization)
	if err != nil {
		return uuid.Nil, err
	}
	identity, err := client.Identity.Get(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(pointer.GetString(identity.GetData().GetOrganizationID()))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errors.New("caller identity did not return a valid organization UUID")
	}
	return id, nil
}

type customReportIDValidator struct{ allowDefault bool }

func (v customReportIDValidator) Description(context.Context) string {
	if v.allowDefault {
		return `must be a UUID or "default"`
	}
	return "must be a UUID"
}

func (v customReportIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v customReportIDValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if (!v.allowDefault || value != providerclient.DefaultOrganization) && uuid.Validate(value) != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid custom report ID", "Attribute "+req.Path.String()+" "+v.Description(ctx)+".")
	}
}

func (r *customReportResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data customReportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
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
	var data, before customReportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &before)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !data.Organization.Equal(before.Organization) && data.Name.Equal(before.Name) && data.Fields.Equal(before.Fields) && data.TimeGranularity.Equal(before.TimeGranularity) {
		// Planning allows an in-place organization change only when both values
		// resolve to the same scope. There is no report change to send to the API.
		before.Organization = data.Organization
		resp.Diagnostics.Append(resp.State.Set(ctx, &before)...)
		return
	}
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
	client, err := r.provider.Client(ctx, parts[0])
	if err != nil {
		resp.Diagnostics.AddError("Error getting client", err.Error())
		return
	}
	result, err := client.Schemas.GetCustomReport(ctx, parts[1], parts[2])
	if err != nil {
		resp.Diagnostics.AddError("Error reading custom report", err.Error())
		return
	}
	report := result.GetData()
	if pointer.GetString(report.GetConnectionID()) != uuid.MustParse(parts[1]).String() {
		resp.Diagnostics.AddError("Cannot import custom report through a shared connection", "Use the owning connection ID returned by the custom report API. Terraform cannot update or delete the report through a shared connection.")
		return
	}
	if pointer.GetString(report.GetTimeField()) != "" {
		datasets, err := client.Schemas.ListCustomReportDatasets(ctx, parts[1])
		if err != nil {
			resp.Diagnostics.AddError("Error checking custom report time options", err.Error())
			return
		}
		if !CustomReportTimeIsInferable(report, datasets.GetData()) {
			resp.Diagnostics.AddError("Cannot import custom report time settings", "Terraform cannot reproduce the report's stored time field from its granularity. If the field matches a unique granularity, update the existing report through the REST API to set that granularity, then retry the import. Otherwise, continue managing the report through the REST API.")
			return
		}
	}
	org := parts[0]
	if org == providerclient.DefaultOrganization {
		id, err := r.defaultOrganizationID(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Error resolving default organization", err.Error())
			return
		}
		org = id.String()
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), org)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("connection_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

// CustomReportTimeIsInferable reports whether the API can reproduce a stored
// report's time field when Terraform sends only its granularity.
func CustomReportTimeIsInferable(report *polytomic.CustomReportResponse, datasets []*polytomic.CustomReportDataset) bool {
	i := slices.IndexFunc(datasets, func(dataset *polytomic.CustomReportDataset) bool {
		return pointer.GetString(dataset.GetID()) == pointer.GetString(report.GetDataset())
	})
	if i < 0 {
		return false
	}
	options := datasets[i].TimeOptions
	field, grain := pointer.GetString(report.TimeField), pointer.GetString(report.TimeGranularity)
	if grain == "" && len(options) != 1 {
		return false
	}
	matched := false
	for _, option := range options {
		candidate := pointer.GetString(option.GetField())
		if candidate == "" || pointer.GetString(option.GetGranularity()) != grain {
			continue
		}
		if candidate != field {
			return false
		}
		matched = true
	}
	return matched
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
	data.TimeGranularity = types.StringPointerValue(report.TimeGranularity)
	var diags diag.Diagnostics
	data.Fields, diags = types.ListValueFrom(ctx, types.StringType, report.Fields)
	diagnostics.Append(diags...)
	// Decode an omitted breakdowns array as an empty list.
	data.Breakdowns, diags = types.ListValueFrom(ctx, types.StringType, append([]string{}, report.Breakdowns...))
	diagnostics.Append(diags...)
}
