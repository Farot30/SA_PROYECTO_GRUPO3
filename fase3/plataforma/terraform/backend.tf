terraform {
  # El bucket de Cloud Storage se crea una sola vez antes de inicializar
  # y se pasa con: terraform init -backend-config=backend.hcl
  # Así evitamos hardcodear el nombre del bucket o credenciales en el repo.
  backend "gcs" {}
}
