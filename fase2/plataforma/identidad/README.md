# Identidad — Keycloak en Kubernetes

Despliegue de `Keycloak 26.0` en el namespace `plataforma` reutilizando el realm de la Fase 1 (`fase1/keycloak/realm-export.json`).

## Despliegue

1. Crear el `ConfigMap` con el realm exportado de Fase 1:
   ```bash
   kubectl create configmap keycloak-realm-config \
     --from-file=realm-export.json=../../fase1/keycloak/realm-export.json \
     -n plataforma --dry-run=client -o yaml | kubectl apply -f -
   ```
2. Aplicar el manifiesto de Keycloak:
   ```bash
   kubectl apply -f keycloak.yaml
   ```
3. Verificar el endpoint OIDC/JWKS dentro del clúster:
   ```bash
   kubectl run curl-check --rm -it --restart=Never --image=curlimages/curl:8.10.1 -n plataforma -- \
     curl -sf http://keycloak.plataforma.svc.cluster.local:8080/realms/ticketera/protocol/openid-connect/certs
   ```
