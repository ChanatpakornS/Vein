#!/bin/sh
# (human) Creates or updates the pilot's stack, vein-pilot, from pilot.json,
# in ap-southeast-7 only (AC-62). Run with AWS credentials that may create
# its resources; pass the parameters as Key=Value:
#
#   src/deploy/aws/deploy-stack.sh VpcId=vpc-… ServerSubnetId=subnet-… \
#     DatabaseSubnetIds=subnet-…,subnet-… ServerImageId=ami-…
#
# Pass the same ServerImageId on every run: a new one replaces the server
# and its disk.
#
# Re-running it with nothing changed succeeds and prints the outputs again.
# (Plan 6, Task 7.)
set -eu
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
	set -- --parameter-overrides "$@"
fi
aws cloudformation deploy --region ap-southeast-7 --stack-name vein-pilot \
	--template-file pilot.json --capabilities CAPABILITY_IAM --no-fail-on-empty-changeset "$@"
aws cloudformation describe-stacks --region ap-southeast-7 --stack-name vein-pilot \
	--query 'Stacks[0].Outputs' --output table
