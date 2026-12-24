## Compilando

### Requisitos

- Go 1.27
- GCC

Com devenv, basta `direnv allow`.

### Configuração

Copie o `.env.example` para `.env` e preencha:

- `DISCORD_TOKEN`: token do bot (obrigatório)
- `DISCORD_GUILD_ID`: servidor onde os comandos são registrados

### Build

```sh
go build -o bin/bangboo ./cmd/bangboo
./bin/bangboo
```

Servidor: [Alfheim](https://discord.gg/alfh)
