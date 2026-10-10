#!/bin/sh
# (human) Creates or updates the pilot's monitoring stack,
# vein-pilot-monitor, from monitor.json, in us-east-1, where Route 53's
# health-check metrics are. It holds no organisation's data (AC-62). Pass
# the parameters as Key=Value:
#
#   src/deploy/aws/deploy-monitor.sh PilotHost=wattana.vein.example \
#     AlertEmail=ops@vein.example MonthlyBudgetUSD=60
#
# Then confirm the subscription from the email AWS sends. (Plan 6, Task 8.)
set -eu
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
	set -- --parameter-overrides "$@"
fi
aws cloudformation deploy --region us-east-1 --stack-name vein-pilot-monitor \
	--template-file monitor.json "$@"
aws cloudformation describe-stacks --region us-east-1 --stack-name vein-pilot-monitor \
	--query 'Stacks[0].Outputs' --output table
