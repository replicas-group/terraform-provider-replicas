package provider

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type replicasProvider struct{ version string }
type providerModel struct {
	APIKey   types.String `tfsdk:"api_key"`
	Endpoint types.String `tfsdk:"endpoint"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &replicasProvider{version: version} }
}
func (p *replicasProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "replicas"
	resp.Version = p.version
}
func (p *replicasProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{Attributes: map[string]schema.Attribute{
		"api_key":  schema.StringAttribute{Optional: true, Sensitive: true, Description: "Organization API key. Defaults to REPLICAS_API_KEY."},
		"endpoint": schema.StringAttribute{Optional: true, Description: "API base URL. Defaults to REPLICAS_ENDPOINT or https://api.replicas.dev."},
	}}
}
func (p *replicasProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.APIKey.IsUnknown() || config.Endpoint.IsUnknown() {
		resp.Diagnostics.AddError("Unknown provider configuration", "API key and endpoint must be known before planning.")
		return
	}
	key := os.Getenv("REPLICAS_API_KEY")
	if !config.APIKey.IsNull() {
		key = config.APIKey.ValueString()
	}
	endpoint := os.Getenv("REPLICAS_ENDPOINT")
	if !config.Endpoint.IsNull() {
		endpoint = config.Endpoint.ValueString()
	}
	if endpoint == "" {
		endpoint = "https://api.replicas.dev"
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		resp.Diagnostics.AddError("Invalid API endpoint", "Use an HTTPS URL, or HTTP on localhost for development.")
		return
	}
	if key == "" {
		resp.Diagnostics.AddError("Missing API key", "Set REPLICAS_API_KEY or the provider api_key attribute.")
		return
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13}
	c := &client{endpoint: strings.TrimRight(endpoint, "/"), key: key, http: &http.Client{Timeout: 90 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	resp.ResourceData = c
}
func (p *replicasProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &environmentResource{} },
		func() resource.Resource { return &automationResource{} },
	}
}
func (p *replicasProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }
