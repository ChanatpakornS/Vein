#!/bin/sh
# Reports Vein's availability over one month, Bangkok time, from the
# health check's hourly averages (AC-60: at least 99.5% a month). An hour
# with no measurement counts as down. It exits 1 under the target. Run it
# after the month has ended, with credentials that may read CloudWatch.
# (Plan 6, Task 8.)
#
# Usage: availability.sh YYYY-MM HEALTH_CHECK_ID
#   HEALTH_CHECK_ID is the vein-pilot-monitor stack's HealthCheckId output.
set -eu

usage() {
	echo "usage: availability.sh YYYY-MM HEALTH_CHECK_ID" >&2
	exit 2
}
[ $# -eq 2 ] || usage
case $1 in
[0-9][0-9][0-9][0-9]-[0-9][0-9]) ;;
*) usage ;;
esac
year=${1%-*}
month=${1#*-}
month=${month#0}
[ "$month" -ge 1 ] && [ "$month" -le 12 ] || usage

case $month in
4 | 6 | 9 | 11) days=30 ;;
2)
	if [ $((year % 4)) -eq 0 ] && { [ $((year % 100)) -ne 0 ] || [ $((year % 400)) -eq 0 ]; }; then
		days=29
	else
		days=28
	fi
	;;
*) days=31 ;;
esac
if [ "$month" -eq 12 ]; then
	next=$(printf '%04d-01' $((year + 1)))
else
	next=$(printf '%04d-%02d' "$year" $((month + 1)))
fi

# Read first, so a failed read stops here instead of reading as 0%.
averages=$(aws cloudwatch get-metric-statistics --region us-east-1 --namespace AWS/Route53 \
	--metric-name HealthCheckStatus --dimensions "Name=HealthCheckId,Value=$2" \
	--start-time "$1-01T00:00:00+07:00" --end-time "$next-01T00:00:00+07:00" \
	--period 3600 --statistics Average --query 'Datapoints[].Average' --output text)
printf '%s\n' "$averages" | awk -v month="$1" -v hours=$((days * 24)) '
	{
		for (i = 1; i <= NF; i++) {
			if ($i ~ /^[0-9]*\.?[0-9]+([eE][-+]?[0-9]+)?$/) { sum += $i; n++ }
		}
	}
	END {
		pct = 100 * sum / hours
		printf "%s: %.2f%% available over %d hours (%d measured); target 99.50%%\n", month, pct, hours, n
		exit (pct >= 99.5 ? 0 : 1)
	}'
