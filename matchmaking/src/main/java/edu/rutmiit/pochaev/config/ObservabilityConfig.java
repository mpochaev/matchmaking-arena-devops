package edu.rutmiit.pochaev.config;

import io.micrometer.observation.ObservationPredicate;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.server.observation.ServerRequestObservationContext;

/** Убирает из трассировок служебный шум: опрос /actuator и внутренние задания по расписанию. */
@Configuration
public class ObservabilityConfig {

    @Bean
    ObservationPredicate skipServiceRequests() {
        return (name, context) -> {
            if (name.startsWith("tasks.scheduled")) {
                return false;
            }
            return !(context instanceof ServerRequestObservationContext request)
                    || !request.getCarrier().getRequestURI().startsWith("/actuator");
        };
    }
}
