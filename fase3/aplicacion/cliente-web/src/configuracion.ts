export interface ConfiguracionAplicacion {
  urlApi: string;
  urlKeycloak: string;
  reinoKeycloak: string;
  idClienteKeycloak: string;
}

export const configuracion: ConfiguracionAplicacion = {
  urlApi: import.meta.env.VITE_API_URL || "https://api.34.173.247.9.sslip.io",
  urlKeycloak: import.meta.env.VITE_KEYCLOAK_URL || "https://auth.34.173.247.9.sslip.io",
  reinoKeycloak: import.meta.env.VITE_KEYCLOAK_REALM || "ticketera",
  idClienteKeycloak: import.meta.env.VITE_KEYCLOAK_CLIENT_ID || "ticketera-web",
};
