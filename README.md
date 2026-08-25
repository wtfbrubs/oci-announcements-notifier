# oci-announcements-notifier

Monitora [OCI Announcements](https://docs.oracle.com/en-us/iaas/Content/Announcements/Concepts/announcementsoverview.htm) de manutenção (planejada, emergencial e action-required) e notifica um canal do Microsoft Teams via webhook, com antecedência configurável.

Feito para rodar como CronJob em Kubernetes, multi-tenancy — cada tenancy OCI é uma entrada no `config.yaml` com credenciais próprias e (opcionalmente) webhook Teams próprio.

## Status

**Scaffold inicial.** Estrutura de pacotes e binário `notifier` compilam, mas a lógica de negócio (OCI client, Teams sender, dedup) está com stubs `TODO`. Próximas iterações preenchem cada pacote.

## Arquitetura

```
cmd/notifier/          → entrypoint (flag -config, sinal handling)
internal/config/       → parsing e validação de config.yaml (multi-tenancy)
internal/ociclient/    → wrapper do OCI Go SDK (announcementsservice.ListAnnouncements)
internal/teams/        → POST de AdaptiveCard para incoming webhook
internal/state/        → dedup persistente por tenancy (JSON em disco)
internal/notifier/     → orquestra tudo em cada execução
deploy/k8s/            → manifests CronJob + Secret + ConfigMap
```

## Uso local

```bash
cp config.example.yaml config.yaml
# preencher tenancies, webhook, caminho da chave privada
make run
```

## Permissões OCI necessárias

O usuário/API-key configurado precisa apenas de leitura de announcements. Policy mínima:

```
Allow group <ci-group> to read announcements in tenancy
```

## Configuração multi-tenancy

Todas as tenancies são independentes — chave privada, webhook, filtros de tipo são por tenancy. Ver [`config.example.yaml`](config.example.yaml).

## Roadmap

- [x] Scaffold Go + estrutura de pacotes
- [ ] Implementar `internal/ociclient` (ListAnnouncements + paginação)
- [ ] Implementar `internal/teams` (AdaptiveCard)
- [ ] Implementar `internal/state` (dedup em disco)
- [ ] Wiring completo em `internal/notifier`
- [ ] CronJob YAML + Dockerfile
- [ ] Backend de state opcional em OCI Object Storage
- [ ] Suporte a instance principal (quando rodar no mesmo tenancy)

## Licença

MIT
