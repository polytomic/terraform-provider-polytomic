package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	ptclient "github.com/polytomic/polytomic-go/v25/client"
	"github.com/polytomic/terraform-provider-polytomic/internal/providerclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProviderUserAgent(t *testing.T) {
	const orgID = "6b9bf586-5c15-46d9-aa06-31eeb6f07195"
	for _, env := range []string{
		providerclient.PolytomicAPIKey,
		providerclient.PolytomicPartnerKey,
		providerclient.PolytomicDeploymentKey,
	} {
		t.Setenv(env, "")
	}
	for _, version := range []struct{ name, value, want string }{
		{"release", "1.2.3", "polytomic-terraform-provider/1.2.3"},
		{"prerelease", "1.2.3-rc.1", "polytomic-terraform-provider/1.2.3-rc.1"},
		{"dev", "dev", "polytomic-terraform-provider/dev"},
		{"unset", "", "polytomic-terraform-provider/dev"},
	} {
		for _, auth := range []struct {
			name, attribute, org string
			partner              bool
		}{
			{name: "api", attribute: "api_key"},
			{name: "api scoped", attribute: "api_key", org: orgID},
			{name: "partner scoped", attribute: "partner_key", org: orgID},
			{name: "deployment scoped", attribute: "deployment_api_key", org: orgID},
			{name: "partner global", attribute: "partner_key", partner: true},
			{name: "deployment global", attribute: "deployment_api_key", partner: true},
		} {
			t.Run(version.name+"/"+auth.name, func(t *testing.T) {
				headers := make(chan http.Header, 2)
				api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					headers <- r.Header.Clone()
					assert.Equal(t, "/api/me", r.URL.Path)
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"data":{"id":"user-1","organization_id":%q}}`, orgID)
				}))
				defer api.Close()

				p := New(version.value)()
				var schema provider.SchemaResponse
				p.Schema(t.Context(), provider.SchemaRequest{}, &schema)
				config, err := json.Marshal(map[string]string{"deployment_url": api.URL, auth.attribute: "test-key"})
				require.NoError(t, err)
				raw, err := tftypes.ValueFromJSON(config, schema.Schema.Type().TerraformType(t.Context()))
				require.NoError(t, err)
				var resp provider.ConfigureResponse
				p.Configure(t.Context(), provider.ConfigureRequest{Config: tfsdk.Config{Raw: raw, Schema: schema.Schema}}, &resp)
				require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
				clients := resp.ResourceData.(*providerclient.Provider)
				var client *ptclient.Client
				if auth.partner {
					client, err = clients.PartnerClient()
				} else {
					client, err = clients.Client(t.Context(), auth.org)
				}
				require.NoError(t, err)
				_, err = client.Identity.Get(t.Context())
				require.NoError(t, err)
				close(headers)
				for header := range headers {
					assert.Equal(t, []string{version.want}, header.Values("User-Agent"))
					if auth.org != "" && auth.attribute != "api_key" {
						request := &http.Request{Header: header}
						username, password, ok := request.BasicAuth()
						assert.True(t, ok)
						assert.Equal(t, orgID, username)
						assert.Equal(t, "test-key", password)
					} else {
						assert.Equal(t, "Bearer test-key", header.Get("Authorization"))
					}
					assert.Equal(t, "2025-09-18", header.Get("X-Polytomic-Version"))
				}
			})
		}
	}
}

func testAccPreCheck(t *testing.T) {
	TestAccPreCheck(t)
}

func testClient(t *testing.T, org string) *ptclient.Client {
	t.Helper()

	provider, err := providerclient.NewClientProvider(
		providerclient.OptionsFromEnv(),
	)
	require.NoError(t, err)
	c, err := provider.Client(t.Context(), org)
	require.NoError(t, err)
	return c
}

func testPartnerClient(t *testing.T) *ptclient.Client {
	t.Helper()

	provider, err := providerclient.NewClientProvider(
		providerclient.OptionsFromEnv(),
	)
	require.NoError(t, err)
	c, err := provider.PartnerClient()
	require.NoError(t, err)
	return c
}
