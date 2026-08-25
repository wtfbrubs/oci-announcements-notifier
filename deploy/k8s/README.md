# Deploy em Kubernetes

Aplicação **totalmente stateless** — não há PVC, ConfigMap ou objeto externo persistente. Dedup é feito via janela temporal (`lookback`) contra o `TimeCreated` do anúncio. Trocou o intervalo do CronJob? Ajuste `lookback` no ConfigMap.

## Ordem de apply

```bash
# 1. Namespace
kubectl apply -f namespace.yaml

# 2. Secret com a(s) chave(s) PEM da API OCI — NUNCA comitar o resultado
kubectl -n oci-notifier create secret generic oci-notifier-secrets \
  --from-file=nativos.pem=/path/para/nativos.pem \
  --dry-run=client -o yaml > /tmp/secret.yaml
kubectl apply -f /tmp/secret.yaml && rm /tmp/secret.yaml

# 3. ConfigMap — editar substituindo os REPLACE_*, ou gerar via --from-file:
kubectl -n oci-notifier create configmap oci-notifier-config \
  --from-file=config.yaml=./meu-config.yaml \
  --dry-run=client -o yaml | kubectl apply -f -

# 4. CronJob
kubectl apply -f cronjob.yaml
```

## Testar sem esperar o cron

Dispara uma execução manual:

```bash
kubectl -n oci-notifier create job --from=cronjob/oci-announcements-notifier manual-$(date +%s)
kubectl -n oci-notifier logs -l job-name=manual-<timestamp> -f
```

## Dry-run em produção

Editar `cronjob.yaml`, adicionar `-dry-run` nos `args`, aplicar. Os payloads aparecem no log ao invés de serem enviados.

## Backfill (repriming após outage)

Se o CronJob ficou parado por horas, um backfill manual traz anúncios que passaram pelo gap:

```bash
kubectl -n oci-notifier run backfill --rm -it --restart=Never \
  --image=ghcr.io/wtfbrubs/oci-announcements-notifier:latest \
  --overrides='{"spec":{"volumes":[{"name":"config","configMap":{"name":"oci-notifier-config"}},{"name":"oci-keys","secret":{"secretName":"oci-notifier-secrets","defaultMode":256}}],"containers":[{"name":"backfill","image":"ghcr.io/wtfbrubs/oci-announcements-notifier:latest","args":["-config","/etc/notifier/config.yaml","-lookback","24h","-log-format","text"],"volumeMounts":[{"name":"config","mountPath":"/etc/notifier","readOnly":true},{"name":"oci-keys","mountPath":"/etc/oci","readOnly":true}]}]}}'
```

O `-lookback 24h` sobrescreve o padrão e faz o notifier considerar anúncios criados nas últimas 24h. Ajuste conforme o gap.
