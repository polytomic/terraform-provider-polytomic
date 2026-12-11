package importer

import (
	"bytes"
	"testing"

	"github.com/AlekSi/pointer"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/polytomic/polytomic-go/v25"
	"github.com/stretchr/testify/require"
	"github.com/zclconf/go-cty/cty"
)

func TestCustomReportExport(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/api/connections": `{"data":[{"id":"owner","name":"Ads"},{"id":"shared","name":"Shared"},{"id":"other","name":"Other"}]}`,
		"/api/connections/owner/custom-reports": `{"data":[
			{"id":"daily-id","connection_id":"owner","schema_id":"daily_schema","dataset":"campaign","name":"Daily clicks","fields":["metrics.clicks","campaign.name"],"time_field":"segments.date","time_granularity":"day"},
			{"id":"totals-id","connection_id":"owner","schema_id":"totals_schema","dataset":"campaign","name":"Totals","fields":["metrics.clicks"]},
			{"id":"legacy-id","connection_id":"owner","schema_id":"legacy_schema","dataset":"campaign","name":"Legacy","fields":["metrics.clicks"],"time_field":"segments.date"}
		]}`,
		"/api/connections/shared/custom-reports":         `{"data":[{"id":"totals-id","connection_id":"owner","schema_id":"totals_schema","dataset":"campaign","name":"Totals","fields":["metrics.clicks"]}]}`,
		"/api/connections/owner/custom-reports/datasets": `{"data":[{"id":"campaign","time_options":[{"field":"segments.date","granularity":"day"},{}]}]}`,
		"/api/bulk/syncs/sync-1/schemas":                 `{"data":[{"id":"daily_schema","enabled":true}]}`,
		"/api/bulk/syncs/sync-1/schemas/daily_schema":    `{"data":{"id":"daily_schema","enabled":true}}`,
	})
	reports := NewCustomReports(c, "org")
	require.NoError(t, reports.Init(t.Context()))
	var output, imports bytes.Buffer
	require.NoError(t, reports.GenerateTerraformFiles(t.Context(), &output, map[string]string{"owner": "data.polytomic_googleads_connection.ads.id"}))
	require.NoError(t, reports.GenerateImports(t.Context(), &imports))
	require.Equal(t, "terraform import polytomic_custom_report.ads_daily_clicks org/owner/daily-id\nterraform import polytomic_custom_report.ads_totals org/owner/totals-id\n", imports.String())
	f, diags := hclsyntax.ParseConfig(output.Bytes(), "custom_reports.tf", hcl.InitialPos)
	require.False(t, diags.HasErrors(), "%s", diags)
	blocks := f.Body.(*hclsyntax.Body).Blocks
	require.Len(t, blocks, 2)
	daily := blocks[0].Body.Attributes
	require.Len(t, daily["connection_id"].Expr.Variables(), 1)
	require.Len(t, daily["organization"].Expr.Variables(), 1)
	fields, diags := daily["fields"].Expr.Value(nil)
	require.False(t, diags.HasErrors(), "%s", diags)
	require.Equal(t, "metrics.clicks", fields.Index(cty.NumberIntVal(0)).AsString())
	require.Equal(t, "campaign.name", fields.Index(cty.NumberIntVal(1)).AsString())
	grain, diags := daily["time_granularity"].Expr.Value(nil)
	require.False(t, diags.HasErrors(), "%s", diags)
	require.Equal(t, "day", grain.AsString())
	require.NotContains(t, daily, "time_field")
	require.NotContains(t, daily, "schema_id")
	require.NotContains(t, blocks[1].Body.Attributes, "time_granularity")

	bulk := NewBulkSyncs(c)
	bulk.reportSchemaRefs = reports.schemaRefs
	bulk.Resources["sync"] = &polytomic.BulkSyncResponse{
		ID: pointer.ToString("sync-1"), Name: pointer.ToString("Sync"),
		SourceConnectionID: pointer.ToString("owner"), DestinationConnectionID: pointer.ToString("dest"),
		DefaultSchedule: &polytomic.BulkSyncDefaultScheduleResponse{Frequency: polytomic.ScheduleFrequencyManual},
	}
	output.Reset()
	require.NoError(t, bulk.GenerateTerraformFiles(t.Context(), &output, nil))
	require.Regexp(t, `id\s*=\s*polytomic_custom_report\.ads_daily_clicks\.schema_id`, output.String())

	bulk.Resources["sync"].SourceConnectionID = pointer.ToString("other")
	output.Reset()
	require.NoError(t, bulk.GenerateTerraformFiles(t.Context(), &output, nil))
	require.Regexp(t, `id\s*=\s*"daily_schema"`, output.String())
	require.NotContains(t, output.String(), "polytomic_custom_report")
}
