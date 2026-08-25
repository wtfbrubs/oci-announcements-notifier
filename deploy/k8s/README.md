# Deploy em Kubernetes

Ordem de apply (ajustar valores antes):

```bash
# 1. Namespace
kubectl apply -f namespace.yaml

# 2. Secret com a(s) chave(s) PEM da API OCI — NUNCA comitar o resultado
kubectl -n oci-notifier create secret generic oci-notifier-secrets \
  --from-file=nativos.pem=/path/para/nativos.pem \
  --dry-run=client -o yaml > /tmp/secret.yaml
kubectl apply -f /tmp/secret.yaml && rm /tmp/secret.yaml

# 3. ConfigMap — editar configmap.yaml substituindo os REPLACE_*
kubectl apply -f configmap.yaml

# 4. PVC para o state de dedup
kubectl apply -f pvc.yaml

# 5. CronJob
kubectl apply -f cronjob.yaml
```

## Testar sem esperar o cron

Dispara uma execução manual:

```bash
kubectl -n oci-notifier create job --from=cronjob/oci-announcements-notifier manual-$(date +%s)
kubectl -n oci-notifier logs -l job-name=manual-<timestamp> -f
```

## Dry-run em produção

Editar `cronjob.yaml`, adicionar `-dry-run` nos `args`, aplicar. Os payloads Teams
aparecem no log estruturado ao invés de serem enviados.
