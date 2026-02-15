{{/*
Expand the name of the chart.
*/}}
{{- define "shardvault-minio.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "shardvault-minio.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
MINIO_SERVER_URL: comma-separated list of all MinIO server endpoints for distributed mode.
*/}}
{{- define "shardvault-minio.serverURL" -}}
{{- $root := . }}
{{- $name := include "shardvault-minio.fullname" $root }}
{{- $ns := $root.Release.Namespace }}
{{- $replicas := int $root.Values.replicaCount }}
{{- $parts := list }}
{{- range $i, $e := until $replicas }}
{{- $parts = append $parts (printf "http://%s-%d.%s-headless.%s.svc.cluster.local:9000" $name $i $name $ns) }}
{{- end }}
{{- join "," $parts }}
{{- end }}

{{/*
Drive paths for MINIO server args: /data0 /data1 ... per pod.
*/}}
{{- define "shardvault-minio.drivePaths" -}}
{{- $n := int .Values.drivesPerNode }}
{{- $paths := list }}
{{- range $i := until $n }}
{{- $paths = append $paths (printf "/data%d" $i) }}
{{- end }}
{{- join " " $paths }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "shardvault-minio.labels" -}}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
app.kubernetes.io/name: {{ include "shardvault-minio.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}
