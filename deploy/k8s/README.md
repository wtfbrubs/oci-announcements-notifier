# Deploy em Kubernetes

Aplicação **stateless** — não há PVC, banco ou objeto externo persistente. Dedup por janela temporal (`lookback`).

## Layout de recursos

- `namespace.yaml` — namespace `oci-notifier`.
- `configmap-globals.yaml` — só `lookahead_days` e `lookback` (não contém segredo).
- `tenancies/*.yaml` — 1 arquivo por tenancy, non-secret (OCIDs, region, tipo de notifier).
- `cronjob.yaml` — schedule + spec do pod. Não muda quando adiciona tenancy.

Recursos gerados no cluster (não são checked-in por conterem segredos):
- ConfigMap `oci-notifier-tenancies` — gerado a partir de `tenancies/*.yaml`.
- Secret `oci-notifier-secrets` — 1 par por tenancy: `<name>.pem` + `<name>.webhook`, injetados via CI secrets.

## Deploy via GitHub Actions (recomendado)

Ver `.github/workflows/deploy.yml`. Adiciona tenancy nova:

1. Criar `deploy/k8s/tenancies/<nome>.yaml` (baseado em `nativos.yaml`).
2. No GitHub → Settings → Secrets and variables → Actions, criar:
   - `<NOME_UPPER>_PEM_B64` (conteúdo da PEM em base64)
   - `<NOME_UPPER>_WEBHOOK` (URL do webhook Discord/Teams)
3. No `deploy.yml`, adicionar as duas linhas no bloco `env:` do step "Build secrets".
4. Commit + push. Rodar o workflow "Deploy" via `workflow_dispatch`.

## Deploy manual (bootstrap / debug)

```bash
kubectl apply -f namespace.yaml
kubectl apply -f configmap-globals.yaml

# ConfigMap de tenancies (a partir dos arquivos non-secret em tenancies/)
kubectl -n oci-notifier create configmap oci-notifier-tenancies \
  $(for f in tenancies/*.yaml; do echo --from-file=$(basename $f)=$f; done) \
  --dry-run=client -o yaml | kubectl apply -f -

# Secret com PEM + webhook (manual — em produção use o workflow)
kubectl -n oci-notifier create secret generic oci-notifier-secrets \
  --from-file=nativos.pem=/path/to/nativos.pem \
  --from-literal=nativos.webhook="https://discord.com/api/webhooks/xxx" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f cronjob.yaml
```

## Testar sem esperar o cron

```bash
kubectl -n oci-notifier create job --from=cronjob/oci-announcements-notifier manual-$(date +%s)
kubectl -n oci-notifier logs -l job-name=manual-<timestamp> -f
```

## Backfill (após outage)

Ver `-lookback` override — cria um Job manual com args customizados:

```bash
JOBNAME="backfill-$(date +%s)"
kubectl -n oci-notifier get cronjob oci-announcements-notifier -o json \
  | jq --arg name "$JOBNAME" '
      .spec.jobTemplate.spec.template.spec.containers[0].args = [
        "-config", "/etc/notifier/config.yaml",
        "-tenancies-dir", "/etc/notifier/tenancies",
        "-lookback", "24h",
        "-log-format", "text"
      ] |
      {apiVersion:"batch/v1", kind:"Job", metadata:{name:$name, namespace:"oci-notifier"},
       spec: .spec.jobTemplate.spec}' \
  | kubectl apply -f -
```
