package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/assert"
)

func TestCustomReportLifecycle(t *testing.T) {
	const (
		org      = "22c86135-fc64-4d26-8d32-c9c79079f070"
		otherOrg = "b13661d9-6d50-49c9-989a-4da7e75a6e92"
		conn     = "aab123aa-27f3-abc1-9999-abcde123a4aa"
		shared   = "aab123aa-27f3-abc1-9999-abcde123a4bb"
		other    = "aab123aa-27f3-abc1-9999-abcde123a4cc"
		id       = "4b43170b-9677-4132-82b2-5aaf04fa0dba"
		legacyID = "eab123aa-27f3-abc1-9999-abcde123a4aa"
		schemaID = "custom_report:campaign:original"
		newID    = "423f9371-bd9f-4e3e-acef-4cd2366ce539"
		newKey   = "custom_report_renamed_report"
		address  = "polytomic_custom_report.daily"
		connPath = "/api/connections/" + conn
		reports  = connPath + "/custom-reports"
	)
	var mu sync.Mutex
	var report map[string]any
	var createAttempts, updates int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/connections/"+other:
			user, _, ok := r.BasicAuth()
			assert.True(t, ok)
			assert.Equal(t, otherOrg, user)
			fmt.Fprintf(w, `{"data":{"organization_id":%q}}`, otherOrg)
		case r.Method == http.MethodGet && r.URL.Path == "/api/connections/"+shared:
			user, _, _ := r.BasicAuth()
			if user == "" {
				user = org
			}
			fmt.Fprintf(w, `{"data":{"organization_id":%q,"parent_connection_id":%q}}`, user, conn)
		case r.Method == http.MethodGet && (r.URL.Path == connPath || r.URL.Path == "/api/me"):
			fmt.Fprintf(w, `{"data":{"organization_id":%q}}`, org)
		case r.Method == http.MethodGet && r.URL.Path == "/api/connections/"+other+"/custom-reports/datasets":
			fmt.Fprint(w, `{"data":[{"id":"ad_performance","default":false}]}`)
		case r.Method == http.MethodGet && r.URL.Path == reports+"/datasets":
			fmt.Fprint(w, `{"data":[
				{"id":"ad_performance","default":true,"time_options":[{"field":"date","granularity":"day"},{"field":"date","granularity":"month"},{}]},
				{"id":"campaign","time_options":[{"field":"segments.date","granularity":"day"},{}]},
				{"id":"monitoring","time_options":[{"field":"interval_start"}]}
			]}`)
		case r.Method == http.MethodGet && r.URL.Path == reports+"/"+legacyID:
			fmt.Fprintf(w, `{"data":{"connection_id":%q,"id":%q,"schema_id":"legacy","dataset":"campaign","name":"Legacy daily report","fields":["metrics.clicks"],"time_field":"segments.date"}}`, conn, legacyID)
		case r.Method == http.MethodGet && r.URL.Path == "/api/connections/"+shared+"/custom-reports/"+id:
			fmt.Fprintf(w, `{"data":{"connection_id":%q,"id":%q,"schema_id":%q,"dataset":"ad_performance","name":"Shared totals","fields":["clicks"]}}`, conn, id, schemaID)
		case r.Method == http.MethodPost && r.URL.Path == reports:
			createAttempts++
			if createAttempts == 1 {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"message":"this connection's schemas are still loading; try again shortly"}`)
				return
			}
			assert.Nil(t, report, "must not create again during update or import")
			if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&report)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if createAttempts == 2 {
				assert.NotContains(t, report, "dataset", "the server supplies the default")
				assert.Equal(t, []any{"campaign", "clicks"}, report["fields"])
				assert.NotContains(t, report, "time_field", "the server resolves the field")
				assert.Equal(t, "day", report["time_granularity"])
				report["time_field"] = "date"
				report["dataset"], report["id"], report["schema_id"] = "ad_performance", id, schemaID
				report["breakdowns"] = []string{"campaign"}
			} else {
				assert.Equal(t, "monitoring", report["dataset"])
				assert.NotContains(t, report, "time_granularity")
				assert.NotContains(t, report, "time_field")
				report["time_field"] = "interval_start"
				report["id"], report["schema_id"] = newID, newKey
			}
			report["connection_id"] = conn
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": report}))
		case r.Method == http.MethodGet && report != nil && r.URL.Path == reports+"/"+fmt.Sprint(report["id"]):
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": report}))
		case r.Method == http.MethodPut && r.URL.Path == reports+"/"+id && report != nil:
			updates++
			var input map[string]any
			if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&input)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			assert.NotContains(t, input, "dataset", "updates retain the existing dataset")
			assert.NotContains(t, input, "time_field")
			assert.Equal(t, []any{"clicks", "campaign"}, input["fields"])
			report["name"], report["fields"] = input["name"], input["fields"]
			if grain, ok := input["time_granularity"]; ok {
				assert.Equal(t, "month", grain)
				report["time_field"], report["time_granularity"] = "date", grain
			} else {
				delete(report, "time_field")
				delete(report, "time_granularity")
			}
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": report}))
		case r.Method == http.MethodDelete && report != nil && r.URL.Path == reports+"/"+fmt.Sprint(report["id"]):
			report = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	config := func(name, fields, extra string) string {
		return fmt.Sprintf(`
provider "polytomic" {
  deployment_url = %q
  api_key = "test-key"
}
resource "polytomic_custom_report" "daily" {
  connection_id = %q
  name = %q
  fields = %s
  %s
}
`, srv.URL, conn, name, fields, extra)
	}
	updated := config("Renamed report", `["clicks", "campaign"]`, "")
	organizationConfig := func(organization string) string {
		return config("Renamed report", `["clicks", "campaign"]`, fmt.Sprintf("time_granularity = \"month\"\n  organization = %q", organization))
	}
	partnerConfig := strings.Replace(organizationConfig(otherOrg), `api_key = "test-key"`, `partner_key = "test-key"`, 1)
	partnerWithoutOrg := strings.Replace(config("Renamed report", `["clicks", "campaign"]`, `time_granularity = "month"`), `api_key = "test-key"`, `partner_key = "test-key"`, 1)
	deferred := fmt.Sprintf("\nresource \"terraform_data\" \"scope\" { input = %q }\n", org)
	checkState := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(address, "id", id),
		resource.TestCheckResourceAttr(address, "schema_id", schemaID),
		resource.TestCheckResourceAttr(address, "dataset", "ad_performance"),
		resource.TestCheckResourceAttr(address, "breakdowns.0", "campaign"),
	)
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config("Monitoring report", `["p95"]`, `time_field = "interval_start"`),
				ExpectError: regexp.MustCompile(`An argument named "time_field" is not expected here`),
			},
			{
				Config:      config("Original report", `["campaign", "clicks"]`, `organization = ""`),
				ExpectError: regexp.MustCompile(`Attribute organization must be a UUID`),
			},
			{
				Config: config("Original report", `["campaign", "clicks"]`, `time_granularity = "day"`),
				Check: resource.ComposeTestCheckFunc(checkState,
					resource.TestCheckResourceAttr(address, "time_granularity", "day"),
					resource.TestCheckNoResourceAttr(address, "time_field")),
			},
			{
				Config:      config("Original report", `["campaign", "clicks"]`, `organization = "not-a-uuid"`),
				ExpectError: regexp.MustCompile(`Attribute organization must be a UUID`),
			},
			{
				Config:      strings.Replace(config("Original report", `["campaign", "clicks"]`, ""), conn, "not-a-uuid", 1),
				ExpectError: regexp.MustCompile(`Attribute connection_id must be a UUID`),
			},
			{
				Config: config("Renamed report", `["clicks", "campaign"]`, `time_granularity = "month"`),
				Check: resource.ComposeTestCheckFunc(checkState,
					resource.TestCheckResourceAttr(address, "name", "Renamed report"),
					resource.TestCheckResourceAttr(address, "fields.0", "clicks"),
					resource.TestCheckResourceAttr(address, "time_granularity", "month")),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateId:     org + "/" + conn + "/" + id,
				ImportStateVerify: true,
			},
			{
				Config: organizationConfig("default"),
				Check:  checkState,
			},
			{
				Config: organizationConfig(org),
				Check:  checkState,
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateId:     "default/" + conn + "/" + id,
				ImportStateVerify: true,
			},
			{
				Config:      strings.Replace(organizationConfig(org), fmt.Sprintf("organization = %q", org), "organization = terraform_data.scope.output", 1) + deferred,
				ExpectError: regexp.MustCompile(`Custom report organization must be known at plan time`),
			},
			{
				Config:      organizationConfig(otherOrg),
				ExpectError: regexp.MustCompile(`API key does not have access to organization`),
			},
			{
				Config:      partnerConfig,
				ExpectError: regexp.MustCompile(`Target organization does not own the connection`),
			},
			{
				Config:      strings.Replace(partnerConfig, conn, shared, 1),
				ExpectError: regexp.MustCompile(`Cannot move custom report to a shared connection`),
			},
			{
				Config:      strings.Replace(organizationConfig(org), conn, shared, 1),
				ExpectError: regexp.MustCompile(`Cannot move custom report to a shared connection`),
			},
			{
				Config:   partnerWithoutOrg,
				PlanOnly: true,
			},
			{
				Config:      strings.Replace(partnerWithoutOrg, `time_granularity = "month"`, `dataset = "monitoring"`, 1),
				ExpectError: regexp.MustCompile(`organization ID must be specified with partner or deployment key`),
			},
			{
				Config:      strings.Replace(partnerConfig, fmt.Sprintf("connection_id = %q", conn), "connection_id = terraform_data.scope.output", 1) + deferred,
				ExpectError: regexp.MustCompile(`Target connection must be known at plan time`),
			},
			{
				Config:      strings.Replace(partnerConfig, conn, other, 1),
				ExpectError: regexp.MustCompile(`Target connection has no default dataset`),
			},
			{
				Config:             strings.Replace(strings.Replace(partnerConfig, conn, other, 1), `time_granularity = "month"`, "dataset = \"ad_performance\"\n  time_granularity = \"month\"", 1),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
			{
				ResourceName:  address,
				ImportState:   true,
				ImportStateId: org + "/" + conn + "/" + legacyID,
				ExpectError:   regexp.MustCompile(`Cannot import custom report time settings`),
			},
			{
				ResourceName:  address,
				ImportState:   true,
				ImportStateId: org + "/" + shared + "/" + id,
				ExpectError:   regexp.MustCompile(`Cannot import custom report through a shared connection`),
			},
			{
				Config: updated,
				Check: resource.ComposeTestCheckFunc(checkState,
					resource.TestCheckNoResourceAttr(address, "time_granularity")),
			},
			{
				Config: config("Monitoring report", `["p95"]`, `dataset = "monitoring"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", newID),
					resource.TestCheckResourceAttr(address, "schema_id", newKey),
					resource.TestCheckResourceAttr(address, "dataset", "monitoring"),
					resource.TestCheckNoResourceAttr(address, "time_field"),
					resource.TestCheckNoResourceAttr(address, "time_granularity")),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateId:     org + "/" + conn + "/" + newID,
				ImportStateVerify: true,
			},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 3, createAttempts, "initial create, one retry, and one replacement")
	assert.Equal(t, 2, updates, "only report changes write to the API")
	assert.Nil(t, report, "Terraform destroyed the stored report by UUID")
}
