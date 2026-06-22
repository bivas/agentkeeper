#!/bin/sh
set -e

: "${DASHBOARD_API_URL:=http://dashboard-api:8084}"
export DASHBOARD_API_URL

envsubst '${DASHBOARD_API_URL}' \
  < /etc/nginx/templates/nginx.conf.template \
  > /etc/nginx/conf.d/default.conf

exec nginx -g 'daemon off;'
