# portaria

Gateway de API em Go, com biblioteca padrão e uma dependência zero. Fica na frente de outros serviços e faz:

1. **Roteamento por prefixo.** `/usuarios/...` vai para um serviço, `/pedidos/...` para outro. Vence o prefixo mais longo.
2. **Limite de requisições.** Token bucket por chave de API ou por IP. Passou do limite, responde `429` com `Retry-After`.
3. **Chave de API.** Se `chaves` estiver configurado, requisições sem chave válida recebem `401`. A comparação é em tempo constante.
4. **Operação.** Log de acesso por requisição, resposta `502` em JSON quando o serviço de destino cai, timeouts de conexão, `GET /_portaria/health`, recarga de configuração com `SIGHUP` e desligamento gracioso.

## Instalação e execução

```sh
make build
cp portaria.json.exemplo portaria.json   # ajuste rotas e chaves
./portaria -config portaria.json -addr :8000
```

Recarregar a configuração sem derrubar conexões:

```sh
kill -HUP "$(pgrep -x portaria)"
```

Se a nova configuração for inválida, a portaria registra o erro e continua com a anterior.

## Configuração (`portaria.json`)

| Campo | Padrão | Descrição |
|---|---|---|
| `limite_por_minuto` | `60` | Requisições por minuto por cliente (rajada igual ao limite) |
| `chaves` | `[]` | Chaves válidas no header `X-API-Key`. Vazio = qualquer cliente, identificado por IP. Mínimo de 16 caracteres |
| `rotas` | obrigatório | Lista de `{"prefixo", "destino"}`. Prefixos começam com `/` e não podem repetir |
| `confia_proxy` | `false` | Usa o primeiro IP de `X-Forwarded-For` para identificar o cliente. Ligue só atrás de um proxy seu |

Campos desconhecidos são recusados, para pegar erros de digitação.

## Respostas de erro

| Status | Quando |
|---|---|
| 401 | Chave de API ausente ou inválida |
| 404 | Nenhuma rota casa com o caminho |
| 429 | Limite excedido (com `Retry-After`) |
| 502 | O serviço de destino não respondeu |

## Limitações

- Limite e chaves ficam em memória e não são compartilhados entre instâncias.
- Não há TLS. Coloque um proxy como Caddy ou Nginx na frente.

## Desenvolvimento

```sh
make test
```

## Licença

MIT. Veja [LICENSE](LICENSE).
