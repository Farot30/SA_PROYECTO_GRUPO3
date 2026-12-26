# Scripts de Encendido y Apagado de VMs (Fase 3)

Permiten que **Integrante 1, 2 y 3** enciendan, apaguen o consulten el estado de todas las VMs del clúster en Google Cloud sin depender manualmente del dueño del proyecto y **sin usar llaves JSON ni secretos en el repositorio**.

## Principio de mínimo privilegio (sin llaves JSON)
Google Cloud restringe por defecto la creación de llaves JSON de Service Account (`constraints/iam.disableServiceAccountKeyCreation`). En lugar de compartir llaves privadas, cada integrante autentica su propia cuenta de Google con el rol personalizado **`ticketeraVmOperator`**, que **únicamente** permite:
- `compute.instances.start` / `compute.instances.stop`
- `compute.instances.get` / `compute.instances.list`
- `compute.zones.get` / `compute.zones.list`

No permite borrar VMs, modificar firewall ni tocar facturación.

## Configuración (una sola vez por integrante)
1. El **Integrante 1** agrega los correos de Google de Integrante 2 y 3 en `vm_operator_emails` dentro de `terraform.tfvars` y ejecuta `terraform apply`.
2. Cada integrante instala **`gcloud` CLI** e inicia sesión una vez con su cuenta de Google:
   ```bash
   gcloud auth login
   ```

## Uso

### Windows (PowerShell)
```powershell
cd fase3\plataforma\scripts

# Ver estado
.\vm-status.ps1

# Encender todas las VMs para trabajar o probar
.\vm-start.ps1

# Apagar todas las VMs al terminar (ahorra créditos)
.\vm-stop.ps1
```

### Linux / macOS / WSL2 (Bash)
```bash
cd fase3/plataforma/scripts
chmod +x vm-start.sh vm-stop.sh vm-status.sh

./vm-status.sh
./vm-start.sh
./vm-stop.sh
```
