package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/AlekSi/pointer"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/polytomic/polytomic-go/v25"
	"github.com/polytomic/polytomic-go/v25/bulksync"
	ptclient "github.com/polytomic/polytomic-go/v25/client"
	"github.com/polytomic/terraform-provider-polytomic/provider"
	"github.com/rs/zerolog/log"
	"github.com/zclconf/go-cty/cty"
)

const (
	BulkSyncResourceFileName = "bulk_syncs.tf"
	BulkSyncResource         = "polytomic_bulk_sync"
)

var (
	_ Importable = &BulkSyncs{}
)

type BulkSyncs struct {
	c                *ptclient.Client
	reportSchemaRefs map[[2]string]hcl.Traversal

	Resources map[string]*polytomic.BulkSyncResponse
}

func NewBulkSyncs(c *ptclient.Client) *BulkSyncs {
	return &BulkSyncs{
		c:         c,
		Resources: make(map[string]*polytomic.BulkSyncResponse),
	}
}

func (b *BulkSyncs) Init(ctx context.Context) error {
	bulkSyncs, err := b.c.BulkSync.List(ctx, &polytomic.BulkSyncListRequest{})
	if err != nil {
		return err
	}
	for _, bulk := range bulkSyncs.Data {
		// The provider requires a default schedule, and a bulk sync that
		// runs only on additional schedules has none.
		if bulk.DefaultSchedule == nil {
			log.Warn().
				Str("bulk_sync", pointer.GetString(bulk.Name)).
				Msg("skipping bulk sync (no default schedule; the provider requires one)")
			continue
		}
		// Bulk sync names are not unique, so we need to a slug to the name
		// to make it unique.
		name := provider.ValidName(provider.ToSnakeCase(pointer.GetString(bulk.Name)) + "_" + pointer.GetString(bulk.ID)[:8])
		b.Resources[name] = bulk
	}

	return nil
}

func (b *BulkSyncs) GenerateTerraformFiles(ctx context.Context, writer io.Writer, refs map[string]string) error {
	// Validate schema once before generating any files
	validator, err := NewSchemaValidator(ctx, provider.NewBulkSyncResourceForSchemaIntrospection())
	if err != nil {
		return fmt.Errorf("failed to create schema validator: %w", err)
	}

	for _, name := range sortedKeys(b.Resources) {
		bulkSync := b.Resources[name]
		bulkSchemas, err := b.c.BulkSync.Schemas.List(ctx, pointer.GetString(bulkSync.ID), &bulksync.SchemasListRequest{})
		if err != nil {
			return err
		}
		schemas := make([]map[string]interface{}, 0, len(bulkSchemas.Data))
		for _, schema := range bulkSchemas.Data {
			if pointer.GetBool(schema.Enabled) {
				// The list endpoint omits fields, filters, and exclusions.
				detail, err := b.c.BulkSync.Schemas.Get(ctx, pointer.GetString(bulkSync.ID), pointer.GetString(schema.ID))
				if err != nil {
					return err
				}
				mapping, err := bulkSyncSchemaMapping(detail.Data)
				if err != nil {
					return err
				}
				schemas = append(schemas, mapping)
			}
		}

		// Build the field mapping for this bulk sync
		mapping := b.buildFieldMapping(bulkSync, schemas)

		// Validate the mapping against the actual provider schema
		if err := validator.ValidateMapping(mapping); err != nil {
			return fmt.Errorf("schema validation failed for bulk sync '%s': %w", pointer.GetString(bulkSync.Name), err)
		}

		// Generate HCL file
		hclFile := hclwrite.NewEmptyFile()
		body := hclFile.Body()

		resourceBlock := body.AppendNewBlock("resource", []string{BulkSyncResource, name})

		// Basic attributes
		resourceBlock.Body().SetAttributeValue("name", cty.StringVal(pointer.GetString(bulkSync.Name)))
		resourceBlock.Body().SetAttributeValue("active", cty.BoolVal(pointer.GetBool(bulkSync.Active)))
		resourceBlock.Body().SetAttributeValue("mode", cty.StringVal(string(pointer.Get(bulkSync.Mode))))

		// Source connection (nested object attribute, not a block)
		// Configuration must be a jsonencoded string
		sourceJSON, err := json.Marshal(bulkSync.SourceConfiguration)
		if err != nil {
			return fmt.Errorf("encoding bulk sync source configuration: %w", err)
		}
		sourceConfigTokens, err := jsonEncodeTokens(sourceJSON)
		if err != nil {
			return err
		}
		sourceTokens := hclwrite.Tokens{
			&hclwrite.Token{Bytes: []byte("{\n")},
			&hclwrite.Token{Bytes: []byte("    connection_id = ")},
			&hclwrite.Token{Bytes: []byte(fmt.Sprintf(`"%s"`, pointer.GetString(bulkSync.SourceConnectionID)))},
			&hclwrite.Token{Bytes: []byte("\n")},
			&hclwrite.Token{Bytes: []byte("    configuration = ")},
		}
		sourceTokens = append(sourceTokens, sourceConfigTokens...)
		sourceTokens = append(sourceTokens, hclwrite.Tokens{
			&hclwrite.Token{Bytes: []byte("\n")},
			&hclwrite.Token{Bytes: []byte("  }")},
		}...)
		resourceBlock.Body().SetAttributeRaw("source", sourceTokens)

		// Destination connection (nested object attribute, not a block)
		// Configuration must be a jsonencoded string
		destJSON, err := json.Marshal(bulkSync.DestinationConfiguration)
		if err != nil {
			return fmt.Errorf("encoding bulk sync destination configuration: %w", err)
		}
		destConfigTokens, err := jsonEncodeTokens(destJSON)
		if err != nil {
			return err
		}
		destTokens := hclwrite.Tokens{
			&hclwrite.Token{Bytes: []byte("{\n")},
			&hclwrite.Token{Bytes: []byte("    connection_id = ")},
			&hclwrite.Token{Bytes: []byte(fmt.Sprintf(`"%s"`, pointer.GetString(bulkSync.DestinationConnectionID)))},
			&hclwrite.Token{Bytes: []byte("\n")},
			&hclwrite.Token{Bytes: []byte("    configuration = ")},
		}
		destTokens = append(destTokens, destConfigTokens...)
		destTokens = append(destTokens, hclwrite.Tokens{
			&hclwrite.Token{Bytes: []byte("\n")},
			&hclwrite.Token{Bytes: []byte("  }")},
		}...)
		resourceBlock.Body().SetAttributeRaw("destination", destTokens)

		// New fields that replaced "discover"
		if bulkSync.AutomaticallyAddNewFields != nil {
			resourceBlock.Body().SetAttributeValue("automatically_add_new_fields",
				cty.StringVal(string(pointer.Get(bulkSync.AutomaticallyAddNewFields))))
		}
		if bulkSync.AutomaticallyAddNewObjects != nil {
			resourceBlock.Body().SetAttributeValue("automatically_add_new_objects",
				cty.StringVal(string(pointer.Get(bulkSync.AutomaticallyAddNewObjects))))
		}

		// Disable record timestamps if set
		if bulkSync.DisableRecordTimestamps != nil {
			resourceBlock.Body().SetAttributeValue("disable_record_timestamps",
				cty.BoolVal(pointer.GetBool(bulkSync.DisableRecordTimestamps)))
		}

		// Optional: Concurrency limits
		if bulkSync.ConcurrencyLimit != nil {
			resourceBlock.Body().SetAttributeValue("concurrency_limit",
				cty.NumberIntVal(int64(pointer.GetInt(bulkSync.ConcurrencyLimit))))
		}
		if bulkSync.ResyncConcurrencyLimit != nil {
			resourceBlock.Body().SetAttributeValue("resync_concurrency_limit",
				cty.NumberIntVal(int64(pointer.GetInt(bulkSync.ResyncConcurrencyLimit))))
		}

		// Optional: Normalize names
		if bulkSync.NormalizeNames != nil {
			resourceBlock.Body().SetAttributeValue("normalize_names",
				cty.StringVal(string(pointer.Get(bulkSync.NormalizeNames))))
		}

		// Optional: Data cutoff timestamp
		if bulkSync.DataCutoffTimestamp != nil {
			resourceBlock.Body().SetAttributeValue("data_cutoff_timestamp",
				cty.StringVal(bulkSync.DataCutoffTimestamp.Format(time.RFC3339)))
		}

		// Optional: Policies
		if len(bulkSync.Policies) > 0 {
			resourceBlock.Body().SetAttributeValue("policies", typeConverter(bulkSync.Policies))
		}

		schemaValues := make([]hclwrite.Tokens, 0, len(schemas))
		for _, schema := range schemas {
			value := typeConverter(schema)
			ref := b.reportSchemaRefs[[2]string{pointer.GetString(bulkSync.SourceConnectionID), pointer.GetString(schema["id"].(*string))}]
			if ref == nil {
				schemaValues = append(schemaValues, hclwrite.TokensForValue(value))
				continue
			}
			attrs := value.AsValueMap()
			items := make([]hclwrite.ObjectAttrTokens, 0, len(attrs))
			for _, key := range sortedKeys(attrs) {
				tokens := hclwrite.TokensForValue(attrs[key])
				if key == "id" {
					tokens = hclwrite.TokensForTraversal(ref)
				}
				items = append(items, hclwrite.ObjectAttrTokens{Name: hclwrite.TokensForIdentifier(key), Value: tokens})
			}
			schemaValues = append(schemaValues, hclwrite.TokensForObject(items))
		}
		resourceBlock.Body().SetAttributeRaw("schemas", hclwrite.TokensForTuple(schemaValues))

		// Export only writable schedule settings, excluding IDs and audit metadata.
		schedule := bulkSync.DefaultSchedule
		resourceBlock.Body().SetAttributeValue("schedule", typeConverter(map[string]any{
			"frequency":    string(schedule.Frequency),
			"day_of_month": schedule.DayOfMonth,
			"day_of_week":  schedule.DayOfWeek,
			"hour":         schedule.Hour,
			"minute":       schedule.Minute,
			"month":        schedule.Month,
		}))

		body.AppendNewline()

		writer.Write(ReplaceRefs(hclFile.Bytes(), refs))
	}

	return nil
}

// buildFieldMapping creates a mapping structure for schema validation
// This represents the HCL structure we're generating
func (b *BulkSyncs) buildFieldMapping(bulkSync *polytomic.BulkSyncResponse, schemas []map[string]interface{}) map[string]interface{} {
	mapping := map[string]interface{}{
		"name":   pointer.GetString(bulkSync.Name),
		"active": pointer.GetBool(bulkSync.Active),
		"mode":   string(pointer.Get(bulkSync.Mode)),
		"source": map[string]interface{}{
			"connection_id": pointer.GetString(bulkSync.SourceConnectionID),
			"configuration": "{}", // Placeholder for validation
		},
		"destination": map[string]interface{}{
			"connection_id": pointer.GetString(bulkSync.DestinationConnectionID),
			"configuration": "{}", // Placeholder for validation
		},
		"schemas":  schemas,
		"schedule": map[string]interface{}{}, // Placeholder for validation
	}

	// Add optional fields if present
	if bulkSync.AutomaticallyAddNewFields != nil {
		mapping["automatically_add_new_fields"] = string(pointer.Get(bulkSync.AutomaticallyAddNewFields))
	}
	if bulkSync.AutomaticallyAddNewObjects != nil {
		mapping["automatically_add_new_objects"] = string(pointer.Get(bulkSync.AutomaticallyAddNewObjects))
	}
	if bulkSync.DisableRecordTimestamps != nil {
		mapping["disable_record_timestamps"] = pointer.GetBool(bulkSync.DisableRecordTimestamps)
	}
	if bulkSync.ConcurrencyLimit != nil {
		mapping["concurrency_limit"] = pointer.GetInt(bulkSync.ConcurrencyLimit)
	}
	if bulkSync.ResyncConcurrencyLimit != nil {
		mapping["resync_concurrency_limit"] = pointer.GetInt(bulkSync.ResyncConcurrencyLimit)
	}
	if bulkSync.NormalizeNames != nil {
		mapping["normalize_names"] = string(pointer.Get(bulkSync.NormalizeNames))
	}
	if bulkSync.DataCutoffTimestamp != nil {
		mapping["data_cutoff_timestamp"] = bulkSync.DataCutoffTimestamp.Format(time.RFC3339)
	}
	if len(bulkSync.Policies) > 0 {
		mapping["policies"] = bulkSync.Policies
	}

	return mapping
}

// Export writable schema settings, not computed output names or a snapshot of
// all discovered columns. Exclusion-only syncs must remain open to new columns.
func bulkSyncSchemaMapping(s *polytomic.BulkSchema) (map[string]interface{}, error) {
	mapping := map[string]interface{}{
		"id":                  s.ID,
		"enabled":             s.Enabled,
		"partition_key":       s.PartitionKey,
		"tracking_field":      s.TrackingField,
		"user_output_name":    s.UserOutputName,
		"disable_data_cutoff": s.DisableDataCutoff,
		"history_enabled":     s.HistoryEnabled,
	}
	if s.DataCutoffTimestamp != nil {
		mapping["data_cutoff_timestamp"] = s.DataCutoffTimestamp.Format(time.RFC3339)
	}
	if len(s.ExcludedFields) > 0 {
		mapping["excluded_fields"] = s.ExcludedFields
	}
	// A disabled field already represented by excluded_fields is not a
	// separate column selection. Other overrides still need to be exported.
	var fields []map[string]interface{}
	customFields := false
	for _, f := range s.Fields {
		if (!pointer.GetBool(f.Enabled) && !slices.Contains(s.ExcludedFields, pointer.GetString(f.ID))) || pointer.GetBool(f.Obfuscated) || pointer.GetString(f.UserOutputName) != "" {
			customFields = true
		}
		fields = append(fields, map[string]interface{}{
			"id":               f.ID,
			"enabled":          f.Enabled,
			"obfuscate":        f.Obfuscated,
			"user_output_name": f.UserOutputName,
		})
	}
	if customFields {
		// Import reads the complete field set into state. Export the same
		// set when overrides require explicit field management.
		mapping["fields"] = fields
	}
	var filters []map[string]interface{}
	for _, f := range s.Filters {
		filter := map[string]interface{}{"field_id": f.FieldID, "function": string(f.Function)}
		if f.Value != nil {
			value, err := json.Marshal(f.Value)
			if err != nil {
				return nil, fmt.Errorf("encoding bulk sync filter value: %w", err)
			}
			filter["value"] = string(value)
		}
		filters = append(filters, filter)
	}
	if len(filters) > 0 {
		mapping["filters"] = filters
	}
	return mapping, nil
}

func (b *BulkSyncs) GenerateImports(ctx context.Context, writer io.Writer) error {
	for _, name := range sortedKeys(b.Resources) {
		bulkSync := b.Resources[name]
		writer.Write([]byte(fmt.Sprintf("terraform import %s.%s %s",
			BulkSyncResource,
			name,
			pointer.GetString(bulkSync.ID))))
		writer.Write([]byte(fmt.Sprintf(" # %s\n", pointer.GetString(bulkSync.Name))))
	}
	return nil
}

func (b *BulkSyncs) Filename() string {
	return BulkSyncResourceFileName
}

func (b *BulkSyncs) ResourceRefs() map[string]string {
	result := make(map[string]string)
	for name, bulk := range b.Resources {
		result[pointer.GetString(bulk.ID)] = fmt.Sprintf("%s.%s.id", BulkSyncResource, name)
	}
	return result
}

func (b *BulkSyncs) DatasourceRefs() map[string]string {
	return nil
}

func (b *BulkSyncs) Variables() []Variable {
	return nil
}
