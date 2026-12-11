resource "polytomic_custom_report" "daily_clicks" {
  connection_id    = "aab123aa-27f3-abc1-9999-abcde123a4aa"
  name             = "Daily campaign clicks"
  dataset          = "campaign"
  fields           = ["campaign.name", "metrics.clicks"]
  time_granularity = "day"
}

resource "polytomic_bulk_sync" "daily_clicks" {
  name   = "Sync daily campaign clicks"
  active = true
  mode   = "replicate"

  schedule = {
    frequency = "manual"
  }
  source = {
    connection_id = polytomic_custom_report.daily_clicks.connection_id
  }
  destination = {
    connection_id = "bbd321bb-abc1-27f3-1111-abcde123a1bb"
    configuration = jsonencode({ schema = "marketing" })
  }

  schemas = [{
    id      = polytomic_custom_report.daily_clicks.schema_id
    enabled = true
  }]
}
