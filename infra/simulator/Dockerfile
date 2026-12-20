FROM localhost/arena-alpine:1
LABEL project=arena
COPY simulate.sh /simulate.sh
# Если файл сохранили в Windows, убрать символы \r
RUN sed -i 's/\r$//' /simulate.sh
CMD ["sh", "/simulate.sh"]
