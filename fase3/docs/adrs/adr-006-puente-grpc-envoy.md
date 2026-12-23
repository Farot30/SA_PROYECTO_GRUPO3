# ADR-006: Puente gRPC-Web y CORS en Envoy para el Cliente Movil

- **Estado:** Aceptado
- **Fecha:** 2026-12-22
- **Autor:** Integrante 2 - Aplicacion y Borde

## Contexto

Los servicios backend del sistema utilizan gRPC sobre HTTP/2 con contratos en `ticketera.proto`. Sin embargo, los navegadores web en dispositivos moviles no exponen control directo sobre tramas HTTP/2 ni trailers de respuesta requeridos por gRPC nativo.

## Decision

Se mantiene el rol de Envoy como fachada Strangler Fig en el namespace `plataforma` y se habilita un listener HTTP/1.1 + HTTP/2 en el puerto `8080` con los filtros `envoy.filters.http.cors` y `envoy.filters.http.grpc_web` antes del enrutador. Este listener traduce las peticiones `application/grpc-web+proto` provenientes de `https://app.34.173.247.9.sslip.io` hacia los clusters HTTP/2 internos de `monolito`, `inventario-svc` y `pagos-svc`, conservando intacto el listener nativo `50051` para clientes de carga o comunicacion interna.

## Alternativas Consideradas

1. **Crear un BFF REST en Go o Node.js:** descartado por duplicar contratos, DTOs y logica de validacion que ya existen en los archivos `.proto`.
2. **Habilitar `grpc-web` en Nginx Ingress sin Envoy:** descartado porque romperia el enrutamiento metodo por metodo del patron Strangler Fig entre el monolito y los microservicios extraidos.

## Consecuencias

- Se conservan los mismos contratos `.proto` de la Fase 2 agregando unicamente `ValidarBoleto`.
- El cliente web envia tramas `grpc-web+proto` ligeras sin generar sobrecarga de serializacion JSON adicional en los servicios backend.
- Requiere mantener actualizada la lista de origenes permitidos en la politica CORS de Envoy si cambia el dominio del frontend.
