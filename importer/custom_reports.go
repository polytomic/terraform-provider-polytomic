package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/AlekSi/pointer"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/polytomic/polytomic-go/v25"
	ptclient "github.com/polytomic/polytomic-go/v25/client"
	ptcore "github.com/polytomic/polytomic-go/v25/core"
	"github.com/polytomic/terraform-provider-polytomic/provider"
	"github.com/rs/zerolog/log"
	"github.com/zclconf/go-cty/cty"
)

const customReportResource = "polytomic_custom_report"

var _ Importable = &CustomReports{}

type CustomReports struct {
	c              *ptclient.Client
	organizationID string
	reports        map[string]*polytomic.CustomReportResponse
	schemaRefs     map[[2]string]hcl.Traversal
}

func NewCustomReports(c *ptclient.Client, organizationID string) *CustomReports {
	return &CustomReports{
		c: c, organizationID: organizationID,
		reports: make(map[string]*polytomic.CustomReportResponse), schemaRefs: make(map[[2]string]hcl.Traversal),
	}
}

func (r *CustomReports) Init(ctx context.Context) error {
	connections, err := r.c.Connections.List(ctx)
	if err != nil {
		return err
	}
	for _, conn := range connections.Data {
		connectionID := pointer.GetString(conn.ID)
		result, err := r.c.Schemas.ListCustomReports(ctx, connectionID)
		if err != nil {
			var apiErr *ptcore.APIError
			if isUnsupportedSource(err) || (errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden) {
				log.Debug().Str("connection_id", connectionID).AnErr("error", err).Msg("skipping custom report discovery")
				continue
			}
			return fmt.Errorf("listing custom reports for connection %s: %w", connectionID, err)
		}
		var datasets *polytomic.CustomReportDatasetListEnvelope
		for _, report := range result.GetData() {
			if pointer.GetString(report.ConnectionID) != connectionID {
				continue // A shared connection cannot manage the report.
			}
			if pointer.GetString(report.TimeField) != "" {
				if datasets == nil {
					datasets, err = r.c.Schemas.ListCustomReportDatasets(ctx, connectionID)
					if err != nil {
						return fmt.Errorf("listing custom report datasets for connection %s: %w", connectionID, err)
					}
				}
				if !provider.CustomReportTimeIsInferable(report, datasets.GetData()) {
					log.Warn().Str("report_id", pointer.GetString(report.ID)).
						Msg("skipping custom report: Terraform cannot reproduce its stored time field")
					continue
				}
			}
			// Report names can repeat or change; the UUID keeps the address stable.
			name := "report_" + pointer.GetString(report.ID)
			r.reports[name] = report
			r.schemaRefs[[2]string{connectionID, pointer.GetString(report.SchemaID)}] = hcl.Traversal{
				hcl.TraverseRoot{Name: customReportResource}, hcl.TraverseAttr{Name: name}, hcl.TraverseAttr{Name: "schema_id"},
			}
		}
	}
	return nil
}

func (r *CustomReports) GenerateTerraformFiles(_ context.Context, writer io.Writer, refs map[string]string) error {
	f := hclwrite.NewEmptyFile()
	for _, name := range sortedKeys(r.reports) {
		report := r.reports[name]
		body := f.Body().AppendNewBlock("resource", []string{customReportResource, name}).Body()
		setOrganizationLocal(body)
		connectionID := pointer.GetString(report.ConnectionID)
		if ref, ok := refs[connectionID]; ok {
			traversal, diags := hclsyntax.ParseTraversalAbs([]byte(ref), "connection reference", hcl.InitialPos)
			if diags.HasErrors() {
				return diags
			}
			body.SetAttributeTraversal("connection_id", traversal)
		} else {
			body.SetAttributeValue("connection_id", cty.StringVal(connectionID))
		}
		body.SetAttributeValue("name", cty.StringVal(pointer.GetString(report.Name)))
		body.SetAttributeValue("dataset", cty.StringVal(pointer.GetString(report.Dataset)))
		body.SetAttributeValue("fields", typeConverter(report.Fields))
		if grain := pointer.GetString(report.TimeGranularity); grain != "" {
			body.SetAttributeValue("time_granularity", cty.StringVal(grain))
		}
		f.Body().AppendNewline()
	}
	_, err := writer.Write(f.Bytes())
	return err
}

func (r *CustomReports) GenerateImports(_ context.Context, writer io.Writer) error {
	for _, name := range sortedKeys(r.reports) {
		report := r.reports[name]
		if _, err := fmt.Fprintf(writer, "terraform import %s.%s %s\n", customReportResource, name,
			shellQuote(r.organizationID+"/"+pointer.GetString(report.ConnectionID)+"/"+pointer.GetString(report.ID))); err != nil {
			return err
		}
	}
	return nil
}

func (*CustomReports) Filename() string                  { return "custom_reports.tf" }
func (*CustomReports) ResourceRefs() map[string]string   { return nil }
func (*CustomReports) DatasourceRefs() map[string]string { return nil }
func (*CustomReports) Variables() []Variable             { return nil }
