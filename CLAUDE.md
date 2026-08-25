# CLAUDE.md

Instruções pra Claude Code (claude.ai/code) trabalhando neste repositório.

---

## Por que este projeto existe

Oracle Cloud Infrastructure publica **announcements** de manutenção — planejada, emergencial e action-required — via um canal próprio da tenancy (Console → Announcements). O problema é que **ninguém lê o Console todo dia**. Manutenções que afetam recursos críticos podem passar despercebidas até o downtime acontecer.

Este serviço fecha essa lacuna: a cada N minutos, consulta a API de announcements de cada tenancy configurada, filtra os que estão dentro de uma janela de antecedência (`lookahead_days`), e dispara um cartão pra um canal de chat (Discord ou Teams) com todos os campos relevantes.

**Filosofia:**
- **Proativo, não reativo.** O alerta chega ANTES da manutenção.
- **Totalmente stateless.** Sem PVC, banco, ou objeto externo. Dedup por janela temporal.
- **Multi-tenancy nativo.** Suporte a N tenancies OCI independentes.
- **Config-as-code.** Cada tenancy = 1 arquivo em git. Zero código pra adicionar.
- **GitOps-friendly.** Deploy via GitHub Actions com secrets mascarados.
- **Free-tier friendly.** Roda em OKE ARM Always Free, 50m CPU / 64Mi RAM request.

---

## Arquitetura

Fluxo de uma execução:

```
CronJob a cada 30min
  ↓
main.go carrega:
  /etc/notifier/config.yaml       → globals (lookahead, lookback)
  /etc/notifier/tenancies/*.yaml  → 1 tenancy por arquivo
  ↓
Pra cada tenancy (loop, erros isolados):
  1. Lê PEM: /etc/oci/<name>.pem                    (Secret)
  2. Lê webhook: /etc/oci/<name>.webhook            (Secret, via webhook_url_file)
  3. Chama OCI ListAnnouncements(LIFECYCLE=ACTIVE)
  4. Filtra client-side:
     - TimeOneValue ∈ [now, now+lookahead_days]
     - TimeCreated  ∈ [now-lookback, now]           ← dedup stateless
     - Type ∈ announcement_types
  5. Envia via Sink (Discord/Teams)
```

### Layout de pacotes

```
cmd/notifier/                → entrypoint: flags, wiring
internal/config/             → globals + scan de tenancies/*.yaml + resolve webhook_url_file
internal/ociclient/          → OCI SDK announcementsservice, filtros temporais
internal/notify/             → Sink interface + Discord + Teams + dry-run
internal/notifier/           → Runner (orquestra tudo) + fakeAnnouncement pra testes
deploy/k8s/
  ├── namespace.yaml
  ├── configmap-globals.yaml
  ├── cronjob.yaml
  └── tenancies/*.yaml       → 1 arquivo NON-SECRET por tenancy
.github/workflows/
  ├── build.yml              → build+push imagem multi-arch pro GHCR
  └── deploy.yml             → apply no OKE com secrets injetados via env vars mascaradas
```

---

## Config split: globals + tenancies dir

**Por que:** um arquivo YAML gigante com N tenancies gera diffs horrorosos e conflitos de merge. Dividir permite editar/adicionar/remover tenancies isoladamente.

**Como:**
- `-config /etc/notifier/config.yaml` → só `lookahead_days` + `lookback`.
- `-tenancies-dir /etc/notifier/tenancies` → glob `*.yaml`, cada arquivo é 1 tenancy.

No cluster, os dois vêm de ConfigMaps separados:
- `oci-notifier-config` (globals) — checked-in em `deploy/k8s/configmap-globals.yaml`.
- `oci-notifier-tenancies` (tenancies) — gerado pelo workflow a partir de `deploy/k8s/tenancies/*.yaml`.

Secrets (PEM + webhook) vêm de UM Secret `oci-notifier-secrets` com N pares de chaves:
- `<tenancy>.pem` — chave privada da API OCI.
- `<tenancy>.webhook` — URL do webhook Discord/Teams (referenciada via `webhook_url_file`).

**Regra de dependência:** o `name` no `tenancies/<x>.yaml` DEVE bater com os prefixos `<x>.pem` e `<x>.webhook` no Secret. Convention over configuration.

---

## Stateless via janela temporal

Ao invés de persistir "IDs já notificados" em disco, filtramos por `TimeCreated`:

```
lookback = intervalo_do_cronjob + margem_de_overlap
         = 30m + 5m
         = 35m (default)

filtro: TimeCreated > now - lookback
```

CronJob a cada 30min → cada execução vê anúncios criados nos últimos 35min. 5min de overlap absorve latência de execução.

**Regra ao mudar a schedule do CronJob:** ajuste `lookback` no `configmap-globals.yaml`. `lookback` DEVE ser maior que o intervalo, senão perde anúncios entre execuções.

**Anúncios da OCI são imutáveis.** Reschedule/extend geram novos anúncios com novos IDs e novos `TimeCreated` (tipos `PLANNED_CHANGE_RESCHEDULED`, `PLANNED_CHANGE_EXTENDED`).

**Trade-off consciente:**
- ✅ Zero state — deploy trivial, container efêmero.
- ⚠️ Duas execuções consecutivas falhando (~1h de outage) = anúncios criados no gap somem. Backfill manual com `-lookback 24h` recupera.

---

## Multi-tenancy — como adicionar uma tenancy

Adicionar tenancy = **1 arquivo em git + 2 secrets no GitHub + 2 linhas no workflow**. Zero código Go.

**1. Na nova tenancy OCI (Console):**
- Criar usuário CI dedicado + API key. Baixar `.pem`.
- Policy: `Allow group <ci-group> to read announcements in tenancy`.

**2. Criar webhook** no canal Discord/Teams de destino.

**3. Criar `deploy/k8s/tenancies/<nome>.yaml`** (baseado em `nativos.yaml`).

**4. Adicionar 2 secrets no GitHub** (Settings → Secrets and variables → Actions):
- `<NOME_UPPER>_PEM_B64` — conteúdo da PEM em base64: `base64 -w0 nativos.pem`.
- `<NOME_UPPER>_WEBHOOK` — URL do webhook.

**5. Adicionar as 2 linhas no `deploy.yml`** no bloco `env:` do step "Build tenancies Secret":
```yaml
<NOME_UPPER>_PEM_B64: ${{ secrets.<NOME_UPPER>_PEM_B64 }}
<NOME_UPPER>_WEBHOOK: ${{ secrets.<NOME_UPPER>_WEBHOOK }}
```

**6. Commit + push + rodar workflow "Deploy" via `workflow_dispatch`.**

**Convenção de nome:** o `name:` dentro do YAML da tenancy DEVE bater com o nome do arquivo (`nativos.yaml` → `name: nativos`) — o workflow deriva o nome do arquivo pra localizar os secrets.

---

## CI/CD

Dois workflows, propósitos separados:

### `.github/workflows/build.yml`

- **Trigger:** push em `main` que toca `cmd/`, `internal/`, `Dockerfile`, `go.*`, ou tags `v*`.
- **Faz:** build multi-arch (amd64+arm64), push pro `ghcr.io/wtfbrubs/oci-announcements-notifier`.
- **Tags produzidas:**
  - `sha-<7chars>` sempre.
  - `main` em push na branch.
  - `v<version>` + `latest` em push de tag.
- **Auth:** `GITHUB_TOKEN` com `packages: write` (sem PAT humano).
- **Cache:** GHA cache pra layers do buildx.

### `.github/workflows/deploy.yml`

- **Trigger:** só `workflow_dispatch` (manual). Inputs: `image_tag`, `dry_run`.
- **Faz:** autentica OCI CLI, pega kubeconfig do OKE, monta ConfigMaps/Secret, aplica CronJob, dispara smoke test job.
- **Auth:** OCI API key via secrets (`OCI_*`).
- **Environment:** `production` — permite adicionar required reviewers/wait timer nas Settings do repo.

**Secrets globais necessários no GitHub** (uma vez):

| Secret | Descrição |
|--------|-----------|
| `OCI_TENANCY_OCID` | OCID do tenancy onde vive o cluster OKE |
| `OCI_USER_OCID` | OCID do usuário CI |
| `OCI_FINGERPRINT` | Fingerprint da API key do CI user |
| `OCI_PRIVATE_KEY` | Conteúdo PEM completo (multiline, começa com `-----BEGIN`) |
| `OCI_REGION` | Region do cluster OKE (ex: `sa-vinhedo-1`) |
| `OCI_CLUSTER_OCID` | OCID do cluster OKE |

**Secrets por tenancy** (adicionar ao cadastrar):

| Secret | Descrição |
|--------|-----------|
| `<NOME_UPPER>_PEM_B64` | PEM da API OCI dessa tenancy, em base64 |
| `<NOME_UPPER>_WEBHOOK` | URL do webhook Discord/Teams |

---

## Comandos principais

```bash
# Dev local (não requer Go, só Docker)
docker build -t oci-announcements-notifier:local .

# Rodar local com mounts split (globals + tenancies)
docker run --rm \
  -v $PWD/config.yaml:/etc/notifier/config.yaml:ro \
  -v $PWD/tenancies:/etc/notifier/tenancies:ro \
  -v /path/to/api-key.pem:/etc/oci/nativos.pem:ro \
  oci-announcements-notifier:local -log-format text

# Dry-run: loga o payload sem enviar
docker run --rm ... oci-announcements-notifier:local -dry-run -log-format text

# Testar rendering do card sem depender de announcement real
docker run --rm ... oci-announcements-notifier:local -fake -dry-run -log-format text

# Backfill (após outage) — sobrescreve lookback
docker run --rm ... oci-announcements-notifier:local -lookback 24h -log-format text

# Gerar go.sum sem instalar Go
docker run --rm -v "$PWD:/src" -w /src golang:1.23-alpine sh -c "go mod tidy"

# Disparar job manual no cluster (usa spec do CronJob)
kubectl -n oci-notifier create job --from=cronjob/oci-announcements-notifier manual-$(date +%s)
```

---

## Como adicionar um novo sink (Slack, PagerDuty, email)

Design fechado pra modificação, aberto pra extensão. Passos:

1. Criar `internal/notify/<sink>.go` implementando `Sink { Name(); Send(); Render() }`.
2. Adicionar caso no `switch` em `factory.go`.
3. Adicionar `"<sink>"` ao `validTypes` em `internal/config/config.go`.
4. Atualizar `tenancies.example/nativos.yaml` com um exemplo.
5. Adicionar na tabela abaixo.

### Sinks suportados

| Tipo      | Config keys                              | Formato                    |
|-----------|-------------------------------------------|-----------------------------|
| `discord` | `webhook_url` OU `webhook_url_file`, `username` (opcional) | JSON com `embeds` |
| `teams`   | `webhook_url` OU `webhook_url_file`      | MessageCard (legacy)        |

**Por que MessageCard e não AdaptiveCard no Teams?** MessageCard funciona em qualquer webhook Teams (Connectors legado + Workflows novos). AdaptiveCard tem melhor UX mas o suporte via webhook simples é irregular. Vale trocar quando o Workflows for universal.

---

## Convenções e regras

### Segurança

- Container roda como **nonroot (uid 65532)**, `readOnlyRootFilesystem`, todas as capabilities dropadas.
- Chaves PEM sempre via Secret com `defaultMode: 0440` + `fsGroup: 65532` no pod.
- Webhook URLs também no Secret (via `webhook_url_file`) — nunca no ConfigMap.
- OCID de tenancy/user e fingerprint são considerados NON-SECRET (identificadores, não credenciais) — ficam no git.
- Never log payloads em produção. `-dry-run` loga; deve estar OFF em prod.

### Free-tier friendly

Target: OKE ARM Always Free (2 nodes × 1 OCPU × 6 GB).
- Container: 50m/64Mi request, 200m/128Mi limit.
- CronJob a cada 30min (48 execuções/dia). Cada execução ~1-2s por tenancy.
- **Zero storage** — sem PVC.

### Erros

- Erros em `runTenancy` são logados; **não abortam** o Runner. Cada tenancy é isolada.
- Erros de rede: retry padrão do SDK OCI.
- Erro no `sink.Send`: logado; próxima execução tenta de novo (se ainda estiver na janela `lookback`).

---

## Debug e observabilidade

### Log estruturado

`slog` JSON (ou text via `-log-format text`). Campos:
- `tenancy=<name>` sempre presente em ops por tenancy
- `sink=<discord|teams>` no `Send`
- `announcement_id=<ocid>` quando aplicável

```bash
kubectl -n oci-notifier logs -l app=oci-announcements-notifier --tail=1000 \
  | jq 'select(.tenancy == "nativos" and .level == "ERROR")'
```

### Cenários

**"CronJob roda mas nada chega no canal."**
1. `-dry-run`: se o payload aparece no log, o problema é webhook (URL errada, canal deletado).
2. Se dry-run também tem `candidates=0`, não há anúncios na janela (esperado).
3. `-fake` pra descartar tudo entre OCI e o sink.
4. `-lookback 24h` pra ver histórico maior.

**"Erro `403 NotAuthorizedOrNotFound` ao listar."**
- API key inválida/revogada, ou usuário sem policy `read announcements`.

**"Erro `permission denied` na PEM."**
- Container tenta ler PEM com uid 65532, mas Secret montado como root. Certifica-se de `fsGroup: 65532` + `defaultMode: 0440`.

**"Erro `notifier.webhook_url or notifier.webhook_url_file required`."**
- O arquivo `<name>.webhook` não existe no Secret. Confere se o GH secret `<NOME_UPPER>_WEBHOOK` foi criado e se o env var está no `deploy.yml`.

**"Anúncios duplicados."**
- CronJob rodando com intervalo menor que `lookback`. Ajusta um dos dois.
- Rodou backfill sobre janela já processada. Normal.

**"Perdi um anúncio."**
- 2+ execuções consecutivas falharam. `kubectl get jobs -n oci-notifier | grep Failed`.
- Backfill: criar Job manual com `-lookback` grande (ver `deploy/k8s/README.md`).

---

## Roadmap

- [x] Scaffold Go + estrutura de pacotes
- [x] OCI client (ListAnnouncements + paginação + filtro temporal)
- [x] Sink interface + Discord + Teams
- [x] Dockerfile multi-stage + distroless
- [x] Manifests K8s (namespace, configmap, secret, cronjob)
- [x] Flag `-fake` pra validar rendering
- [x] Stateless via janela temporal (`lookback`)
- [x] Multi-arch publish (amd64+arm64) no GHCR
- [x] Config split (globals + tenancies dir)
- [x] `webhook_url_file` pra webhooks via Secret
- [x] GitHub Actions: build.yml (auto) + deploy.yml (manual)
- [ ] Suporte a instance principal (dispensa API key quando roda no mesmo tenancy)
- [ ] Sinks adicionais: Slack, PagerDuty, email SMTP
- [ ] Testes unitários dos pacotes internos
- [ ] Métricas Prometheus (last_run_ts, announcements_sent_total{sink,tenancy})

---

## Licença

MIT.
