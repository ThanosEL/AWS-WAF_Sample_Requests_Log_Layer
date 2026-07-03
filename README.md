# WAF Sample Requests Monitor

Real-time AWS WAF log pipeline using `GetSampledRequests` API — no Kinesis/S3 required.

---

## Stack

```
AWS WAF → Bash (collector) → waf.json (NDJSON) → Go (parser) → waf_requests.log → Alloy → Loki → Grafana
```

| Component | Role |
|---|---|
| AWS WAF | Inspect & filter HTTP requests on ALB |
| IAM User | Scoped read-only API access |
| Bash script | Poll `GetSampledRequests` every 30s, append to NDJSON |
| Go parser | Parse NDJSON, format logs, state-based dedup |
| Grafana Alloy | Ship `waf_requests.log` → Loki |
| Loki | Log storage & querying (LogQL) |
| Grafana | Dashboards + Alerting → Telegram |

---

## IAM Policy

Minimal permissions — attach to dedicated IAM user:

```json
{
  "Effect": "Allow",
  "Action": [
    "wafv2:GetSampledRequests",
    "wafv2:GetWebACL",
    "wafv2:ListWebACLs"
  ],
  "Resource": "arn:aws:wafv2:<region>:<account-id>:regional/webacl/<name>/<id>"
}
```

```bash
aws configure --profile <profile-name>
```

---

## Setup

### 1. Directories & permissions

```bash
sudo mkdir -p /var/log/waf
sudo chown <user>:<user> /var/log/waf
```

### 2. Environment variables

```bash
export WAF_ARN="arn:aws:wafv2:<region>:<account-id>:regional/webacl/<name>/<id>"
export WAF_PROFILE="<aws-cli-profile>"
export WAF_REGION="eu-west-1"
```

### 3. Collector script

Edit `RULES` array in `get_all_waf_requests_v3.sh` to match your WAF metric names:

```bash
aws wafv2 get-web-acl \
  --name "<waf-name>" \
  --scope REGIONAL \
  --id "<waf-id>" \
  --region eu-west-1 \
  --profile <profile> \
  --query 'WebACL.Rules[].VisibilityConfig.MetricName'
```

### 4. Go parser

```bash
cd GO/
go build -o waf-parser .
```

---

## Systemd Services

### waf-sampler

```ini
[Unit]
Description=WAF Sample Requests Collector
After=network.target

[Service]
Type=simple
User=<user>
WorkingDirectory=/path/to/WAF-Sample-Requests
EnvironmentFile=/etc/waf/waf.env
ExecStart=/bin/bash /path/to/get_all_waf_requests_v3.sh
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

### waf-parser

```ini
[Unit]
Description=WAF Log Parser
After=waf-sampler.service

[Service]
Type=simple
User=<user>
WorkingDirectory=/path/to/WAF-Sample-Requests/GO
ExecStart=/path/to/GO/waf-parser
Restart=always
RestartSec=30
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable waf-sampler waf-parser
sudo systemctl start waf-sampler waf-parser
```

---

## Log Rotation

```
# /etc/logrotate.d/waf
/var/log/waf/waf.json
/var/log/waf/waf_requests.log {
    daily
    rotate 30
    compress
    delaycompress
    missingok
    notifempty
    dateext
    su <user> <user>
    postrotate
        systemctl restart waf-sampler waf-parser
    endscript
}
```

---

## Grafana / Loki

**Alloy config** (`/etc/alloy/config.alloy`):

```hcl
local.file_match "waf_logs" {
  path_targets = [{"__path__" = "/var/log/waf/waf_requests.log", "job" = "waf-requests"}]
}

loki.source.file "waf" {
  targets    = local.file_match.waf_logs.targets
  forward_to = [loki.write.default.receiver]
}

loki.write "default" {
  endpoint {
    url = "http://127.0.0.1:3100/loki/api/v1/push"
  }
}
```

**Loki datasource:** `http://127.0.0.1:3100`

**Useful LogQL:**

```logql
{job="waf-requests"}
{job="waf-requests"} |= "BLOCK"
{job="waf-requests"} |= "BLOCK" |= ".env"
{job="waf-requests"} |= "ReputationList"
```

---

## Alerting (Grafana → Telegram)

Alert rule query:

```logql
count_over_time({job="waf-requests"} |= "BLOCK" [5m])
```

Contact point: `Alerting → Contact points → Telegram`
- Bot token: from `@BotFather`
- Chat ID: `curl https://api.telegram.org/bot<TOKEN>/getUpdates`

---

## Log Format

```
[09801] Time: 2026-07-03 12:00:00 +0300 EEST
[09801] Source IP: 111.9.42.36 | Country: CN | Action: BLOCK
[09801] Host: www.example.gr | Method: GET | URI: /apps/vendor/phpunit/eval-stdin.php
[09801] User-Agent: libredtail-http
[09801] RuleName: AWS#AWSManagedRulesCommonRuleSet#UserAgent_BadBots_HEADER
```

---

## Known Limitations

- `GetSampledRequests` is a **statistical sample** (~500/call), not 100% capture
- Max API time window: **3 hours** — script caps START if down >3h
- For full capture: enable Kinesis Firehose → S3/CloudWatch on the WebACL

---

## Files

```
WAF-Sample-Requests/
├── get_all_waf_requests.sh       # v1 - one-shot query
├── get_all_waf_requests_v2.sh    # v2 - loop, no dedup
├── get_all_waf_requests_v3.sh    # v3 - production, state-based dedup
├── GO/
│   ├── go.mod
│   └── parsing_json.go
└── .gitignore
```

