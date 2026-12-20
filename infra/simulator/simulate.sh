#!/bin/sh
# Имитация игроков: три команды по пять человек по очереди играют матчи.

# В alpine нет curl, а wget из busybox умеет только GET и POST
post() { wget -q -T 10 -O - --header 'Content-Type: application/json' --post-data "$2" "$API$1"; }
get()  { wget -q -T 10 -O - "$API$1" > /dev/null 2>&1; }

create_team() {  # пять новых игроков, их id печатаются через пробел
    for name in Anna Boris Vera Gleb Dina; do
        post /players "{\"nickname\":\"$name-$1\",\"rating\":1200,\"region\":\"$1\"}" |
            sed -n 's/.*"id":"\([0-9a-f-]*\)".*/\1 /p' | tr -d '\n'
    done
}

round=0
while true; do
    round=$((round + 1))
    for region in RU EU US; do
        team=$(create_team "$region")
        for id in $team; do
            post /lobbies/join "{\"playerId\":\"$id\",\"mode\":\"SURVIVAL\",\"region\":\"$region\",\"timeoutSeconds\":30}" > /dev/null
        done
        for i in 1 2 3 4 5 6; do
            get "/matches?size=5"; get "/lobbies?size=5"; get "/players?region=$region"
            sleep 1
        done
        get "/players/00000000-0000-0000-0000-000000000000"   # несуществующий игрок: ответ 404 виден на графике
        echo "раунд $round, регион $region: команда отправлена в лобби"
        sleep 2
    done
done
