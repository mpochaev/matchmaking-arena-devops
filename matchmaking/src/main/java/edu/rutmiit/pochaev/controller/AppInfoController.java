package edu.rutmiit.pochaev.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.Map;

/** Отдаёт стартовой странице номер сборки Jenkins и порты остальных страниц. */
@RestController
public class AppInfoController {

    @Value("${arena.version}")
    private String version;

    @Value("${NOTIFY_PORT:8084}")
    private int notificationsPort;
    @Value("${GRAFANA_PORT:3000}")
    private int grafanaPort;
    @Value("${JENKINS_PORT:8090}")
    private int jenkinsPort;
    @Value("${RABBIT_UI_PORT:15672}")
    private int rabbitPort;
    @Value("${PROMETHEUS_PORT:9090}")
    private int prometheusPort;

    @GetMapping("/info")
    public Map<String, Object> info() {
        return Map.of(
                "version", version,
                "notifications", notificationsPort,
                "grafana", grafanaPort,
                "jenkins", jenkinsPort,
                "rabbit", rabbitPort,
                "prometheus", prometheusPort
        );
    }
}
