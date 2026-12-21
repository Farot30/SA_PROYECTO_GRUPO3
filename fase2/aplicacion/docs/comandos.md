1. Estado general del clúster


    # Ver contexto actual y nodos (IP, estado Ready, runtime)
    kubectl config current-context
    kubectl get nodes -o wide

    # Ver todos los pods de tus 4 namespaces con nodo asignado
    kubectl get pods -n aplicacion -o wide
    kubectl get pods -n datos -o wide
    kubectl get pods -n plataforma -o wide
    kubectl get pods -n observabilidad -o wide

    # Ver servicios, deployments y statefulsets de un namespace
    kubectl get deploy,sts,svc -n aplicacion
    kubectl get deploy,sts,svc -n plataforma

    # Monitorear pods en tiempo real (ideal cuando matan un pod o haces drain)
    kubectl get pods -n aplicacion -w

────── 2. Diagnóstico y Troubleshooting (logs, describe, eventos) # Ver detalle completo de un pod (eventos, probes, env, por qué está Pending/CrashLoop)
kubectl describe pod <nombre-pod> -n aplicacion

    # Ver los últimos eventos del namespace ordenados por fecha (lo primero a ver si algo falla)
    kubectl get events -n aplicacion --sort-by=.lastTimestamp | tail -n 20
    kubectl get events -n plataforma --sort-by=.lastTimestamp | tail -n 20

    # Ver logs en vivo de un deployment o de todos los pods de un servicio
    kubectl logs -n aplicacion deploy/monolito --tail=100 -f
    kubectl logs -n aplicacion deploy/inventario-svc --tail=100 -f
    kubectl logs -n aplicacion deploy/pagos-svc --tail=100 -f

    # Ver logs del contenedor ANTERIOR (si está en CrashLoopBackOff)
    kubectl logs <nombre-pod> -n aplicacion --previous --tail=100

    # Entrar a un pod (shell interactiva)
    kubectl exec -it <nombre-pod> -n aplicacion -- sh

────── 3. Alta Disponibilidad, Escalado y Drenado de Nodos (drain) # Escalar réplicas manualmente
kubectl scale deployment monolito inventario-svc pagos-svc -n aplicacion --replicas=2
kubectl scale deployment pagos-svc -n aplicacion --replicas=3

    # Ver PodDisruptionBudgets (verificar ALLOWED DISRUPTIONS >= 1)
    kubectl get pdb -A
    kubectl describe pdb pagos-pdb -n aplicacion

    # Ver HPA (HorizontalPodAutoscaler)
    kubectl get hpa -n aplicacion

    # Drenar un nodo worker (simulación de falla/mantenimiento de nodo)
    kubectl drain ticketera-worker --ignore-daemonsets --delete-emptydir-data

    # Volver a habilitar el nodo drenado (MUY IMPORTANTE después del drain)
    kubectl uncordon ticketera-worker

    # Simular caída de un pod (troubleshooting en vivo)
    kubectl delete pod <pod-pagos> -n aplicacion

────── 4. Rollouts, Reinicios y Rollbacks (kubectl y Helm)

    # Ver estado de un rollout en curso
    kubectl rollout status deployment/pagos-svc -n aplicacion --timeout=180s

    # Reiniciar pods sin downtime (útil tras corregir un Secret o ConfigMap)
    kubectl rollout restart deployment/pagos-svc -n aplicacion

    # Ver historial de versiones de un Deployment y hacer rollback con kubectl
    kubectl rollout history deployment/pagos-svc -n aplicacion
    kubectl rollout undo deployment/pagos-svc -n aplicacion

    # Validar y renderizar tu chart de Helm
    helm lint fase2/plataforma/helm/ticketera
    helm template ticketera fase2/plataforma/helm/ticketera

    # Instalar/actualizar, ver historial y hacer rollback con Helm
    helm list -A
    helm upgrade --install ticketera fase2/plataforma/helm/ticketera -n aplicacion
    helm history ticketera -n aplicacion
    helm rollback ticketera <revision> -n aplicacion

────── 5. Secrets, ConfigMaps, Almacenamiento (PVC) y Seguridad

    # Ver ConfigMaps y Secrets
    kubectl get configmap,secret -n aplicacion
    kubectl get secret -n observabilidad

    # Decodificar la contraseña de Grafana
    kubectl get secret grafana-admin -n observabilidad -o jsonpath='{.data.password}' | base64 -d; echo

    # Crear/actualizar un Secret rápido en vivo (si te rompen uno)
    kubectl create secret generic <nombre-secret> -n aplicacion \
      --from-literal=CLAVE=VALOR --dry-run=client -o yaml | kubectl apply -f -

    # Ver volúmenes persistentes (PVCs deben estar en Bound)
    kubectl get pvc -A

    # Ver NetworkPolicies (aislamiento de red con Calico)
    kubectl get networkpolicy -A

    # Ver etiquetas de Pod Security Admission (restricted en aplicacion)
    kubectl get ns aplicacion --show-labels

    # Auditar que los pods corren sin usuario root
    kubectl get pods -n aplicacion -o custom-columns='POD:.metadata.name,NONROOT:.spec.securityContext.runAsNonRoot,UID:.spec.securityContext.runAsUser'

────── 6. Strimzi Kafka (KRaft) y Schema Registry

    # Ver estado del clúster Kafka, NodePools (controller/broker) y Topics
    kubectl get kafka,kafkanodepool,kafkatopic -n plataforma

    # Ver todos los pods de Kafka (3 brokers, 3 controllers, entity-operator, exporter)
    kubectl get pods -n plataforma -l strimzi.io/cluster=ticketera-kafka -o wide

    # Detalle del clúster Kafka (errores, listeners, condiciones)
    kubectl describe kafka ticketera-kafka -n plataforma

    # Logs de un broker o controller
    kubectl logs -n plataforma ticketera-kafka-broker-0 --tail=100
    kubectl logs -n plataforma ticketera-kafka-controller-3 --tail=100

────── 7. Verificación de PostgreSQL (Cero Sobreventa) y Redis

    # Listar las 3 bases de datos (Database per Service: ticketera, inventario_db, pagos_db)
    kubectl exec -n datos postgres-0 -- psql -U ticketera_admin -d ticketera -c "\l"

    # Verificar CERO SOBREVENTA en inventario_db (debe devolver 0 rows)
    kubectl exec -n datos postgres-0 -- psql -U ticketera_admin -d inventario_db -c \
      "SELECT asiento_id, COUNT(*) FROM inventario.reservas WHERE evento_id = 'evt-flash-2026' GROUP BY asiento_id HAVING COUNT(*) > 1;"

    # Contar reservas por estado en evt-flash-2026
    kubectl exec -n datos postgres-0 -- psql -U ticketera_admin -d inventario_db -c \
      "SELECT estado, COUNT(*) FROM inventario.reservas WHERE evento_id = 'evt-flash-2026' GROUP BY estado;"

    # Probar conectividad a Redis
    kubectl exec -n datos redis-0 -- sh -c 'redis-cli -a "$REDIS_PASSWORD" ping'

────── 8. Port-Forwards (acceso local para la demo)

    # Grafana -> http://localhost:3000
    kubectl port-forward -n observabilidad svc/grafana 3000:3000

    # Prometheus -> http://localhost:9090
    kubectl port-forward -n observabilidad svc/prometheus 9090:9090

    # Envoy Gateway (gRPC) -> localhost:15051 (o directo al worker 172.23.0.4:30051)
    kubectl port-forward -n plataforma svc/ticketera-gateway 15051:50051

    # Keycloak -> http://localhost:18080
    kubectl port-forward -n plataforma svc/keycloak 18080:8080

9. Comandos rápidos de edición en vivo (si te inyectan un probe o imagen rota)


    # Editar un Deployment directamente (cambia imagen, path de probe, variables, etc.)
    kubectl edit deployment pagos-svc -n aplicacion

    # Cambiar la imagen de un contenedor en una línea
    kubectl set image deployment/pagos-svc pagos-svc=ticketera/pagos:dev -n aplicacion

    # Aplicar un manifiesto corregido
    kubectl apply -f <archivo.yaml>
