package edu.rutmiit.pochaev.notificationservice.websocket;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.socket.CloseStatus;
import org.springframework.web.socket.TextMessage;
import org.springframework.web.socket.WebSocketSession;
import org.springframework.web.socket.handler.ConcurrentWebSocketSessionDecorator;
import org.springframework.web.socket.handler.TextWebSocketHandler;

import java.io.IOException;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Component
public class NotificationWebSocketHandler extends TextWebSocketHandler {

    private static final Logger log = LoggerFactory.getLogger(NotificationWebSocketHandler.class);

    private static final int SEND_TIME_LIMIT_MS = 5_000;
    private static final int BUFFER_SIZE_LIMIT_BYTES = 512 * 1024;

    private final Map<String, WebSocketSession> sessions = new ConcurrentHashMap<>();

    @Override
    public void afterConnectionEstablished(WebSocketSession session) throws Exception {
        // События приходят в нескольких потоках, а писать в одно соединение можно только по очереди:
        // обёртка ставит сообщения в очередь
        WebSocketSession safeSession =
                new ConcurrentWebSocketSessionDecorator(session, SEND_TIME_LIMIT_MS, BUFFER_SIZE_LIMIT_BYTES);
        sessions.put(session.getId(), safeSession);
        log.info("WebSocket подключен: {} (всего={})", session.getId(), sessions.size());

        String welcome = """
                {"type":"CONNECTED","message":"Подключение к сервису уведомлений Matchmaking выполнено","activeConnections":%d} """
                .formatted(sessions.size()).trim();
        safeSession.sendMessage(new TextMessage(welcome));
    }

    @Override
    public void afterConnectionClosed(WebSocketSession session, CloseStatus status) {
        sessions.remove(session.getId());
        log.info("WebSocket отключен: {} (статус={}, всего={})", session.getId(), status, sessions.size());
    }

    @Override
    protected void handleTextMessage(WebSocketSession session, TextMessage message) throws Exception {
        String payload = message.getPayload();
        if ("ping".equalsIgnoreCase(payload.trim())) {
            sessions.getOrDefault(session.getId(), session).sendMessage(new TextMessage("{\"type\":\"PONG\"}"));
        }
    }

    @Override
    public void handleTransportError(WebSocketSession session, Throwable exception) {
        log.warn("Ошибка транспорта WebSocket: сессия={}, ошибка={}", session.getId(), exception.getMessage());
        sessions.remove(session.getId());
    }

    public void broadcast(String json) {
        if (sessions.isEmpty()) {
            return;
        }

        TextMessage message = new TextMessage(json);
        int sent = 0;
        int failed = 0;

        for (WebSocketSession session : sessions.values()) {
            if (!session.isOpen()) {
                sessions.remove(session.getId());
                failed++;
                continue;
            }

            try {
                session.sendMessage(message);
                sent++;
            } catch (IOException | RuntimeException e) {
                // одна зависшая вкладка не должна мешать остальным: закрываем её, страница подключится заново
                sessions.remove(session.getId());
                closeQuietly(session);
                failed++;
                log.warn("Не удалось отправить сообщение WebSocket: сессия={}, ошибка={}", session.getId(), e.getMessage());
            }
        }

        log.info("Рассылка WebSocket завершена: отправлено={}, ошибок={}, активных={}", sent, failed, sessions.size());
    }

    private void closeQuietly(WebSocketSession session) {
        try {
            session.close(CloseStatus.SESSION_NOT_RELIABLE);
        } catch (IOException | RuntimeException e) {
            log.debug("Соединение уже закрыто: {}", session.getId());
        }
    }

    public int getActiveConnectionCount() {
        return sessions.size();
    }
}
