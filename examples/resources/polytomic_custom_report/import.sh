# Find the report's UUID (data[].id) with GET /api/connections/{connection_id}/custom-reports.
# Import by organization ID, connection ID, and report UUID, not by schema ID.
terraform import polytomic_custom_report.daily_clicks 22c86135-fc64-4d26-8d32-c9c79079f070/aab123aa-27f3-abc1-9999-abcde123a4aa/4b43170b-9677-4132-82b2-5aaf04fa0dba
