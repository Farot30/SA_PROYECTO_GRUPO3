# ADR-005: Dominio Publico con sslip.io y Certificados TLS Gestionados por cert-manager

- **Estado:** Aceptado
- **Fecha:** 2026-12-22
- **Autor:** Integrante 2 - Aplicacion y Borde

## Contexto

La ticketera en produccion sobre Google Cloud cuenta con una IP estatica publica unica, `34.173.247.9`, asignada al nodo `ticketera-f3-cp-0`. El sistema requiere acceso desde cualquier telefono celular por internet sin VPN ni tuneles, ademas de HTTPS valido para habilitar Authorization Code con PKCE y acceso a camara para escanear codigos QR.

## Decision

Se adopta el servicio gratuito de resolucion DNS por IP `sslip.io` generando cuatro subdominios sobre la IP estatica:

- `app.34.173.247.9.sslip.io` para el cliente web movil.
- `api.34.173.247.9.sslip.io` para el puente Envoy gRPC-Web.
- `auth.34.173.247.9.sslip.io` para Keycloak.
- `mlflow.34.173.247.9.sslip.io` para el servidor MLflow.

La emision y renovacion automatica de certificados TLS se delega a `cert-manager` utilizando `ClusterIssuer` ACME de Lets Encrypt con reto HTTP-01 resuelto por `ingress-nginx` desplegado con `hostNetwork: true` en el nodo de borde.

## Alternativas Consideradas

1. **Compra de dominio propio y DNS en Cloud DNS:** descartado por generar costo adicional fuera de los recursos gratuitos requeridos.
2. **Certificados autofirmados:** descartado porque los navegadores moviles bloquean la Web Crypto API y el acceso a camara, y rechazan las redirecciones de Keycloak sin confianza previa.

## Consecuencias

- Cero costo de dominio y renovacion automatica de certificados TLS.
- Si se borra un Secret TLS, `cert-manager` puede reemitirlo automaticamente mediante el recurso `Certificate`.
- Dependencia de los limites de tasa de Lets Encrypt en produccion, mitigada manteniendo un `ClusterIssuer` de staging para pruebas iniciales.
