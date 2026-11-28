# portaria

Gateway de API em Go (biblioteca padrão). Fica na frente de outros serviços e faz três coisas:

1. **Roteamento por prefixo:** `/usuarios/...` vai para um serviço, `/pedidos/...` para outro. Vence o prefixo mais longo.
2. **Limite de requisições:** token bucket por cliente (chave `X-API-Key` ou IP). Passou do limite, responde `429` com `Retry-After`.
3. **Chave de API:** se `chaves` estiver na configuração, requisições sem chave válida recebem `401`.

## Como rodar

```sh
cp portaria.json.exemplo portaria.json   # edite as rotas e a chave
go run . -config portaria.json -addr :8000
go test ./...
```

Os destinos precisam estar rodando. Exemplo de teste manual:

```sh
curl -H "X-API-Key: troque-esta-chave" http://localhost:8000/usuarios/1
```

## Limitações

Limite e chaves ficam em memória e não são compartilhados entre instâncias. Não há TLS: use um proxy como Caddy ou Nginx na frente.
