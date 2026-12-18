# Runtime — Seguridad sin root, Red y Almacenamiento

Configuración de endurecimiento de runtime para cumplir los criterios de imágenes/pods sin usuario `root`, aislamiento de red entre capas y almacenamiento persistente funcional.

## Archivos

- [security-standards.yaml](security-standards.yaml): etiquetas **Pod Security Admission** (`restricted` en `aplicacion`; `baseline`/`restricted` en `datos` y `plataforma`).
- [network-policies.yaml](network-policies.yaml): `NetworkPolicy` para aislar `datos` (`5432`, `6379`), `aplicacion` y `plataforma`.
- [audit-runtime.sh](audit-runtime.sh): auditoría en vivo de `runAsNonRoot`, PVCs en `Bound` y conectividad DNS/TCP inter-namespace.

## Uso

```bash
kubectl apply -f security-standards.yaml
kubectl apply -f network-policies.yaml
chmod +x audit-runtime.sh
./audit-runtime.sh
```
