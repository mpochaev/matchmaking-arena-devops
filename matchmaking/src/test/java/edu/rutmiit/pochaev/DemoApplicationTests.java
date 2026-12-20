package edu.rutmiit.pochaev;

import org.junit.jupiter.api.Disabled;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;

@Disabled("Нужен запущенный RabbitMQ: в сборке образа брокера нет")
@SpringBootTest(properties = {
        "springdoc.api-docs.enabled=false",
        "springdoc.swagger-ui.enabled=false"
})
class DemoApplicationTests {

    @Test
    void contextLoads() {
    }
}
