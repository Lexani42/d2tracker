# Description
Simple self-hosted Dota 2 ranked analytics dashboard using Go, HTML, CSS and Chart.js

Uses OpenDota API to track ranked activity and generates some stuff (detailed below)

# Why?
The most reasonable question is "There is already dotabuff, dotaplus by overwolf and so on", and that's fair point, but each of these trackers don't met my primary wish

So the only thing I wanted is to get W-L (% and absolute) stats for ranked solo queue and party queue. And have it on one page

I would love to try self-hosted Grafana dashboard for these things if only I wasn't so lazy to configure it :)

But so is it here. Vibecoded using local qwen4, application that probably met all my requirements in a moment of time

This thing will be mainteined depending of how quick I will need new feature. And no second earlier

If only in 2154th year someone will find it - you're free to use it in ANY way you wish. If someone will find it, fork and make some changes before I die - you're free to open any PR and I will check it. Your PR will be merged only if you will face the philisophy though

# What does it have?

For now it has only and only dashboard that shouws:
1. Count of matches played
2. Count of wins
3. Count of losses
4. Winrate
5. Separate statistics for Overall, Solo and Party matchmaking
6. Cimilative estimated MMR progression line chart, starting from zero, for the last 7, 30 and 90 days (it's expected that you have 100% calibrated account and each win is +25 and each lose is -25)
7. Daily estimated MMR change bar chart

# Tooling
Here is:
1. Go standard lib HTTP server
2. Responsive HTML/CSS and Chart.js
3. In-memory cache which is refreshed every 5 minutes
4. Configurable `--host`, `--port` and `--account-id` CLI args (default is 127.0.01:8080 and account ID is required)
5. Simple Dockerfile and Docker Compose config

There is no database, no authentication, no access to STRATZ, no unnecessary abstractions 

# How to run
You need Go 1.26 or newer to run from source, or Docker with the Compose plugin for the container way. The account ID is mandatory in both cases.
1. Pure Go: `go run . --account-id <your-steamid64>` (replace the placeholder with your numeric SteamID64), then open http://127.0.0.1:8080
2. Or build a binary first: `go build -o d2tracker .` and then `./d2tracker --account-id <your-steamid64>`
3. Docker: write `D2_ACCOUNT_ID=<your-steamid64>` into a `.env` file next to docker-compose.yml, then `docker compose up --build -d` and open http://localhost:8080
4. CLI flags: `--host` (default 127.0.0.1), `--port` (default 8080) and `--account-id` (required, numeric SteamID64). Compose passes `--host 0.0.0.0` so the published port is reachable and takes the account ID from `D2_ACCOUNT_ID`
5. Tests: `go test ./...`
