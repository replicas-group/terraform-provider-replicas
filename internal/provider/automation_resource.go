package provider

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type automationResource struct{ client *client }
type automationModel struct {
	ID                       types.String         `tfsdk:"id"`
	EnvironmentID            types.String         `tfsdk:"environment_id"`
	Name                     types.String         `tfsdk:"name"`
	Description              types.String         `tfsdk:"description"`
	Enabled                  types.Bool           `tfsdk:"enabled"`
	Prompt                   types.String         `tfsdk:"prompt"`
	Triggers                 jsontypes.Normalized `tfsdk:"triggers"`
	DebounceSeconds          types.Int64          `tfsdk:"debounce_seconds"`
	GithubCheckNames         types.List           `tfsdk:"github_check_names"`
	WorkspaceSize            types.String         `tfsdk:"workspace_size"`
	WorkspaceLifecyclePolicy types.String         `tfsdk:"workspace_lifecycle_policy"`
	WorkspaceAutoStopMinutes types.Int64          `tfsdk:"workspace_auto_stop_minutes"`
	ReuseWorkspace           types.Bool           `tfsdk:"reuse_workspace"`
	MaxRuns                  types.Int64          `tfsdk:"max_runs"`
	AgentProvider            types.String         `tfsdk:"agent_provider"`
	Model                    types.String         `tfsdk:"model"`
	ThinkingLevel            types.String         `tfsdk:"thinking_level"`
	GoalMode                 types.Bool           `tfsdk:"goal_mode"`
	FastMode                 types.Bool           `tfsdk:"fast_mode"`
}

func (r *automationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_automation"
}
func (r *automationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "An automation that runs an agent on a schedule or an event. Destroy deletes it and its run history.", Attributes: map[string]schema.Attribute{
		"id":             schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"environment_id": schema.StringAttribute{Optional: true, Computed: true, Description: "Environment the runs use. Required when creating; changing it moves later runs.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"name":           schema.StringAttribute{Required: true},
		"description":    schema.StringAttribute{Optional: true},
		"enabled":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether the automation runs. A disabled automation keeps its triggers without firing them."},
		"prompt":         schema.StringAttribute{Required: true, Description: "Instructions each run starts with."},
		"triggers":       schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{}, Description: "Triggers encoded with jsonencode(), using the same { type, config } shapes as the API."},
		"debounce_seconds": schema.Int64Attribute{Optional: true, Computed: true, Description: "Run once for a burst of events after waiting this long.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
		"github_check_names": schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Checks a pull request run waits for. Needs a pull_request.opened or pull_request.synchronize trigger.",
			Default: listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))},
		"workspace_size": schema.StringAttribute{Optional: true, Computed: true, Description: "Workspace size for each run.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"workspace_lifecycle_policy": schema.StringAttribute{Optional: true, Computed: true, Description: "What happens to the run workspace when it finishes.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"workspace_auto_stop_minutes": schema.Int64Attribute{Optional: true, Description: "Minutes before an idle run workspace stops."},
		"reuse_workspace":             schema.BoolAttribute{Optional: true, Computed: true, Description: "Send every run to one workspace instead of a new one per run.", PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}},
		"max_runs":                    schema.Int64Attribute{Optional: true, Description: "Stop and delete the automation after this many runs. Omit for unlimited."},
		"agent_provider":              schema.StringAttribute{Optional: true, Description: "Coding agent for each run, such as claude or codex."},
		"model":                       schema.StringAttribute{Optional: true, Description: "Model for each run. Needs agent_provider."},
		"thinking_level":              schema.StringAttribute{Optional: true, Description: "Reasoning effort for each run."},
		"goal_mode":                   schema.BoolAttribute{Optional: true, Description: "Run in goal mode."},
		"fast_mode":                   schema.BoolAttribute{Optional: true, Description: "Run in fast mode."},
	}}
}
func (r *automationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider client", "Expected the Replicas API client.")
		return
	}
	r.client = c
}
func (r *automationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data automationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !data.Name.IsUnknown() && (strings.TrimSpace(data.Name.ValueString()) != data.Name.ValueString() || data.Name.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid name", "Provide a nonempty name without surrounding whitespace.")
	}
	if !data.Description.IsUnknown() && !data.Description.IsNull() && (data.Description.ValueString() != strings.TrimSpace(data.Description.ValueString()) || data.Description.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid description", "Omit description or provide a nonempty value without surrounding whitespace.")
	}
}
func (r *automationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data automationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diagnostics := data.body(ctx, false)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	var created automationResponse
	if _, err := r.client.request(ctx, "POST", "/v1/automations", body, &created); err != nil {
		resp.Diagnostics.AddError("Cannot create automation", err.Error())
		return
	}
	resp.Diagnostics.Append(data.fromRecord(ctx, created.Automation)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *automationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data automationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var result automationResponse
	status, err := r.client.request(ctx, "GET", "/v1/automations/"+data.ID.ValueString(), nil, &result)
	if status == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot read automation", err.Error())
		return
	}
	resp.Diagnostics.Append(data.fromRecord(ctx, result.Automation)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *automationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data automationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diagnostics := data.body(ctx, true)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	var updated automationResponse
	if _, err := r.client.request(ctx, "PATCH", "/v1/automations/"+data.ID.ValueString(), body, &updated); err != nil {
		resp.Diagnostics.AddError("Cannot update automation", err.Error())
		return
	}
	resp.Diagnostics.Append(data.fromRecord(ctx, updated.Automation)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *automationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data automationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	status, err := r.client.request(ctx, "DELETE", "/v1/automations/"+data.ID.ValueString(), nil, nil)
	if err != nil && status != 404 {
		resp.Diagnostics.AddError("Cannot delete automation", err.Error())
	}
}
func (r *automationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// body drops attributes no one set, and on update sends null for the ones a plan dropped so removing them in HCL clears them.
func (m *automationModel) body(ctx context.Context, clearing bool) (map[string]any, diag.Diagnostics) {
	body := map[string]any{
		"name": m.Name.ValueString(), "prompt": m.Prompt.ValueString(),
		"triggers": json.RawMessage(m.Triggers.ValueString()), "enabled": m.Enabled.ValueBool(),
	}
	if !m.EnvironmentID.IsNull() && !m.EnvironmentID.IsUnknown() {
		body["environment_id"] = m.EnvironmentID.ValueString()
	}
	put(body, "description", m.Description.ValueStringPointer(), clearing)
	put(body, "workspace_auto_stop_minutes", m.WorkspaceAutoStopMinutes.ValueInt64Pointer(), clearing)
	put(body, "max_runs", m.MaxRuns.ValueInt64Pointer(), clearing)
	put(body, "agent_provider", m.AgentProvider.ValueStringPointer(), clearing)
	put(body, "model", m.Model.ValueStringPointer(), clearing)
	put(body, "thinking_level", m.ThinkingLevel.ValueStringPointer(), clearing)
	put(body, "goal_mode", m.GoalMode.ValueBoolPointer(), clearing)
	put(body, "fast_mode", m.FastMode.ValueBoolPointer(), clearing)
	// An empty list clears the checks; a null one would fail validation.
	names := []string{}
	if !m.GithubCheckNames.IsNull() && !m.GithubCheckNames.IsUnknown() {
		if diagnostics := m.GithubCheckNames.ElementsAs(ctx, &names, false); diagnostics.HasError() {
			return nil, diagnostics
		}
	}
	body["github_check_names"] = names
	if !m.DebounceSeconds.IsNull() && !m.DebounceSeconds.IsUnknown() {
		body["debounce_seconds"] = m.DebounceSeconds.ValueInt64()
	}
	if !m.WorkspaceSize.IsNull() && !m.WorkspaceSize.IsUnknown() {
		body["workspace_size"] = m.WorkspaceSize.ValueString()
	}
	if !m.WorkspaceLifecyclePolicy.IsNull() && !m.WorkspaceLifecyclePolicy.IsUnknown() {
		body["workspace_lifecycle_policy"] = m.WorkspaceLifecyclePolicy.ValueString()
	}
	if !m.ReuseWorkspace.IsNull() && !m.ReuseWorkspace.IsUnknown() {
		body["reuse_workspace"] = m.ReuseWorkspace.ValueBool()
	}
	return body, nil
}

func put[T any](body map[string]any, key string, value *T, clearing bool) {
	if value == nil && !clearing {
		return
	}
	body[key] = value
}

func (m *automationModel) fromRecord(ctx context.Context, record automation) diag.Diagnostics {
	m.ID = types.StringValue(record.ID)
	m.EnvironmentID = types.StringValue(record.EnvironmentID)
	m.Name = types.StringValue(record.Name)
	m.Description = types.StringPointerValue(record.Description)
	m.Enabled = types.BoolValue(record.Enabled)
	m.Prompt = types.StringValue(record.Prompt)
	m.Triggers = jsontypes.NewNormalizedValue(string(record.Triggers))
	m.DebounceSeconds = types.Int64PointerValue(record.DebounceSeconds)
	m.WorkspaceSize = types.StringPointerValue(record.WorkspaceSize)
	m.WorkspaceLifecyclePolicy = types.StringValue(record.WorkspaceLifecyclePolicy)
	m.WorkspaceAutoStopMinutes = types.Int64PointerValue(record.WorkspaceAutoStopMinutes)
	m.ReuseWorkspace = types.BoolValue(record.ReuseWorkspace)
	m.MaxRuns = types.Int64PointerValue(record.MaxRuns)
	m.AgentProvider = types.StringPointerValue(record.AgentProvider)
	m.Model = types.StringPointerValue(record.Model)
	m.ThinkingLevel = types.StringPointerValue(record.ThinkingLevel)
	m.GoalMode = types.BoolPointerValue(record.GoalMode)
	m.FastMode = types.BoolPointerValue(record.FastMode)
	names := record.GithubCheckNames
	if names == nil {
		names = []string{}
	}
	list, diagnostics := types.ListValueFrom(ctx, types.StringType, names)
	m.GithubCheckNames = list
	return diagnostics
}
