# Borde, TLS, Envoy gRPC-Web y Keycloak PKCE en Fase 3

Esta carpeta contiene los manifiestos de Kubernetes para exponer la ticketera de forma segura desde internet sobre la IP estatica `34.173.247.9` con subdominios `sslip.io`.

## Dominios configurados

- Aplicacion web movil: `https://app.34.173.247.9.sslip.io`
- Puente gRPC-Web Envoy: `https://api.34.173.247.9.sslip.io`
- Identidad Keycloak PKCE: `https://auth.34.173.247.9.sslip.io`
- Experimento MLflow: `https://mlflow.34.173.247.9.sslip.io`

## Orden de despliegue

1. Instalar `ingress-nginx` fijado al nodo con IP estatica:

```bash
helm repo add ingress-nginx https://kubernetes.github.io/ingress-nginx
helm repo update
helm upgrade --install ingress-nginx ingress-nginx/ingress-nginx \
  -n ingress-nginx --create-namespace \
  -f fase3/borde/ingress-nginx/values.yaml
```

2. Instalar `cert-manager` y aplicar los emisores ACME:

```bash
helm repo add jetstack https://charts.jetstack.io
helm repo update
helm upgrade --install cert-manager jetstack/cert-manager \
  -n cert-manager --create-namespace \
  --set crds.enabled=true

kubectl apply -f fase3/borde/cert-manager/cluster-issuer-staging.yaml
kubectl apply -f fase3/borde/cert-manager/cluster-issuer-prod.yaml
```

3. Actualizar Keycloak y la configuracion compartida en el cluster:

```bash
kubectl create configmap keycloak-realm-config -n plataforma \
  --from-file=realm-export.json=fase3/borde/keycloak/realm-ticketera-fase3.json \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f fase3/borde/keycloak/keycloak-deployment.yaml
kubectl apply -f fase3/borde/keycloak/platform-config-patch.yaml
```

4. Aplicar Envoy con soporte gRPC-Web y CORS, mas la migracion SQL de boletos QR:

```bash
kubectl apply -f fase3/borde/envoy/envoy-configmap.yaml
kubectl apply -f fase3/borde/envoy/envoy-deployment.yaml
```

5. Aplicar los Ingress con TLS automatico:

```bash
kubectl apply -f fase3/borde/ingress/
```

## Verificacion rapida

```bash
kubectl get certificate -A
kubectl get ingress -A
curl -I https://app.34.173.247.9.sslip.io/salud
curl -s https://auth.34.173.247.9.sslip.io/realms/ticketera/.well-known/openid-configuration | jq .issuer
```

## Troubleshooting en vivo

### Escenario A: Secret del certificado TLS borrado

Sintoma: el navegador muestra advertencia de certificado o usa el certificado por defecto de Ingress NGINX.

Diagnostico:

```bash
kubectl get secret tls-app-ticketera -n aplicacion
kubectl describe certificate tls-app-ticketera -n aplicacion
kubectl get challenges -A
```

Solucion: `cert-manager` detecta la ausencia del Secret al revisar el recurso `Certificate` o al recibir una anotacion de renovacion. Si no se regenera de inmediato, eliminar el recurso `Certificate` o reiniciar el flujo forzando la reemision:

```bash
kubectl delete certificate tls-app-ticketera -n aplicacion
kubectl apply -f fase3/borde/ingress/ingress-app.yaml
kubectl get certificate -n aplicacion -w
```

### Escenario B: URL de redireccion de Keycloak mal configurada

Sintoma: al iniciar sesion desde el celular, Keycloak muestra el error `Invalid parameter: redirect_uri`.

Diagnostico: revisar en el cliente `ticketera-web` del realm `ticketera` los campos `redirectUris` y `webOrigins`, o inspeccionar el parametro `redirect_uri` en la barra de direcciones del navegador.

Solucion: corregir el ConfigMap `keycloak-realm-config` o actualizar directamente el cliente `ticketera-web` en la consola de administracion de Keycloak en `https://auth.34.173.247.9.sslip.io` agregando `https://app.34.173.247.9.sslip.io/*` en Valid redirect URIs y `https://app.34.173.247.9.sslip.io` en Web origins.
