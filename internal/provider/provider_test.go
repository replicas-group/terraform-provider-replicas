package provider

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func configuredClient(t *testing.T, endpoint string) *client {
	t.Helper()
	p := New("test")()
	var schemaResp provider.SchemaResponse
	p.Schema(context.Background(), provider.SchemaRequest{}, &schemaResp)
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"api_key":  tftypes.String,
		"endpoint": tftypes.String,
	}}
	raw := tftypes.NewValue(objType, map[string]tftypes.Value{
		"api_key":  tftypes.NewValue(tftypes.String, "test-key"),
		"endpoint": tftypes.NewValue(tftypes.String, endpoint),
	})
	var resp provider.ConfigureResponse
	p.Configure(context.Background(), provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected configure error: %v", resp.Diagnostics)
	}
	return resp.ResourceData.(*client)
}

func TestProviderTransportRequiresTLS13(t *testing.T) {
	tls12Server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	tls12Server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12}
	tls12Server.StartTLS()
	defer tls12Server.Close()

	c := configuredClient(t, tls12Server.URL)
	transport := c.http.Transport.(*http.Transport)
	if transport.TLSClientConfig == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("expected MinVersion TLS 1.3, got %v", transport.TLSClientConfig)
	}
	transport.TLSClientConfig.RootCAs = tls12Server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs

	if _, err := c.http.Get(tls12Server.URL); err == nil {
		t.Fatal("expected TLS 1.2-only server to be rejected")
	}

	tls13Server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	tls13Server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	tls13Server.StartTLS()
	defer tls13Server.Close()

	c13 := configuredClient(t, tls13Server.URL)
	c13.http.Transport.(*http.Transport).TLSClientConfig.RootCAs = tls13Server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	res, err := c13.http.Get(tls13Server.URL)
	if err != nil {
		t.Fatalf("expected TLS 1.3 server to succeed, got: %v", err)
	}
	res.Body.Close()
	if res.TLS == nil || res.TLS.Version != tls.VersionTLS13 {
		t.Fatalf("expected negotiated TLS 1.3, got %v", res.TLS)
	}

	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer httpServer.Close()
	cHTTP := configuredClient(t, httpServer.URL)
	res, err = cHTTP.http.Get(httpServer.URL)
	if err != nil {
		t.Fatalf("expected loopback HTTP to succeed, got: %v", err)
	}
	res.Body.Close()
}
