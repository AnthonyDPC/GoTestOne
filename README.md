# GoTestOne

Bot de WhatsApp em Go que atende automaticamente chamadas de voz recebidas. Depois de atender,
você conversa pelo computador: sua voz sai do microfone do PC e a de quem ligou toca nos alto-falantes.

Usa o [hypermeow](https://github.com/polymorfa/hypermeow) (fork do whatsmeow) para conectar
como "aparelho conectado" e o [meowcaller](https://github.com/purpshell/meowcaller) para as chamadas.

## Requisitos

- Linux com PulseAudio ou PipeWire e os comandos `parec` e `pacat`
  (pacote `pulseaudio-utils` no Debian/Ubuntu). São usados o microfone e a saída de áudio padrão:
  para trocar, use as configurações de som do sistema ou o `pavucontrol`.
- Use fone de ouvido: sem ele, o microfone capta o alto-falante e quem ligou ouve o próprio eco.

Sem microfone ou alto-falante o bot continua funcionando: ele só avisa no terminal e grava o que tiver.

## Executar

```sh
go run .
```

Na primeira execução aparece um QR code no terminal. Escaneie em
**WhatsApp > Aparelhos conectados > Conectar um aparelho**. A sessão fica salva em `sessao.db`,
então nas próximas vezes ele conecta direto.

Para sair, use `Ctrl+C`. Chamadas em andamento são desligadas antes de sair.

## Gravações

Os dois lados da conversa são gravados em `gravacoes/AAAAMMDD-HHMMSS_<id-da-chamada>.wav`
(WAV 16 kHz, 16 bits, estéreo), um arquivo por chamada:

- canal **esquerdo**: quem ligou
- canal **direito**: você (o microfone do PC)

> ⚠️ `sessao.db` contém as credenciais da sua conta. Ele já está no `.gitignore`: nunca faça commit dele.
