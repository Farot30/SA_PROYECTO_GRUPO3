package com.ticketera.pagos.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "pagos")
public class PagosProperties {
    private int grpcPort = 50053;
    private String schemaRegistryUrl = "http://localhost:8081";
    private String forzarFalla = "";
    private long latenciaMs = 0;
    private int maxConcurrentRequests = 150;
    private long outboxIntervalMs = 500;
    private int kafkaConcurrency = 2;
    private String redisAddr = "";

    public int getGrpcPort() { return grpcPort; }
    public void setGrpcPort(int grpcPort) { this.grpcPort = grpcPort; }

    public String getSchemaRegistryUrl() { return schemaRegistryUrl; }
    public void setSchemaRegistryUrl(String schemaRegistryUrl) { this.schemaRegistryUrl = schemaRegistryUrl; }

    public String getForzarFalla() { return forzarFalla; }
    public void setForzarFalla(String forzarFalla) { this.forzarFalla = forzarFalla; }

    public long getLatenciaMs() { return latenciaMs; }
    public void setLatenciaMs(long latenciaMs) { this.latenciaMs = latenciaMs; }

    public int getMaxConcurrentRequests() { return maxConcurrentRequests; }
    public void setMaxConcurrentRequests(int maxConcurrentRequests) { this.maxConcurrentRequests = maxConcurrentRequests; }

    public long getOutboxIntervalMs() { return outboxIntervalMs; }
    public void setOutboxIntervalMs(long outboxIntervalMs) { this.outboxIntervalMs = outboxIntervalMs; }

    public int getKafkaConcurrency() { return kafkaConcurrency; }
    public void setKafkaConcurrency(int kafkaConcurrency) { this.kafkaConcurrency = kafkaConcurrency; }

    public String getRedisAddr() { return redisAddr; }
    public void setRedisAddr(String redisAddr) { this.redisAddr = redisAddr; }
}
