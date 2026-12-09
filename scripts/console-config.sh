#!/usr/bin/env bash
# Genera el config.json de la consola web (spec 006) a partir de los outputs del stack.
# Uso: console-config.sh <stage> <región> <outputs.json>
#   outputs.json = aws cloudformation describe-stacks ... --query 'Stacks[0].Outputs'
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "uso: $0 <stage> <región> <outputs.json>" >&2
  exit 2
fi
stage=$1 region=$2 outputs=$3

case "$stage" in pruebas | produccion) ;; *)
  echo "stage inválido: $stage" >&2
  exit 2
  ;;
esac

out() {
  local v
  v=$(jq -er --arg k "$1" '.[] | select(.OutputKey == $k) | .OutputValue' "$outputs") || {
    echo "falta el output $1 en el stack" >&2
    exit 1
  }
  printf '%s' "$v"
}

# Una asignación propaga el fallo de out() (set -e); un $(...) dentro de los argumentos de jq, no
api=$(out ServiceEndpoint)
user_pool=$(out ConsoleUserPoolId)
client=$(out ConsoleUserPoolClientId)
identity_pool=$(out ConsoleIdentityPoolId)

jq -n \
  --arg stage "$stage" \
  --arg region "$region" \
  --arg apiUrl "$api" \
  --arg userPoolId "$user_pool" \
  --arg userPoolClientId "$client" \
  --arg identityPoolId "$identity_pool" \
  '{stage: $stage, region: $region, apiUrl: $apiUrl, userPoolId: $userPoolId,
    userPoolClientId: $userPoolClientId, identityPoolId: $identityPoolId}'
