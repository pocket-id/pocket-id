{{/* Name of the resources, which is the release name unless it doesn't already contain the chart name */}}
{{- define "pocket-id.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- if contains .Chart.Name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/* Labels of every resource */}}
{{- define "pocket-id.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "pocket-id.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/* Labels that select the pods, which must never change between chart versions */}}
{{- define "pocket-id.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/* Whether the uploaded files are kept on the volume, which is the only time the chart mounts one */}}
{{- define "pocket-id.sharedFilesystem" -}}
{{- if eq (lower (toString .Values.env.FILE_BACKEND)) "shared-filesystem" }}true{{ end }}
{{- end }}

{{/* Name of the coordinator's resources */}}
{{- define "pocket-id.coordinatorName" -}}
{{- printf "%s-coordinator" (include "pocket-id.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Labels that select the coordinator's pods, which the Service of Pocket ID must not match */}}
{{- define "pocket-id.coordinatorSelectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}-coordinator
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/* Address of every coordinator replica, since Pocket ID connects to one of them and moves to another when it fails */}}
{{- define "pocket-id.coordinatorAddresses" -}}
{{- $name := include "pocket-id.coordinatorName" . }}
{{- $addresses := list }}
{{- range $i := until (int .Values.coordinator.replicaCount) }}
{{- $addresses = append $addresses (printf "%s-%d.%s.%s.svc:7400" $name $i $name $.Release.Namespace) }}
{{- end }}
{{- join "," $addresses }}
{{- end }}

{{/* Environment of a Pocket ID container, which the coordinator's init container shares to read the same configuration */}}
{{- define "pocket-id.env" -}}
env:
  - name: APP_URL
    value: {{ required "appUrl is required, such as https://id.example.com" .Values.appUrl | quote }}
  # High-availability mode lets several replicas run at once, also while a rolling update replaces a single one
  - name: HA_ENABLED
    value: "true"
  # The other replicas reach this one at the IP of its pod
  - name: CLUSTER_ADDRESS
    valueFrom:
      fieldRef:
        fieldPath: status.podIP
  {{- if .Values.coordinator.enabled }}
  # Pocket ID joins the coordinator with a key derived from the encryption key, so it needs no credential here
  - name: FRANCIS_RUNTIME_ADDRESS
    value: {{ include "pocket-id.coordinatorAddresses" . | quote }}
  {{- end }}
  {{- range $name, $value := .Values.env }}
  - name: {{ $name }}
    value: {{ $value | quote }}
  {{- end }}
  {{- with .Values.extraEnv }}
  {{- toYaml . | nindent 2 }}
  {{- end }}
{{- if or .Values.secretEnv .Values.existingSecret }}
envFrom:
  {{- if .Values.secretEnv }}
  - secretRef:
      name: {{ include "pocket-id.fullname" . }}
  {{- end }}
  {{- with .Values.existingSecret }}
  - secretRef:
      name: {{ . }}
  {{- end }}
{{- end }}
{{- end }}
