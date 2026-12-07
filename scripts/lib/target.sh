# shellcheck shell=bash
# Resuelve el proyecto Compose y las direcciones publicadas de un mismo stack.
#
# CARCRUDS_PROJECT (o COMPOSE_PROJECT_NAME) elige el proyecto. Sin valor se
# conserva la resolución estándar de Compose (nombre del directorio), que usa
# la CI con compose.yaml. Antes de detener o medir algo, el proyecto debe
# tener gateway, Redis y PostgreSQL en ejecución; el gateway y PostgreSQL se
# leen de sus puertos publicados, de modo que la carga y las comprobaciones
# siempre alcanzan el mismo stack cuyos servicios se detienen.
#
# Exporta COMPOSE_PROJECT_NAME, CARCRUDS_GATEWAY, SMOKE_GATEWAY_URL,
# SMOKE_POSTGRES_ADDR y las variables literales del .env del proyecto.
# Requiere ejecutarse desde la raíz del repositorio.
carcruds_target() {
  local project=${CARCRUDS_PROJECT:-${COMPOSE_PROJECT_NAME:-}}
  if [[ -n $project ]]; then
    if [[ ! $project =~ ^[a-z0-9][a-z0-9_-]*$ ]]; then
      echo "Proyecto Compose inválido: $project" >&2
      return 2
    fi
    export COMPOSE_PROJECT_NAME=$project
  fi
  local service id
  for service in gateway redis postgres; do
    id=$(docker compose ps -q --status running "$service" 2>/dev/null || true)
    if [[ -z $id || $id == *$'\n'* ]]; then
      echo "El proyecto ${COMPOSE_PROJECT_NAME:-predeterminado de Compose} no tiene $service en ejecución; no se modificó ningún servicio" >&2
      return 2
    fi
  done
  project=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$id")
  export COMPOSE_PROJECT_NAME=$project
  # Las credenciales salen del .env con el que se creó el proyecto (o de
  # CARCRUDS_ENV_FILE): un token de otro stack no se envía a este gateway.
  local env_file=${CARCRUDS_ENV_FILE:-} workdir key value
  if [[ -z $env_file ]]; then
    workdir=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$id")
    if command -v cygpath >/dev/null 2>&1; then workdir=$(cygpath -u "$workdir"); fi
    env_file=$workdir/.env
  fi
  if [[ ! -f $env_file ]]; then
    echo "No se encontró la configuración del proyecto $project; definir CARCRUDS_ENV_FILE" >&2
    return 2
  fi
  while IFS='=' read -r key value || [[ -n $key ]]; do
    key=${key%$'\r'}
    value=${value%$'\r'}
    if [[ $key =~ ^[A-Z_][A-Z0-9_]*$ ]]; then export "$key=$value"; fi
  done < "$env_file"
  local gateway postgres
  gateway=$(docker compose port gateway 8080 2>/dev/null | head -n 1 || true)
  postgres=$(docker compose port postgres 5432 2>/dev/null | head -n 1 || true)
  if [[ ! $gateway =~ ^(127\.0\.0\.1|localhost):[0-9]+$ || ! $postgres =~ ^(127\.0\.0\.1|localhost):[0-9]+$ ]]; then
    echo "El proyecto $project no publica gateway y PostgreSQL en loopback" >&2
    return 2
  fi
  if [[ -n ${SMOKE_GATEWAY_URL:-} && ${SMOKE_GATEWAY_URL%/} != "http://$gateway" ]]; then
    echo "SMOKE_GATEWAY_URL no pertenece al proyecto $project (http://$gateway)" >&2
    return 2
  fi
  export CARCRUDS_GATEWAY="http://$gateway" SMOKE_GATEWAY_URL="http://$gateway" SMOKE_POSTGRES_ADDR=$postgres
  echo "Proyecto $project: gateway $CARCRUDS_GATEWAY, PostgreSQL $SMOKE_POSTGRES_ADDR"
}
