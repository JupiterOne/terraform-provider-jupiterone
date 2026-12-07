package jupiterone

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Khan/genqlient/graphql"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/jupiterone/terraform-provider-jupiterone/jupiterone/internal/client"
)

type ControlModel struct {
	Id               types.String `tfsdk:"id"`
	SourceId         types.String `tfsdk:"source_id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	ResourceGroupId  types.String `tfsdk:"resource_group_id"`
	State            types.String `tfsdk:"state"`
	Identifier       types.String `tfsdk:"identifier"`
	Catalog          types.String `tfsdk:"catalog"`
	Owner            types.String `tfsdk:"owner"`
	Owners           types.List   `tfsdk:"owners"`
	Remediation      types.String `tfsdk:"remediation"`
	ExceptionProcess types.String `tfsdk:"exception_process"`
	MitreTechnique   types.String `tfsdk:"mitre_technique"`
	RequirementIds   types.List   `tfsdk:"requirement_ids"`
}

// mitreTechniquePattern mirrors the server-side validation for MITRE ATT&CK
// technique IDs: a technique such as T1078, optionally with a sub-technique
// such as T1059.001. Validating here turns a server-side 400 into a
// plan-time error.
var mitreTechniquePattern = regexp.MustCompile(`^T\d{4}(\.\d{3})?$`)

const maxControlOwners = 10

var _ resource.Resource = &ControlResource{}
var _ resource.ResourceWithConfigure = &ControlResource{}
var _ resource.ResourceWithImportState = &ControlResource{}
var _ resource.ResourceWithModifyPlan = &ControlResource{}

type ControlResource struct {
	version string
	qlient  graphql.Client
}

func NewControlResource() resource.Resource {
	return &ControlResource{}
}

// Metadata implements resource.Resource
func (*ControlResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_control"
}

// Configure implements resource.ResourceWithConfigure
func (r *ControlResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	p, ok := req.ProviderData.(*JupiterOneProvider)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected JupiterOneProvider, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.version = p.version
	r.qlient = p.Qlient
}

// Schema implements resource.Resource
func (*ControlResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A custom control.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"source_id": schema.StringAttribute{
				Computed:    true,
				Description: "The stable source ID of the control. Set it as a control's `sourceId` in framework JSON so a framework import links this control instead of creating a duplicate.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the control",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "Description of the control",
			},
			"resource_group_id": schema.StringAttribute{
				Optional:    true,
				Description: "The resource group ID to scope the control to",
			},
			"state": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The lifecycle state of the control. Must be DRAFT or LIVE on creation; can be transitioned to REVIEW or RETIRED via update.",
				Validators: []validator.String{
					stringvalidator.OneOf("DRAFT", "LIVE", "REVIEW", "RETIRED"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"identifier": schema.StringAttribute{
				Optional:    true,
				Description: "An identifier for the control used for sorting (e.g. IDAM3.5)",
			},
			"catalog": schema.StringAttribute{
				Optional:    true,
				Description: "The catalog this control belongs to (e.g. CIS Controls v8)",
			},
			"owner": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The first owner of the control, represented by a user email, kept for backward compatibility. Conflicts with `owners`; when `owners` is set, this is its first entry. Setting `owner` alone makes that user the only owner.",
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("owners")),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owners": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Up to 10 owners of the control, represented by user emails. The first is also exposed as `owner` for backward compatibility. When set, the list is authoritative and `[]` removes every owner; when neither `owners` nor `owner` is set, Terraform leaves owners set elsewhere untouched.",
				Validators: []validator.List{
					listvalidator.ConflictsWith(path.MatchRoot("owner")),
					listvalidator.SizeAtMost(maxControlOwners),
					uniqueIgnoringCase{},
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"remediation": schema.StringAttribute{
				Optional:    true,
				Description: "Remediation steps in markdown format",
			},
			"exception_process": schema.StringAttribute{
				Optional:    true,
				Description: "Exception process in markdown format",
			},
			"mitre_technique": schema.StringAttribute{
				Optional:    true,
				Description: "The MITRE ATT&CK technique ID this control relates to, e.g. T1078 or the sub-technique T1059.001",
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						mitreTechniquePattern,
						"must be a MITRE ATT&CK technique ID, e.g. T1078 or T1059.001",
					),
				},
			},
			"requirement_ids": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Control framework requirement IDs this control satisfies. A control can satisfy requirements in several frameworks. When set, the list is authoritative; when unset, Terraform leaves requirement links made elsewhere, such as by a framework import, untouched.",
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// ImportState implements resource.ResourceWithImportState
func (*ControlResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan derives whichever of owner and owners is not configured from the other.
func (*ControlResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var owner types.String
	var owners types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("owner"), &owner)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("owners"), &owners)...)
	if resp.Diagnostics.HasError() {
		return
	}

	switch {
	case !owners.IsNull():
		planOwner := types.StringUnknown()
		if !owners.IsUnknown() {
			var elems []types.String
			resp.Diagnostics.Append(owners.ElementsAs(ctx, &elems, false)...)
			planOwner = types.StringNull()
			if len(elems) > 0 {
				planOwner = elems[0]
			}
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("owner"), planOwner)...)
	case !owner.IsNull():
		planOwners := types.ListUnknown(types.StringType)
		if !owner.IsUnknown() {
			planOwners = types.ListValueMust(types.StringType, []attr.Value{owner})
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("owners"), planOwners)...)
	}
}

// Create implements resource.Resource
func (r *ControlResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *ControlModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	desiredState := data.State.ValueString()

	var initialState client.InitialControlState
	switch desiredState {
	case "DRAFT":
		initialState = client.InitialControlStateDraft
	default:
		initialState = client.InitialControlStateLive
	}

	requirementIds := make([]string, 0)
	if !data.RequirementIds.IsNull() && !data.RequirementIds.IsUnknown() {
		resp.Diagnostics.Append(data.RequirementIds.ElementsAs(ctx, &requirementIds, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	var owners []client.ControlOwnerInput
	if !data.Owners.IsUnknown() {
		var diags diag.Diagnostics
		owners, diags = controlOwnerInputs(ctx, data.Owners)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	created, err := client.CreateControl(ctx, r.qlient, client.CreateControlInput{
		Name:             data.Name.ValueString(),
		Description:      data.Description.ValueString(),
		ResourceGroupId:  data.ResourceGroupId.ValueString(),
		State:            initialState,
		Identifier:       data.Identifier.ValueString(),
		Catalog:          data.Catalog.ValueString(),
		Owners:           owners,
		Remediation:      data.Remediation.ValueString(),
		ExceptionProcess: data.ExceptionProcess.ValueString(),
		MitreTechnique:   data.MitreTechnique.ValueString(),
		RequirementIds:   requirementIds,
	})

	if err != nil {
		resp.Diagnostics.AddError("failed to create control", err.Error())
		return
	}

	data.Id = types.StringValue(created.CreateControl.Id)
	data.SourceId = types.StringValue(created.CreateControl.SourceId)
	data.State = types.StringValue(string(created.CreateControl.State))
	resp.Diagnostics.Append(setControlOwners(ctx, data, created.CreateControl.Owners, created.CreateControl.Owner)...)
	if data.RequirementIds.IsUnknown() {
		data.RequirementIds = types.ListValueMust(types.StringType, nil)
	}

	tflog.Trace(ctx, "Created control",
		map[string]interface{}{"name": data.Name, "id": data.Id})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete implements resource.Resource
func (r *ControlResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ControlModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := client.DeleteControl(ctx, r.qlient, client.DeleteControlInput{Id: data.Id.ValueString()}); err != nil {
		resp.Diagnostics.AddError("failed to delete control", err.Error())
	}
}

// Read implements resource.Resource
func (r *ControlResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ControlModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	result, err := client.GetControlById(ctx, r.qlient, data.Id.ValueString())
	if err != nil {
		if strings.Contains(err.Error(), "Could not find") || strings.Contains(err.Error(), "not found") {
			resp.State.RemoveResource(ctx)
		} else {
			resp.Diagnostics.AddError("failed to find control", err.Error())
		}
		return
	}
	c := result.Control

	requirementIds, err := r.readRequirementIds(ctx, data.Id.ValueString(), result.ControlRequirements)
	if err != nil {
		resp.Diagnostics.AddError("failed to read control requirements", err.Error())
		return
	}

	var priorRequirementIds []string
	if !data.RequirementIds.IsNull() && !data.RequirementIds.IsUnknown() {
		resp.Diagnostics.Append(data.RequirementIds.ElementsAs(ctx, &priorRequirementIds, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	ordered, diags := types.ListValueFrom(ctx, types.StringType, orderRequirementIds(priorRequirementIds, requirementIds))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.RequirementIds = ordered

	data.SourceId = types.StringValue(c.SourceId)
	data.Name = types.StringValue(c.Name)
	if c.Description != "" || !data.Description.IsNull() {
		data.Description = types.StringValue(c.Description)
	}
	if c.ResourceGroupId != "" || !data.ResourceGroupId.IsNull() {
		data.ResourceGroupId = types.StringValue(c.ResourceGroupId)
	}
	data.State = types.StringValue(string(c.State))
	if c.Identifier != "" || !data.Identifier.IsNull() {
		data.Identifier = types.StringValue(c.Identifier)
	}
	if c.Catalog != "" || !data.Catalog.IsNull() {
		data.Catalog = types.StringValue(c.Catalog)
	}
	resp.Diagnostics.Append(setControlOwners(ctx, &data, c.Owners, c.Owner)...)
	if c.Remediation != "" || !data.Remediation.IsNull() {
		data.Remediation = types.StringValue(c.Remediation)
	}
	if c.ExceptionProcess != "" || !data.ExceptionProcess.IsNull() {
		data.ExceptionProcess = types.StringValue(c.ExceptionProcess)
	}
	if c.MitreTechnique != "" || !data.MitreTechnique.IsNull() {
		data.MitreTechnique = types.StringValue(c.MitreTechnique)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update implements resource.Resource
func (r *ControlResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *ControlModel
	var state ControlModel
	var configuredRequirementIds types.List

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("requirement_ids"), &configuredRequirementIds)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var requirementIdsUpdate *client.ListUpdateInput
	if !configuredRequirementIds.IsNull() && !data.RequirementIds.IsUnknown() {
		requirementIds := make([]string, 0)
		resp.Diagnostics.Append(data.RequirementIds.ElementsAs(ctx, &requirementIds, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		requirementIdsUpdate = &client.ListUpdateInput{Set: requirementIds}
	}

	// A nil MitreTechnique serialises as an explicit null, which the API treats
	// as "unset". An empty string would fail server-side format validation, and
	// omitting the field would preserve the previous value, so removing the
	// attribute from configuration has to send null to converge.
	var mitreTechnique *string
	if !data.MitreTechnique.IsNull() && data.MitreTechnique.ValueString() != "" {
		v := data.MitreTechnique.ValueString()
		mitreTechnique = &v
	}

	// owners is always sent and null clears it, so unmanaged owners are re-sent as they are now.
	var owners []client.ControlOwnerInput
	if data.Owners.IsUnknown() {
		current, err := client.GetControlById(ctx, r.qlient, data.Id.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("failed to read control owners", err.Error())
			return
		}
		owners = toControlOwnerInputs(controlOwnerEmails(current.Control.Owners, current.Control.Owner))
	} else {
		var diags diag.Diagnostics
		owners, diags = controlOwnerInputs(ctx, data.Owners)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	updated, err := client.UpdateControl(ctx, r.qlient, client.UpdateControlInput{
		Id:               data.Id.ValueString(),
		Name:             data.Name.ValueString(),
		Description:      data.Description.ValueString(),
		ResourceGroupId:  data.ResourceGroupId.ValueString(),
		Identifier:       data.Identifier.ValueString(),
		Catalog:          data.Catalog.ValueString(),
		Owners:           owners,
		Remediation:      data.Remediation.ValueString(),
		ExceptionProcess: data.ExceptionProcess.ValueString(),
		MitreTechnique:   mitreTechnique,
		RequirementIds:   requirementIdsUpdate,
	})

	if err != nil {
		resp.Diagnostics.AddError("failed to update control", err.Error())
		return
	}
	resp.Diagnostics.Append(setControlOwners(ctx, data, updated.UpdateControl.Owners, updated.UpdateControl.Owner)...)

	// State transitions require a separate API call.
	desiredState := data.State.ValueString()
	currentState := state.State.ValueString()
	if desiredState != "" && desiredState != currentState {
		transitioned, err := client.TransitionControlState(ctx, r.qlient, client.TransitionControlStateInput{
			ControlId:   data.Id.ValueString(),
			TargetState: client.ControlState(desiredState),
		})
		if err != nil {
			resp.Diagnostics.AddError("failed to transition control state", err.Error())
			return
		}
		data.State = types.StringValue(string(transitioned.TransitionControlState.State))
	}

	tflog.Trace(ctx, "Updated control",
		map[string]interface{}{"name": data.Name, "id": data.Id})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// readRequirementIds returns every linked requirement id, paging past the first page.
func (r *ControlResource) readRequirementIds(ctx context.Context, controlId string, first client.GetControlByIdControlRequirementsControlRequirementPage) ([]string, error) {
	ids := make([]string, 0, len(first.Items))
	for _, item := range first.Items {
		ids = append(ids, item.Id)
	}

	hasNextPage, cursor := first.PageInfo.HasNextPage, first.PageInfo.EndCursor
	for hasNextPage && cursor != "" {
		page, err := client.GetControlRequirementsPage(ctx, r.qlient, controlId, cursor)
		if err != nil {
			return nil, err
		}
		for _, item := range page.ControlRequirements.Items {
			ids = append(ids, item.Id)
		}
		hasNextPage, cursor = page.ControlRequirements.PageInfo.HasNextPage, page.ControlRequirements.PageInfo.EndCursor
	}

	return ids, nil
}

// orderRequirementIds keeps prior order for surviving ids and appends new ids sorted.
func orderRequirementIds(prior, actual []string) []string {
	remaining := make(map[string]bool, len(actual))
	for _, id := range actual {
		remaining[id] = true
	}

	ordered := make([]string, 0, len(actual))
	for _, id := range prior {
		if remaining[id] {
			ordered = append(ordered, id)
			delete(remaining, id)
		}
	}

	added := make([]string, 0, len(remaining))
	for id := range remaining {
		added = append(added, id)
	}
	sort.Strings(added)

	return append(ordered, added...)
}

// controlOwnerEmails falls back to owner for responses that predate owners.
func controlOwnerEmails(owners []client.ControlOwner, owner string) []string {
	if owners == nil && owner != "" {
		return []string{owner}
	}
	emails := make([]string, 0, len(owners))
	for _, o := range owners {
		if o.Type == client.ControlOwnerTypeUser {
			emails = append(emails, o.Value)
		}
	}
	return emails
}

func toControlOwnerInputs(emails []string) []client.ControlOwnerInput {
	inputs := make([]client.ControlOwnerInput, 0, len(emails))
	for _, email := range emails {
		inputs = append(inputs, client.ControlOwnerInput{Type: client.ControlOwnerTypeUser, Value: email})
	}
	return inputs
}

func controlOwnerInputs(ctx context.Context, owners types.List) ([]client.ControlOwnerInput, diag.Diagnostics) {
	emails := make([]string, 0)
	diags := owners.ElementsAs(ctx, &emails, false)
	return toControlOwnerInputs(emails), diags
}

func setControlOwners(ctx context.Context, data *ControlModel, owners []client.ControlOwner, owner string) diag.Diagnostics {
	emails := controlOwnerEmails(owners, owner)
	list, diags := types.ListValueFrom(ctx, types.StringType, emails)
	data.Owners = list
	data.Owner = types.StringNull()
	if len(emails) > 0 {
		data.Owner = types.StringValue(emails[0])
	}
	return diags
}

type uniqueIgnoringCase struct{}

var _ validator.List = uniqueIgnoringCase{}

func (uniqueIgnoringCase) Description(context.Context) string {
	return "values must be unique, ignoring case"
}

func (v uniqueIgnoringCase) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (uniqueIgnoringCase) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var elems []types.String
	resp.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &elems, false)...)
	seen := make(map[string]bool, len(elems))
	for i, e := range elems {
		if e.IsNull() || e.IsUnknown() {
			continue
		}
		key := strings.ToLower(e.ValueString())
		if seen[key] {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Duplicate owner",
				fmt.Sprintf("%q duplicates an earlier owner; owners must be unique, ignoring case.", e.ValueString()))
		}
		seen[key] = true
	}
}
