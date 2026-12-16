package com.ticketera.pagos.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.redis.connection.RedisStandaloneConfiguration;
import org.springframework.data.redis.connection.lettuce.LettuceConnectionFactory;

@Configuration
public class RedisConfig {

    public record HostPort(String host, int port) {}

    public static HostPort parseRedisEndpoint(String redisAddr, String fallbackHost, int fallbackPort) {
        if (redisAddr != null && !redisAddr.isBlank()) {
            String trimmed = redisAddr.trim();
            int colon = trimmed.lastIndexOf(':');
            if (colon > 0 && colon < trimmed.length() - 1) {
                String host = trimmed.substring(0, colon).trim();
                int port = Integer.parseInt(trimmed.substring(colon + 1).trim());
                return new HostPort(host, port);
            }
            return new HostPort(trimmed, fallbackPort);
        }
        return new HostPort(fallbackHost, fallbackPort);
    }

    @Bean
    public LettuceConnectionFactory redisConnectionFactory(
        PagosProperties props,
        @Value("${spring.data.redis.host:localhost}") String fallbackHost,
        @Value("${spring.data.redis.port:6379}") int fallbackPort,
        @Value("${spring.data.redis.password:}") String password
    ) {
        HostPort hp = parseRedisEndpoint(props.getRedisAddr(), fallbackHost, fallbackPort);
        RedisStandaloneConfiguration cfg = new RedisStandaloneConfiguration(hp.host(), hp.port());
        if (password != null && !password.isEmpty()) {
            cfg.setPassword(password);
        }
        return new LettuceConnectionFactory(cfg);
    }
}
