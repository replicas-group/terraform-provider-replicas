package provider

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type environmentResource struct{ client *client }
type environmentModel struct {
	ID            types.String         `tfsdk:"id"`
	Name          types.String         `tfsdk:"name"`
	Description   types.String         `tfsdk:"description"`
	Parent        types.String         `tfsdk:"source_environment_id"`
	Configuration jsontypes.Normalized `tfsdk:"configuration"`
	InSync        types.Bool           `tfsdk:"in_sync"`
}

func (r *environmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}
func (r *environmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "A team environment and its configuration. Destroy deletes the environment. Configuration is stored in Terraform state; use requiredSecrets for secret references.", Attributes: map[string]schema.Attribute{
		"id":                    schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"name":                  schema.StringAttribute{Required: true},
		"description":           schema.StringAttribute{Optional: true},
		"source_environment_id": schema.StringAttribute{Optional: true, Description: "Parent environment ID. Changing it replaces the environment.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"configuration":         schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{}, Description: "Environment settings encoded with jsonencode(), using the same keys as the YAML/JSON environment block, without the outer environment wrapper. Store secret values separately in Replicas."},
		"in_sync":               schema.BoolAttribute{Computed: true, Description: "Whether the declaration matches current managed settings and requirements. A plan repairs drift when false."},
	}}
}
func (r *environmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *environmentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data environmentModel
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
	if !data.Configuration.IsUnknown() && !data.Configuration.IsNull() {
		var config map[string]json.RawMessage
		if err := json.Unmarshal([]byte(data.Configuration.ValueString()), &config); err != nil || config == nil {
			resp.Diagnostics.AddAttributeError(path.Root("configuration"), "Invalid configuration", "Provide a JSON object using jsonencode().")
			return
		}
		if _, wrapped := config["environment"]; wrapped {
			resp.Diagnostics.AddAttributeError(path.Root("configuration"), "Unexpected environment wrapper", "Pass the environment object itself, without an outer environment key.")
		}
		if _, nested := config["automations"]; nested {
			resp.Diagnostics.AddAttributeError(path.Root("configuration"), "Automations are managed separately", "Declare automations with the replicas_automation resource, as a sibling of the environment, instead of inside its configuration.")
		}
	}
}
func (r *environmentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var data environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("in_sync"), true)...)
	if data.Configuration.IsUnknown() {
		return
	}
	if _, err := r.client.request(ctx, "POST", "/v1/environment-config/validate", map[string]any{"environment": json.RawMessage(data.Configuration.ValueString())}, nil); err != nil {
		resp.Diagnostics.AddError("Invalid or unavailable environment configuration", err.Error())
		return
	}
	if data.ID.IsUnknown() || data.ID.IsNull() {
		return
	}
	if !req.State.Raw.IsNull() {
		var prior environmentModel
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() || !prior.Parent.Equal(data.Parent) {
			return
		}
	}
	var source sourceResponse
	if _, err := r.client.request(ctx, "GET", "/v1/environments/"+data.ID.ValueString()+"/config-source", nil, &source); err != nil {
		resp.Diagnostics.AddError("Cannot read configuration source", err.Error())
		return
	}
	if source.Source != nil && source.Source.Kind == "git" {
		resp.Diagnostics.AddError("Environment is managed by Git", "Disconnect the Git configuration source before managing this environment with Terraform.")
		return
	}
	p, err := r.client.preview(ctx, data.ID.ValueString(), data.Configuration.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot preview configuration", err.Error())
		return
	}
	if len(p.MissingSecrets) > 0 {
		resp.Diagnostics.AddWarning("Required secrets are missing", "Store these secrets in Replicas before applying: "+strings.Join(p.MissingSecrets, ", "))
	}
	if len(p.Blockers) > 0 {
		resp.Diagnostics.AddError("Configuration cannot be applied", strings.Join(p.Blockers, "\n"))
		return
	}
}
func (r *environmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var created environmentResponse
	_, err := r.client.request(ctx, "POST", "/v1/environments", map[string]any{"name": data.Name.ValueString(), "description": data.Description.ValueStringPointer(), "source_environment_id": data.Parent.ValueStringPointer(), "scope": "org"}, &created)
	if err != nil {
		resp.Diagnostics.AddError("Cannot create environment", err.Error())
		return
	}
	data.ID = types.StringValue(created.Environment.ID)
	data.InSync = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	p, err := r.client.preview(ctx, data.ID.ValueString(), data.Configuration.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Environment created; configuration not applied", err.Error())
		return
	}
	if !r.apply(ctx, &data, p.Fingerprint, &resp.Diagnostics) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *environmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var result environmentResponse
	status, err := r.client.request(ctx, "GET", "/v1/environments/"+data.ID.ValueString(), nil, &result)
	if status == 404 {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot read environment", err.Error())
		return
	}

	data.Name = types.StringValue(result.Environment.Name)
	data.Description = types.StringPointerValue(result.Environment.Description)
	data.Parent = types.StringPointerValue(result.Environment.Parent)
	importing := data.Configuration.IsNull()
	if importing {
		var exported definitionResponse
		if _, err := r.client.request(ctx, "GET", "/v1/environments/"+data.ID.ValueString()+"/config-source/export", nil, &exported); err != nil {
			resp.Diagnostics.AddError("Cannot export environment settings", err.Error())
			return
		}
		data.Configuration = jsontypes.NewNormalizedValue(string(exported.Environment))
		for _, warning := range exported.Warnings {
			resp.Diagnostics.AddWarning("Existing settings left unmanaged", warning)
		}
	}
	var definition definitionResponse
	if _, err = r.client.request(ctx, "GET", "/v1/environments/"+data.ID.ValueString()+"/config-source/definition", nil, &definition); err != nil {
		resp.Diagnostics.AddError("Cannot read applied configuration", err.Error())
		return
	}
	data.InSync = types.BoolValue(false)
	if len(definition.Environment) > 0 && string(definition.Environment) != "null" {
		// Preserve configured JSON when server parsing adds defaults inside MCP definitions.
		config := string(definition.Environment)
		if !data.Configuration.IsNull() && !data.Configuration.IsUnknown() {
			config = data.Configuration.ValueString()
		}
		p, err := r.client.preview(ctx, data.ID.ValueString(), config)
		if err != nil {
			resp.Diagnostics.AddError("Cannot check configuration drift", err.Error())
			return
		}
		data.InSync = types.BoolValue(len(p.Changes) == 0 && !p.SourceChanged && len(p.MissingSecrets) == 0 && len(p.Blockers) == 0)
		if p.SourceChanged && !importing {
			data.Configuration = jsontypes.NewNormalizedValue(string(definition.Environment))
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *environmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.preview(ctx, data.ID.ValueString(), data.Configuration.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot preview configuration", err.Error())
		return
	}
	if !r.apply(ctx, &data, p.Fingerprint, &resp.Diagnostics) {
		return
	}
	_, err = r.client.request(ctx, "PATCH", "/v1/environments/"+data.ID.ValueString(), map[string]any{"name": data.Name.ValueString(), "description": data.Description.ValueStringPointer()}, nil)
	if err != nil {
		resp.Diagnostics.AddError("Configuration applied; metadata update failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *environmentResource) apply(ctx context.Context, data *environmentModel, fingerprint string, diagnostics *diag.Diagnostics) bool {
	_, err := r.client.request(ctx, "POST", "/v1/environments/"+data.ID.ValueString()+"/config-source", map[string]any{"file": configFile(data.Configuration.ValueString()), "fingerprint": fingerprint}, nil)
	if err != nil {
		diagnostics.AddError("Cannot apply configuration", err.Error()+". Preview again if the environment changed, and ensure required secrets and plugins are available.")
		return false
	}
	data.InSync = types.BoolValue(true)
	return true
}
func (r *environmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	status, err := r.client.request(ctx, "DELETE", "/v1/environments/"+data.ID.ValueString(), nil, nil)
	if err != nil && status != 404 {
		resp.Diagnostics.AddError("Cannot delete environment", err.Error())
	}
}
func (r *environmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
