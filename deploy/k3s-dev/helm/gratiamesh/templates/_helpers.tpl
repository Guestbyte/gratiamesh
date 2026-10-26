{{/*
Expand the name of the chart.
*/}}
{{- define "gratiamesh.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "gratiamesh.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
Component label (api, worker, lite).
*/}}
{{- define "gratiamesh.componentLabel" -}}
{{- .Values.deploymentMode -}}
{{- end -}}

{{/*
Common labels.
*/}}
{{- define "gratiamesh.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "gratiamesh.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: {{ include "gratiamesh.name" . }}
{{- end -}}

{{/*
Selector labels.
*/}}
{{- define "gratiamesh.selectorLabels" -}}
app.kubernetes.io/name: {{ include "gratiamesh.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{/*
Selector labels for a specific component.
*/}}
{{- define "gratiamesh.componentSelectorLabels" -}}
{{ include "gratiamesh.selectorLabels" . }}
app.kubernetes.io/component: {{ .component }}
{{- end -}}

{{/*
Dev runtime: golang base image + air (hot reload).
Uses gratia-backend/.air.toml from the bind-mounted source tree (poll=true).
*/}}
{{- define "gratiamesh.devGolangImage" -}}
{{- .Values.devRuntime.golangImage | default "golang:1.26-alpine" -}}
{{- end -}}

{{- define "gratiamesh.aiMemoryAllowedHosts" -}}
{{- $name := include "gratiamesh.fullname" . -}}
{{- $ns := .Release.Namespace -}}
{{- printf "%s-ai-memory,%s-ai-memory.%s,%s-ai-memory.%s.svc,%s-ai-memory.%s.svc.cluster.local,localhost,127.0.0.1" $name $name $ns $name $ns $name $ns -}}
{{- end -}}

{{- define "gratiamesh.devAirStartupScript" -}}
set -e
# poppler-utils: pdftotext (CID/ToUnicode PDF extract) + pdftoppm (scanned OCR raster)
apk add --no-cache git wget poppler-utils 2>/dev/null || true
export PATH="${PATH}:/go/bin"
if ! command -v air >/dev/null 2>&1; then
  echo "Installing air {{ .Values.devRuntime.airVersion | default "v1.65.0" }}..."
  go install github.com/air-verse/air@{{ .Values.devRuntime.airVersion | default "v1.65.0" }}
fi
cd /app
case "${GRATIA_ROLE}" in
  worker) AIR_CFG=".air.worker.toml" ;;
  *) AIR_CFG=".air.toml" ;;
esac
echo "Starting air (watch /app, role=${GRATIA_ROLE}, config ${AIR_CFG})..."
exec air -c "${AIR_CFG}"
{{- end -}}

{{/*
Go runtime env (GOMEMLIMIT / optional GOGC).
Pass dict with optional keys: memLimit, gogc.
GOMEMLIMIT soft-caps heap so GC returns memory before cgroup OOM; keep it
~90% of the container memory limit. Do not drive HPA off Go RSS — GC spikes
are normal and inflate replica count (see docs/DEPLOY.md §Go runtime memory).
*/}}
{{- define "gratiamesh.goRuntimeEnv" -}}
{{- $go := . | default dict -}}
{{- if $go.memLimit }}
- name: GOMEMLIMIT
  value: {{ $go.memLimit | quote }}
{{- end }}
{{- if $go.gogc }}
- name: GOGC
  value: {{ $go.gogc | quote }}
{{- end }}
{{- end -}}
