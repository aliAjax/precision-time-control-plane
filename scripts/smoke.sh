#!/bin/sh
set -eu
BASE_URL="${BASE_URL:-http://127.0.0.1:8096}"
curl -fsS "$BASE_URL/healthz"
curl -fsS -X POST "$BASE_URL/api/v1/time-domains" -H 'content-type: application/json' -d '{"name":"lab-a","profile":"IEEE1588-2008"}'
curl -fsS -X POST "$BASE_URL/api/v1/clocks" -H 'content-type: application/json' -d '{"domain_id":"td-00000001","name":"gm-a","role":"grandmaster","identity":"00-1b-19-ff-fe-00-00-01","priority1":100,"priority2":100,"clock_class":6}'
curl -fsS -X POST "$BASE_URL/api/v1/quality/snapshots" -H 'content-type: application/json' -d '{"offset_ns":1200,"delay_ns":45000}'
curl -fsS -X POST "$BASE_URL/api/v1/intents" -H 'content-type: application/json' -d '{"domain_id":"td-00000001","batch":2,"config":{"master":"gm-a"}}'
echo "smoke passed"
