#!/bin/bash

# Required environment variables:
# export WAF_ARN="arn:aws:wafv2:<region>:<account-id>:regional/webacl/<name>/<id>"
# export WAF_PROFILE="<aws-cli-profile>"
# export WAF_REGION="eu-west-1"

LOGS_JSON="/var/log/waf/waf.json"
STATE_FILE="/var/log/waf/.waf_last_run"
RULES=(
    "AWS-AWSManagedRulesWordPressRuleSet"
    "AWS-AWSManagedRulesCommonRuleSet"
    "AWS-AWSManagedRulesAmazonIpReputationList"
    "AWS-AWSManagedRulesPHPRuleSet"
    "BlockZoomInfoBot"
    "LimitHighRequestRate"
)

if [ ! -f "$STATE_FILE" ]; then
    date -u -d '1 minute ago' +%Y-%m-%dT%H:%M:%SZ > $STATE_FILE
fi

while true; do
    START=$(cat "$STATE_FILE")
    END=$(date -u +%Y-%m-%dT%H:%M:%SZ)

    for r in "${RULES[@]}"; do
        aws wafv2 get-sampled-requests \
          --web-acl-arn "$WAF_ARN" \
          --scope REGIONAL \
          --time-window "StartTime=${START},EndTime=${END}" \
          --max-items 500 \
          --region "${WAF_REGION:-eu-west-1}" \
          --rule-metric-name "$r" \
          --profile "$WAF_PROFILE" \
          2>>/var/log/waf/errors.log \
          | jq -c '.SampledRequests[]? // empty' \
          >> $LOGS_JSON
    done

    echo "$END" > "$STATE_FILE"
    sleep 30
done
