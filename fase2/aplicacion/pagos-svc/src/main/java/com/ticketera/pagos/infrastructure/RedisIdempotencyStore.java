package com.ticketera.pagos.infrastructure;

import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;

@Component
public class RedisIdempotencyStore {

    private static final String PREFIX = "ticketera:pago:";
    private final StringRedisTemplate redis;

    public RedisIdempotencyStore(StringRedisTemplate redis) {
        this.redis = redis;
    }

    /**
     * Marca el eventId de forma atómica (SET NX EX).
     *
     * @return true si el evento ya había sido procesado (duplicado), false si es nuevo.
     */
    public boolean checkAndMark(String eventId, Duration ttl) {
        if (eventId == null || eventId.isBlank()) {
            return false;
        }
        Boolean acquired = redis.opsForValue().setIfAbsent(PREFIX + eventId, "1", ttl);
        return Boolean.FALSE.equals(acquired);
    }

    public void release(String eventId) {
        if (eventId != null && !eventId.isBlank()) {
            redis.delete(PREFIX + eventId);
        }
    }
}
