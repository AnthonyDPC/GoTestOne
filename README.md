# GoTestOne

Bot de WhatsApp em Go que atende automaticamente chamadas de voz recebidas.

Usa o [hypermeow](https://github.com/polymorfa/hypermeow) (fork do whatsmeow) para conectar
como "aparelho conectado" e o [meowcaller](https://github.com/purpshell/meowcaller) para as chamadas.

## Executar

```sh
go run .
```

Na primeira execução aparece um QR code no terminal. Escaneie em
**WhatsApp > Aparelhos conectados > Conectar um aparelho**. A sessão fica salva em `sessao.db`,
então nas próximas vezes ele conecta direto.

Para sair, use `Ctrl+C`. Chamadas em andamento são desligadas antes de sair.

## Gravações

O áudio de quem liga é gravado em `gravacoes/AAAAMMDD-HHMMSS_<id-da-chamada>.wav`
(WAV 16 kHz, mono, 16 bits), um arquivo por chamada. Só o lado de quem liga é gravado,
já que o bot não envia áudio.

> ⚠️ `sessao.db` contém as credenciais da sua conta. Ele já está no `.gitignore`: nunca faça commit dele.
