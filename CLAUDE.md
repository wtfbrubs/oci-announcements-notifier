# CLAUDE.md

Instruções pra Claude Code (claude.ai/code) trabalhando neste repositório.

---

## Por que este projeto existe

Oracle Cloud Infrastructure publica **announcements** de manutenção — planejada, emergencial e action-required — via um canal próprio da tenancy (Console → Announcements). O problema é que **ninguém lê o Console todo dia**. Manutenções que afetam recursos críticos podem passar despercebidas até o downtime acontecer.

Este serviço fecha essa lacuna: a cada N minutos, consulta a API de announcements de cada tenancy configurada, filtra os que estão dentro de uma janela de antecedência (`lookahead_days`), e dispara um cartão pra um canal de chat (Discord ou Teams) com todos os campos relevantes — janela de manutenção, serviços afetados, regiões, ticket de referência.

**Filosofia:**
- **Proativo, não reativo.** O alerta chega ANTES da manutenção, dando tempo pra planejar drenagem de workload, comunicar stakeholders ou pedir reschedule.
- **Totalmente stateless.** Não há PVC, banco, ConfigMap mutável ou objeto externo. Dedup é feito por **janela temporal** (`lookback`) contra o `TimeCreated` do anúncio. Cada execução é auto-contida.
- **Multi-tenancy nativo.** Suporte a N tenancies OCI independentes, cada uma com credenciais próprias, canal de destino próprio e filtros próprios.
- **Zero infra dedicada.** Roda como CronJob em qualquer cluster K8s (target de desenvolvimento: OKE free-tier).

---

## Arquitetura

Fluxo de uma execução (uma iteração do CronJob):

```
┌─────────────┐
│   main.go   │  flags: -config, -dry-run, -fake, -lookback, -log-format
└──────┬──────┘
       │
       ▼
┌─────────────────┐   valida schema, aplica defaults
│ config.Load()   │   (multi-tenancy, N entradas)
└──────┬──────────┘
       │
       ▼
┌─────────────────┐   loop por tenancy — erros isolados
│ notifier.Run()  │   (falha em uma não aborta as outras)
└──────┬──────────┘
       │
       │ para cada tenancy:
       ▼
┌─────────────────┐   NewRawConfigurationProvider(PEM)
│ ociclient.New() │   AnnouncementClient regional
└──────┬──────────┘
       │
       ▼
┌─────────────────┐   ListAnnouncements(LIFECYCLE_ACTIVE)
│ ociclient.List()│   paginação transparente
│                 │   filtro client-side:
│                 │     - TimeOneValue ∈ [now, now+lookahead]
│                 │     - TimeCreated  ∈ [now-lookback, now]   ← dedup stateless
└──────┬──────────┘
       │
       ▼
┌─────────────────┐   type allowlist (por tenancy)
│  Filter loop    │   sink.Send()
└──────┬──────────┘
       │
       ▼
┌─────────────────┐   Sink interface — plugável
│  notify.Sink    │   Discord | Teams | (futuro: Slack, PagerDuty)
└─────────────────┘
```

### Layout de pacotes

```
cmd/notifier/          → entrypoint mínimo: parse flags, wire graph, run
internal/config/       → YAML → structs, validação, defaults
internal/ociclient/    → wrapper do OCI SDK announcementsservice, filtros temporais
internal/notify/       → Sink interface + implementações
   notify.go           → interface Sink
   factory.go          → Build(tenancy, dryRun) → Sink
   dryrun.go           → decorator que loga payload sem enviar
   discord.go          → Discord embed
   teams.go            → Teams MessageCard
internal/notifier/     → orquestra tudo (Runner) + fake announcement pra teste
deploy/k8s/            → namespace, configmap, secret exemplo, cronjob
```

**Regra de dependência:** `cmd → internal/notifier → {config, ociclient, notify}`. Nada em `internal/*` pode importar `cmd/`. `notify/` não conhece `config.Tenancy` a fundo — só o que a `factory` extrai.

---

## Stateless via janela temporal

**A chave arquitetural.** Ao invés de persistir "IDs já notificados" em disco/banco, filtramos por `TimeCreated`:

```
lookback = intervalo_do_cronjob + margem_de_overlap
         = 30m + 5m
         = 35m (default)

filtro: TimeCreated > now - lookback
```

**Por que funciona:**
- CronJob roda a cada 30min → cada execução vê anúncios criados nos últimos 35min.
- 5min de overlap absorve latência de execução do job (se o job atrasar 2min, ainda pega os anúncios da janela anterior).
- Anúncios da OCI são imutáveis — reschedule/extend geram novos anúncios com novos IDs e novos `TimeCreated` (tipos `PLANNED_CHANGE_RESCHEDULED`, `PLANNED_CHANGE_EXTENDED`).

**Trade-off consciente:**
- ✅ Zero state — deploy trivial, sem PVC, sem migrations, sem GC.
- ✅ Container pode ser destruído e recriado a qualquer momento sem perda.
- ⚠️ Se **duas execuções consecutivas** falharem completamente (~1h de outage do cron ou da API OCI), anúncios criados nesse gap não são notificados.
- 🛠️ Mitigação em outage longo: rodar backfill manual com `-lookback 24h` (ver `deploy/k8s/README.md`).

**Regra ao mudar a schedule do CronJob:** ajuste `lookback` no ConfigMap. `lookback` DEVE ser maior que o intervalo, senão você perde anúncios entre execuções.

**Duas execuções não vão duplicar** porque nunca há sobreposição de janela `[now-lookback, now]` entre elas — cada execução tem uma janela diferente ancorada em `now`.

---

## Multi-tenancy

Cada entrada em `tenancies:` é **totalmente independente**:
- Credencial própria (`tenancy_ocid` + `user_ocid` + `fingerprint` + `private_key_path`).
- Região própria (normalmente a home region da tenancy).
- Destino de notificação próprio (Discord/Teams com webhook_url dedicado).
- Filtro de tipos próprio (`announcement_types`).

**Por quê:** cada tenancy pode pertencer a um cliente diferente, um ambiente diferente (prod/hml), ou um time diferente. Não faz sentido misturar alertas de tenancies distintas no mesmo canal por padrão — mas nada impede se você usar o mesmo `webhook_url` em duas entradas.

**Erros são isolados por tenancy.** Se a Nativos falhar (chave expirada, rede caída), as outras continuam. Log estruturado inclui sempre `tenancy=<name>` pra correlacionar.

**Como adicionar uma tenancy nova:**
1. Gerar API key OCI pra um usuário CI dessa tenancy (Console → User Settings → API Keys → Add).
2. Policy mínima nesse usuário: `Allow group <ci-group> to read announcements in tenancy`.
3. Adicionar a chave privada ao Secret K8s (`kubectl create secret generic ... --from-file=nova-tenancy.pem=...`).
4. Adicionar entrada em `config.yaml` no ConfigMap apontando pra `/etc/oci/nova-tenancy.pem`.
5. `kubectl apply` + disparar job manual pra validar.

Nunca é preciso alterar código Go pra adicionar tenancy.

---

## Alertas com antecedência

O parâmetro `lookahead_days` controla a janela **à frente** onde procuramos anúncios pelo `TimeOneValue`:

```
now ─────────────────────────► now + lookahead_days
      │                          │
      └── só notifica anúncios cujo TimeOneValue
          (início da janela de manutenção) cai aqui ──┘
```

- **`lookahead_days: 14`** (default) — bom pra manutenções planejadas.
- **`lookahead_days: 3`** — bom pra homolab ou tenancies com muito ruído.
- **`lookahead_days: 30`** — pra ambientes onde o planning cycle é longo.

**Announcements sem `TimeOneValue`** (banners informativos, avisos sem janela definida) são **ignorados** por design — este serviço monitora eventos com janela, não notícias gerais.

Além do lookahead, cada tenancy tem `announcement_types` — allowlist de tipos que geram notificação. Defaults:
- `ACTION_REQUIRED` — Oracle exige ação do cliente
- `EMERGENCY_CHANGE` — mudança emergencial
- `EMERGENCY_MAINTENANCE` — manutenção emergencial
- `PLANNED_CHANGE` — manutenção planejada

Tipos comuns que ficam de fora por default:
- `INFORMATION` — anúncios gerais (novo serviço, mudança de UI)
- `ACTION_RECOMMENDED` — Oracle sugere ação, mas não é obrigatória
- `PRODUCTION_EVENT_NOTIFICATION` — post-mortem de incidentes já resolvidos

Ative os que quiser via config — não precisa mexer no código.

---

## Comandos principais

```bash
# Build local (requer Docker; Go não precisa estar instalado no host)
docker build -t oci-announcements-notifier:local .

# Multi-arch build + push pro GHCR
docker buildx build --platform linux/amd64,linux/arm64 \
  -t ghcr.io/wtfbrubs/oci-announcements-notifier:vX.Y.Z --push .

# Gerar go.sum quando adicionar deps novas (sem Go local)
docker run --rm -v "$PWD:/src" -w /src golang:1.23-alpine sh -c "go mod tidy"

# Rodar contra config real, sem enviar nada (dry-run)
docker run --rm \
  -v $PWD/config.yaml:/etc/notifier/config.yaml:ro \
  -v /path/to/api-key.pem:/etc/oci/nativos.pem:ro \
  oci-announcements-notifier:local -dry-run -log-format text

# Testar rendering do card sem depender de announcement real
docker run --rm ... oci-announcements-notifier:local -dry-run -fake -log-format text

# Backfill (após outage) — sobrescreve lookback
docker run --rm ... oci-announcements-notifier:local -lookback 24h -log-format text

# Deploy em K8s (ver deploy/k8s/README.md pra detalhes)
kubectl apply -f deploy/k8s/namespace.yaml
kubectl -n oci-notifier create secret generic oci-notifier-secrets \
  --from-file=nativos.pem=/path/to/api-key.pem \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl -n oci-notifier create configmap oci-notifier-config \
  --from-file=config.yaml=./config.yaml \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -f deploy/k8s/cronjob.yaml

# Disparar job manual (sem esperar o cron)
kubectl -n oci-notifier create job --from=cronjob/oci-announcements-notifier manual-$(date +%s)
kubectl -n oci-notifier logs -l job-name=manual-<timestamp> -f
```

---

## Como adicionar um novo sink (Slack, PagerDuty, email)

O design é fechado pra modificação, aberto pra extensão. Passos:

1. Criar `internal/notify/<sink>.go` implementando a interface `Sink`:
   ```go
   type Slack struct { ... }
   func (s *Slack) Name() string { return "slack" }
   func (s *Slack) Send(ctx context.Context, a ociclient.Announcement) error { ... }
   func (s *Slack) Render(a ociclient.Announcement) ([]byte, error) { ... }  // opcional, mas útil pra dry-run
   ```
2. Adicionar caso no `switch` em `factory.go`:
   ```go
   case "slack":
       s = NewSlack(t.Notifier.WebhookURL, t.Name)
   ```
3. Adicionar `"slack"` ao `validTypes` em `internal/config/config.go`.
4. Atualizar `config.example.yaml` com um exemplo.
5. Documentar aqui na tabela de sinks abaixo.

### Sinks suportados

| Tipo      | Config keys                              | Formato do payload           |
|-----------|-------------------------------------------|------------------------------|
| `discord` | `webhook_url`, `username` (opcional)     | JSON com `embeds` (rich card)|
| `teams`   | `webhook_url`                             | MessageCard (legacy)         |

**Por que MessageCard e não AdaptiveCard no Teams?** MessageCard funciona em qualquer webhook Teams (Connectors legado E Workflows novos). AdaptiveCard tem melhor UX mas o suporte via webhook simples é irregular. Vale trocar quando o Workflows for universal.

---

## Convenções e regras

### Segurança

- Container roda como **nonroot (uid 65532)**, `readOnlyRootFilesystem`, todas as capabilities dropadas.
- Chaves PEM sempre via Secret montado como `defaultMode: 0400`.
- Never log payloads em produção (o `dry-run` loga, mas ele deve estar OFF em prod). Payloads podem conter IDs de recurso.
- Webhook URLs são segredos — vão no Secret, não no ConfigMap. **TODO**: mover `webhook_url` do YAML pro Secret via env var interpolation. Hoje está no ConfigMap por simplicidade — aceitável só porque webhook URLs de canais internos não são catastróficos se vazarem, mas melhorar.

### Free-tier friendly

O target primário é o cluster OKE Nativos (ARM Always Free, 2 nodes, ~12GB RAM total). Constraints:
- Container **50m CPU / 64Mi RAM request, 200m / 128Mi limit** — deixa headroom pra qualquer workload no cluster.
- CronJob a cada 30min (48 execuções/dia). Cada execução é `1-2s` de wall time por tenancy — negligível.
- **Zero storage** — stateless, sem PVC.

### Erros

- Erros em `runTenancy` são logados e **não abortam** o Runner. Cada tenancy é independente.
- Erros de rede são retryados pelo próprio SDK OCI (default retry policy). Não adicionamos retry extra.
- Erro no `sink.Send` é logado; próxima execução tenta de novo (se o anúncio ainda estiver na janela `lookback`).

---

## Debug e observabilidade

### Log estruturado

Todo log é `slog` JSON (ou text via `-log-format text`). Campos comuns:
- `tenancy=<name>` — sempre presente em qualquer operação por tenancy
- `sink=<discord|teams>` — no `Send`
- `announcement_id=<ocid>` — quando aplicável

Buscar todos os erros de uma tenancy específica:
```bash
kubectl -n oci-notifier logs -l app=oci-announcements-notifier --tail=1000 \
  | jq 'select(.tenancy == "nativos" and .level == "ERROR")'
```

### Cenários e como diagnosticar

**"O CronJob roda mas nada chega no canal."**
1. Rodar com `-dry-run`: se o payload aparece no log, o problema é webhook (URL errada, canal deletado). Testar o webhook manualmente com `curl`.
2. Se dry-run também não gera payload, checar `candidates=0` no log final — pode ser que não haja anúncios na janela combinada (esperado se ninguém publicou nada nos últimos `lookback`).
3. Rodar com `-fake` pra descartar tudo entre OCI e o sink.
4. Se suspeita que o `lookback` está apertado demais, rodar com `-lookback 24h` pra ver histórico maior.

**"Erro `403 NotAuthorizedOrNotFound` ao listar."**
- API key inválida ou revogada. Regenerar em Console → User Settings → API Keys.
- Usuário sem policy de leitura de announcements. Aplicar: `Allow group <ci-group> to read announcements in tenancy`.

**"Erro `permission denied` na PEM dentro do container."**
- A chave está montada com perms que o uid 65532 não consegue ler. No Secret K8s use `defaultMode: 0400`. Em `docker run` local, o arquivo no host precisa ter perms `444` ou o container precisa ser rodado com `--user root`.

**"Anúncios duplicados no canal."**
- CronJob rodando com intervalo menor que `lookback`. Verifica: intervalo do `schedule` DEVE ser menor que `lookback`, mas a diferença é a margem — se schedule=30m e lookback=60m, cada anúncio aparece 2x.
- Rodou backfill (`-lookback 24h`) sobre uma janela que já foi processada — normal.

**"Perdi um anúncio!"**
- Provavelmente 2+ execuções consecutivas falharam. Verifica `kubectl get jobs -n oci-notifier` procurando por Status `Failed`.
- Backfill: `kubectl run` manual com `-lookback` grande o suficiente pra cobrir o gap.
- Se acontecer com frequência: aumenta o `backoffLimit` do CronJob, adiciona alerta de "job failed" no cluster.

**"Cluster ARM não roda a imagem."**
- A imagem publicada é multi-arch (`docker buildx build --platform linux/amd64,linux/arm64`). Se você buildar localmente sem buildx, sai só amd64. Sempre usa buildx pra publicar.

---

## Roadmap

- [x] Scaffold Go + estrutura de pacotes
- [x] OCI client (ListAnnouncements + paginação + filtro temporal)
- [x] Sink interface + Discord + Teams
- [x] Dockerfile multi-stage + distroless
- [x] Manifests K8s (namespace, configmap, secret, cronjob)
- [x] Flag `-fake` pra validar rendering sem depender de announcement real
- [x] Stateless via janela temporal (`lookback`)
- [x] Multi-arch publish (amd64+arm64) no GHCR
- [ ] GitHub Actions: build + push automático em cada tag
- [ ] Suporte a instance principal (dispensa API key quando roda no mesmo tenancy que monitora)
- [ ] Sinks adicionais: Slack, PagerDuty, email SMTP
- [ ] Webhook URL via Secret (não no ConfigMap)
- [ ] Testes unitários dos pacotes internos
- [ ] Métricas Prometheus (last_run_timestamp, announcements_sent_total{sink,tenancy})

---

## Licença

MIT.
